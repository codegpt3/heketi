package heketiclient

import "testing"

func TestNewRequiresURLAndUser(t *testing.T) {
	if _, err := New("", "admin", "key"); err == nil {
		t.Fatal("expected error for empty url")
	}
	if _, err := New("http://heketi:8080", "", "key"); err == nil {
		t.Fatal("expected error for empty user")
	}
	if _, err := New("http://heketi:8080", "admin", ""); err != nil {
		t.Fatalf("empty key must be allowed: %v", err)
	}
}
