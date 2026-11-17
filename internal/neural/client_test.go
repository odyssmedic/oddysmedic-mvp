package neural

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/internal/model" {
			json.NewEncoder(w).Encode(map[string]any{"trained": true})
			return
		}
		var in struct {
			Events   []Event `json:"events"`
			Expected string  `json:"expected_model_version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if in.Expected == "wrong" {
			w.WriteHeader(409)
			return
		}
		if len(in.Events) != 1 || in.Events[0].Competency != "diagnosis" {
			t.Error("secuencia incorrecta")
		}
		json.NewEncoder(w).Encode(Prediction{ModelVersion: "test-v1", TrainingSource: "synthetic_demo", HistoryLength: len(in.Events)})
	}))
	defer srv.Close()
	client := Client{BaseURL: srv.URL, Token: "test-token", HTTP: &http.Client{Timeout: time.Second}}
	metadata, err := client.Metadata()
	if err != nil || metadata["trained"] != true {
		t.Fatal(metadata, err)
	}
	events := []Event{{Competency: "diagnosis", Difficulty: "basic", Correct: true, DurationMS: 100}}
	pred, err := client.Predict(events, "test-v1")
	if err != nil || pred.HistoryLength != 1 {
		t.Fatal(pred, err)
	}
	if _, err = client.Predict(events, "wrong"); err == nil {
		t.Fatal("aceptó conflicto de versión")
	}
	client.Token = "incorrect"
	if _, err = client.Metadata(); err == nil {
		t.Fatal("aceptó token incorrecto")
	}
}

func TestClientTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(60 * time.Millisecond); w.Write([]byte(`{}`)) }))
	defer srv.Close()
	client := Client{BaseURL: srv.URL, HTTP: &http.Client{Timeout: 10 * time.Millisecond}}
	if _, err := client.Metadata(); err == nil {
		t.Fatal("no respetó timeout")
	}
}
