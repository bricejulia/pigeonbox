package config

import (
	"io"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, _, err := Load("serve", nil, env(nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8025" || c.LogLevel != "info" || c.LogFormat != "auto" || c.DataDir != "data" || c.SMTPAddr != ":1025" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestEnvThenFlagPrecedence(t *testing.T) {
	e := env(map[string]string{"PIGEONBOX_HTTP_ADDR": ":9000", "PIGEONBOX_LOG_LEVEL": "debug", "PIGEONBOX_SECRET_KEY": "k"})

	c, _, err := Load("serve", nil, e, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":9000" || c.LogLevel != "debug" || c.SecretKey != "k" {
		t.Fatalf("env not applied: %+v", c)
	}

	c, rest, err := Load("serve", []string{"--http-addr", ":9100", "positional"}, e, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0] != "positional" {
		t.Fatalf("rest args: %v", rest)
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
		{"--smtp-addr", ""},
		{"--secret-key", "x"}, // env only, no flag
	} {
		if _, _, err := Load("serve", args, env(nil), io.Discard); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}
