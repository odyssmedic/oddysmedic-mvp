package auth

import "testing"

func TestPasswordHash(t *testing.T) {
	hash := hashPassword("a-long-test-password")
	if !verifyPassword("a-long-test-password", hash) {
		t.Fatal("password rejected")
	}
	if verifyPassword("a-wrong-test-password", hash) {
		t.Fatal("wrong password accepted")
	}
	if verifyPassword("anything", "$argon2id$v=19$m=1,t=0,p=0$bad$bad") {
		t.Fatal("invalid hash accepted")
	}
	if hash == hashPassword("a-long-test-password") {
		t.Fatal("salt reused")
	}
}
func TestNormalizeEmailAndPassword(t *testing.T) {
	value, err := normalizeEmail("  USER@EXAMPLE.COM ")
	if err != nil || value != "user@example.com" {
		t.Fatalf("%q %v", value, err)
	}
	for _, v := range []string{"Name <a@b.com>", "not-email", "a@b.com\r\nBcc:x@y.com"} {
		if _, err := normalizeEmail(v); err == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	if validPassword("short") == nil {
		t.Fatal("short password accepted")
	}
}
