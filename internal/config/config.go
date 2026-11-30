// Package config loads pigeonbox configuration from PIGEONBOX_* environment
// variables and matching command-line flags. Flags take precedence over env.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// EnvPrefix is prepended to every flag name to form its environment variable.
const EnvPrefix = "PIGEONBOX_"

// Config holds the runtime configuration for the serve command.
type Config struct {
	HTTPAddr string
	SMTPAddr string
	DataDir  string
	// SMTPDefaultInbox names an inbox that receives unauthenticated mail.
	// Empty means SMTP AUTH is required.
	SMTPDefaultInbox string
	LogLevel         string
	LogFormat        string
	// SecretKey is read from PIGEONBOX_SECRET_KEY only (never a flag, so it
	// does not show in process listings). Empty means use <data-dir>/secret.key.
	SecretKey string
}

// Load parses args (without the program and subcommand name) on top of
// environment variables read through getenv. Positional arguments after the
// flags are returned in rest.
func Load(name string, args []string, getenv func(string) string, stderr io.Writer) (c Config, rest []string, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)

	str := func(p *string, name, def, usage string) {
		if v := getenv(envName(name)); v != "" {
			def = v
		}
		fs.StringVar(p, name, def, fmt.Sprintf("%s (env %s)", usage, envName(name)))
	}

	str(&c.HTTPAddr, "http-addr", ":8025", "HTTP listen address for UI, API and metrics")
	str(&c.SMTPAddr, "smtp-addr", ":1025", "SMTP listen address")
	str(&c.SMTPDefaultInbox, "smtp-default-inbox", "", "inbox name for mail sent without SMTP AUTH (created if missing); empty requires AUTH")
	str(&c.DataDir, "data-dir", "data", "directory for the SQLite database")
	str(&c.LogLevel, "log-level", "info", "log level: debug, info, warn, error")
	str(&c.LogFormat, "log-format", "auto", "log format: auto (JSON unless TTY), json, text")

	c.SecretKey = getenv(EnvPrefix + "SECRET_KEY")

	if err := fs.Parse(args); err != nil {
		return Config{}, nil, err
	}
	return c, fs.Args(), c.validate()
}

// LoadFromOS is Load with the process environment.
func LoadFromOS(name string, args []string) (Config, []string, error) {
	return Load(name, args, os.Getenv, os.Stderr)
}

func (c Config) validate() error {
	var errs []error
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("invalid log-level %q", c.LogLevel))
	}
	switch c.LogFormat {
	case "auto", "json", "text":
	default:
		errs = append(errs, fmt.Errorf("invalid log-format %q", c.LogFormat))
	}
	if c.HTTPAddr == "" {
		errs = append(errs, errors.New("http-addr must not be empty"))
	}
	if c.SMTPAddr == "" {
		errs = append(errs, errors.New("smtp-addr must not be empty"))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("data-dir must not be empty"))
	}
	return errors.Join(errs...)
}

func envName(flagName string) string {
	return EnvPrefix + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}
