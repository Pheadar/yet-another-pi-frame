package main

import "testing"

func TestAssetsVersion(t *testing.T) {
	a := assetsVersion()
	if len(a) != 16 {
		t.Fatalf("assetsVersion = %q, want 16 hex chars", a)
	}
	if b := assetsVersion(); a != b {
		t.Fatalf("assetsVersion not stable: %q then %q", a, b)
	}
}
