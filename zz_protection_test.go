package main

import "testing"

// temporary: proves a failing check blocks merging into main
func TestProtectionCheck(t *testing.T) { t.Fatal("deliberate failure") }
