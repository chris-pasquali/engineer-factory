package hello

import "testing"

func TestHello(t *testing.T) {
	if got := Hello(); got != "hello, factory" {
		t.Fatalf("Hello() = %q, want %q", got, "hello, factory")
	}
}
