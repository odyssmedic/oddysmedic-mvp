package platform

import (
	"strings"
	"testing"
)

func TestProductionEnvironment(t *testing.T) {
	good := map[string]string{
		"APP_ENV": "production", "DEMO_MODE": "false", "AUTH_DEMO_TOKENS": "false", "SEED_SOFTWARE_FIXTURES": "false",
		"DATABASE_URL": "postgres://test:test@db.example/content?sslmode=verify-full", "WEB_ORIGIN": "https://app.example", "LSTM_URL": "https://neural.example",
		"SERVICE_TOKEN": strings.Repeat("a", 64), "LSTM_SERVICE_TOKEN": strings.Repeat("b", 64), "PASSWORD_RECOVERY_ENABLED": "false",
	}
	for key, value := range good {
		t.Setenv(key, value)
	}
	if err := CheckEnvironment(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, value string }{
		{"DATABASE_URL", "postgres://test:test@db.example/content?sslmode=disable"}, {"WEB_ORIGIN", "http://app.example"}, {"WEB_ORIGIN", "https://app.example/path"},
		{"SERVICE_TOKEN", "local-service-token"}, {"LSTM_SERVICE_TOKEN", ""}, {"AUTH_DEMO_TOKENS", "true"}, {"DEMO_MODE", "true"}, {"SEED_SOFTWARE_FIXTURES", "true"}, {"PASSWORD_RECOVERY_ENABLED", "true"}, {"LSTM_URL", "http://neural.example"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if CheckEnvironment() == nil {
				t.Fatal("accepted unsafe production configuration")
			}
		})
	}
}
