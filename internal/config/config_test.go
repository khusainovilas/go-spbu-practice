package config

import (
	"reflect"
	"testing"
)

func TestEnv(t *testing.T) {
	t.Setenv("TEST_ENV_VALUE", "custom")
	if got := Env("TEST_ENV_VALUE", "fallback"); got != "custom" {
		t.Fatalf("expected env value, got %q", got)
	}
	t.Setenv("TEST_ENV_EMPTY", "")
	if got := Env("TEST_ENV_EMPTY", "fallback"); got != "fallback" {
		t.Fatalf("expected fallback, got %q", got)
	}
}

func TestRequired(t *testing.T) {
	t.Setenv("TEST_REQUIRED", "")
	if _, err := Required("TEST_REQUIRED"); err == nil {
		t.Fatal("expected required error")
	}
	t.Setenv("TEST_REQUIRED", "value")
	got, err := Required("TEST_REQUIRED")
	if err != nil || got != "value" {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestKafkaBrokers(t *testing.T) {
	t.Setenv("KAFKA_BROKERS", "kafka:9092, localhost:9093,,")
	got, err := KafkaBrokers()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"kafka:9092", "localhost:9093"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	t.Setenv("KAFKA_BROKERS", " , ")
	if _, err := KafkaBrokers(); err == nil {
		t.Fatal("expected empty brokers error")
	}
}
