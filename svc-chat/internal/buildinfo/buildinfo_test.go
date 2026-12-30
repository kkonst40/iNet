package buildinfo

import "testing"

func TestStringPrefersLinkerVersion(t *testing.T) {
	previous := Version
	t.Cleanup(func() { Version = previous })

	Version = "v1.2.3"
	if got := String(); got != "v1.2.3" {
		t.Fatalf("String() = %q, want %q", got, "v1.2.3")
	}
}

func TestStringFallsBackToNonEmptyVersion(t *testing.T) {
	previous := Version
	t.Cleanup(func() { Version = previous })

	Version = ""
	if got := String(); got == "" {
		t.Fatal("String() returned empty version")
	}
}
