package main

import "testing"

func TestEnv(t *testing.T) {
	t.Setenv("TEST_ENV_VALUE", "custom")
	if got := env("TEST_ENV_VALUE", "fallback"); got != "custom" {
		t.Fatalf("expected env value, got %q", got)
	}
	t.Setenv("TEST_ENV_EMPTY", "")
	if got := env("TEST_ENV_EMPTY", "fallback"); got != "fallback" {
		t.Fatalf("expected fallback, got %q", got)
	}
}
