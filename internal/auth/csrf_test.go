package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSRFRequiresOriginAndToken(t *testing.T) {
	s := &Service{Origin: "https://odyss.example"}
	token := randomToken()
	req := httptest.NewRequest("POST", "https://odyss.example/api/v1/auth/login", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: token})
	req.Header.Set("X-CSRF-Token", token)
	for _, origin := range []string{"", "https://attacker.example"} {
		req.Header.Set("Origin", origin)
		if s.csrfCheck(req) == nil {
			t.Fatalf("accepted origin %q", origin)
		}
	}
	req.Header.Set("Origin", s.Origin)
	if err := s.csrfCheck(req); err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-CSRF-Token", randomToken())
	if s.csrfCheck(req) == nil {
		t.Fatal("accepted mismatching token")
	}
}
func TestSessionCookieFlags(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s := &Service{Secure: secure}
		recorder := httptest.NewRecorder()
		s.finish(recorder, 200, "student", randomToken(), randomToken())
		cookies := recorder.Result().Cookies()
		if len(cookies) != 2 {
			t.Fatal("expected session and csrf cookies")
		}
		for _, cookie := range cookies {
			if cookie.Secure != secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge != int(sessionTTL.Seconds()) {
				t.Fatalf("invalid cookie flags: %s", cookie.Name)
			}
			if cookie.HttpOnly != (cookie.Name == sessionCookie) {
				t.Fatalf("invalid HttpOnly: %s", cookie.Name)
			}
		}
	}
}
