package auth

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"odyss/internal/platform"
)

func deliver(recipient, body string) error {
	host := platform.Env("SMTP_HOST", "localhost")
	port := platform.Env("SMTP_PORT", "1025")
	from := platform.Env("SMTP_FROM", "no-reply@odyss.local")
	if _, err := mail.ParseAddress(from); err != nil {
		return fmt.Errorf("SMTP_FROM inválido")
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	tlsEnabled := false
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
		tlsEnabled = true
	}
	// Plaintext SMTP is only for an explicitly configured development mailbox.
	if !tlsEnabled && platform.Env("SMTP_ALLOW_INSECURE", "false") != "true" {
		return fmt.Errorf("SMTP requiere STARTTLS")
	}
	user := platform.Env("SMTP_USERNAME", "")
	if user != "" {
		if !tlsEnabled {
			return fmt.Errorf("SMTP credenciales requieren TLS")
		}
		if err = client.Auth(smtp.PlainAuth("", user, platform.Env("SMTP_PASSWORD", ""), host)); err != nil {
			return err
		}
	}
	if strings.ContainsAny(from+recipient, "\r\n") {
		return fmt.Errorf("cabecera de correo inválida")
	}
	if err = client.Mail(from); err != nil {
		return err
	}
	if err = client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: Recupera tu acceso a OdyssMedic\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from, recipient, body)
	closeErr := writer.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return client.Quit()
}

// A transactional outbox survives SMTP downtime and never exposes reset tokens to API clients.
func (s *Service) RunMailer(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := s.sendNext(ctx); err != nil {
				slog.Warn("mail_delivery_failed", "message", "Correo pendiente; se reintentará")
			}
		}
	}
}
func (s *Service) sendNext(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, recipient, body string
	err = tx.QueryRowContext(ctx, `SELECT id,recipient,body FROM mail_outbox WHERE sent_at IS NULL AND attempts<10 AND next_attempt_at<=now() AND created_at>now()-interval '30 minutes' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &recipient, &body)
	if err == sql.ErrNoRows {
		// Expired links and session/rate-limit data are cleaned without retaining mail bodies.
		_, err = tx.ExecContext(ctx, `DELETE FROM mail_outbox WHERE created_at<now()-interval '30 minutes'; DELETE FROM auth_sessions WHERE expires_at<=now(); DELETE FROM password_resets WHERE expires_at<=now(); DELETE FROM auth_rate_limits WHERE expires_at<=now()`)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	sendErr := deliver(recipient, body)
	if sendErr == nil {
		_, err = tx.ExecContext(ctx, `UPDATE mail_outbox SET sent_at=now(),body='',attempts=attempts+1 WHERE id=$1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE mail_outbox SET attempts=attempts+1,next_attempt_at=now()+make_interval(secs=>LEAST(120,5*power(2,attempts))::double precision) WHERE id=$1`, id)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return sendErr
}
