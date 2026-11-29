package config

import (
	"io"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(nil, env(nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8025" || c.LogLevel != "info" || c.LogFormat != "auto" || c.DataDir != "data" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestEnvThenFlagPrecedence(t *testing.T) {
	e := env(map[string]string{"PIGEONBOX_HTTP_ADDR": ":9000", "PIGEONBOX_LOG_LEVEL": "debug"})

	c, err := Load(nil, e, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":9000" || c.LogLevel != "debug" {
		t.Fatalf("env not applied: %+v", c)
	}

	c, err = Load([]string{"--http-addr", ":9100"}, e, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":9100" {
		t.Fatalf("flag should override env, got %q", c.HTTPAddr)
	}
	if c.LogLevel != "debug" {
		t.Fatalf("env should still apply to other keys, got %q", c.LogLevel)
	}
}

func TestValidation(t *testing.T) {
	for _, args := range [][]string{
		{"--log-level", "loud"},
		{"--log-format", "xml"},
		{"--http-addr", ""},
		{"--data-dir", ""},
		{"extra"},
	} {
		if _, err := Load(args, env(nil), io.Discard); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}
