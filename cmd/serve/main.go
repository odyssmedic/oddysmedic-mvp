// serve supervises the two Go services in one free container.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	contentDSN, learningDSN := os.Getenv("CONTENT_DATABASE_URL"), os.Getenv("LEARNING_DATABASE_URL")
	if contentDSN == "" || learningDSN == "" || contentDSN == learningDSN {
		return errors.New("separate CONTENT_DATABASE_URL and LEARNING_DATABASE_URL are required")
	}
	// Never pass the other database credential to a child process.
	base := []string{}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if key != "DATABASE_URL" && key != "CONTENT_DATABASE_URL" && key != "LEARNING_DATABASE_URL" && key != "ADDR" && key != "CONTENT_URL" {
			base = append(base, item)
		}
	}
	exits := make(chan error, 2)
	children := []*exec.Cmd{}
	defer func() {
		for _, child := range children {
			_ = child.Process.Signal(syscall.SIGTERM)
		}
		timer := time.AfterFunc(12*time.Second, func() {
			for _, child := range children {
				_ = child.Process.Kill()
			}
		})
		defer timer.Stop()
		// Wait goroutines own reaping; drain any remaining completion events.
		for range children {
			<-exits
		}
	}()
	for _, service := range []struct{ name, dsn, addr string }{{"content", contentDSN, "127.0.0.1:18081"}, {"learning", learningDSN, "127.0.0.1:18082"}} {
		child := exec.Command("/app/" + service.name)
		child.Env = append(append([]string{}, base...), "DATABASE_URL="+service.dsn, "ADDR="+service.addr, "CONTENT_URL=http://127.0.0.1:18081")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			return fmt.Errorf("start %s: %w", service.name, err)
		}
		children = append(children, child)
		go func() { err := child.Wait(); exits <- err }()
	}
	target, _ := url.Parse("http://127.0.0.1:18082")
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "Backend starting; retry shortly", http.StatusServiceUnavailable)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		for _, port := range []string{"18081", "18082"} {
			req, _ := http.NewRequestWithContext(r.Context(), "GET", "http://127.0.0.1:"+port+"/health/ready", nil)
			res, err := client.Do(req)
			if err != nil {
				http.Error(w, "Not ready", 503)
				return
			}
			res.Body.Close()
			if res.StatusCode != 200 {
				http.Error(w, "Not ready", 503)
				return
			}
		}
		w.WriteHeader(200)
	})
	mux.Handle("/api/", proxy)
	server := &http.Server{Addr: ":" + env("PORT", "10000"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.ListenAndServe() }()
	var failure error
	select {
	case <-ctx.Done():
	case err := <-exits:
		// Restore this event so the shutdown drain includes every child.
		exits <- err
		failure = fmt.Errorf("backend process exited: %v", err)
	case err := <-serverDone:
		failure = err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	return failure
}
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
