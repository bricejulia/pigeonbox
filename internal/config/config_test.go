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
		{"--smtp-tls-cert", "c.pem"},
		{"--smtp-tls-cert", "c.pem", "--smtp-tls-key", "k.pem", "--smtp-tls-self-signed"},
		{"--smtp-require-tls"},
	} {
		if _, _, err := Load("serve", args, env(nil), io.Discard); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
}

func TestTLSOptions(t *testing.T) {
	c, _, err := Load("serve", []string{"--smtp-require-tls"}, env(map[string]string{"PIGEONBOX_SMTP_TLS_SELF_SIGNED": "true"}), io.Discard)
	if err != nil || !c.SMTPTLSSelfSigned || !c.SMTPRequireTLS {
		t.Fatalf("got %+v %v", c, err)
	}
	if _, _, err := Load("serve", nil, env(map[string]string{"PIGEONBOX_SMTP_REQUIRE_TLS": "maybe"}), io.Discard); err == nil {
		t.Fatal("invalid boolean env should fail")
	}
}

func TestSize(t *testing.T) {
	c, _, err := Load("serve", nil, env(nil), io.Discard)
	if err != nil || c.SMTPMaxMessageBytes != 25<<20 {
		t.Fatalf("default: %d %v", c.SMTPMaxMessageBytes, err)
	}
	c, _, err = Load("serve", []string{"--smtp-max-message-bytes", "512K"}, env(map[string]string{"PIGEONBOX_SMTP_MAX_MESSAGE_BYTES": "1G"}), io.Discard)
	if err != nil || c.SMTPMaxMessageBytes != 512<<10 {
		t.Fatalf("flag: %d %v", c.SMTPMaxMessageBytes, err)
	}
	for in, want := range map[string]int64{"1048576": 1 << 20, "10MB": 10 << 20, "2MiB": 2 << 20, "1g": 1 << 30} {
		if got, err := parseSize(in); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "M", "-1", "1.5M", "ten"} {
		if _, err := parseSize(bad); err == nil {
			t.Errorf("parseSize(%q) should fail", bad)
		}
	}
	if _, _, err := Load("serve", []string{"--smtp-max-message-bytes", "0"}, env(nil), io.Discard); err == nil {
		t.Error("zero size should fail")
	}
	if _, _, err := Load("serve", nil, env(map[string]string{"PIGEONBOX_SMTP_MAX_MESSAGE_BYTES": "lots"}), io.Discard); err == nil {
		t.Error("bad env size should fail")
	}
}

func TestAdminEmails(t *testing.T) {
	env := map[string]string{"PIGEONBOX_ADMIN_EMAILS": " a@x.test, ,b@x.test "}
	c, _, err := Load("serve", nil, func(k string) string { return env[k] }, io.Discard)
	if err != nil || len(c.AdminEmails) != 2 || c.AdminEmails[0] != "a@x.test" || c.AdminEmails[1] != "b@x.test" {
		t.Fatalf("%q %v", c.AdminEmails, err)
	}
}
