package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRecoveryDisabledDoesNotUseDatabase(t *testing.T) {
	t.Setenv("PASSWORD_RECOVERY_ENABLED", "false")
	service, err := New(nil, "https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	if !service.RecoveryDisabled {
		t.Fatal("recovery must be off by default")
	}
	mux := http.NewServeMux()
	service.Register(mux)
	for _, path := range []string{"forgot-password", "reset-password"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/auth/"+path, nil))
		if response.Code != 503 {
			t.Fatalf("%s: %d", path, response.Code)
		}
	}
}
