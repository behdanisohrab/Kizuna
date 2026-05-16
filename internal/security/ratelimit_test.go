package security

import "testing"

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, 2)
	if !l.Allow("1.1.1.1") || !l.Allow("1.1.1.1") {
		t.Fatal("expected initial allows")
	}
	if l.Allow("1.1.1.1") {
		t.Fatal("expected limited request")
	}
}
