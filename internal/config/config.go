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
	HTTPAddr  string
	DataDir   string
	LogLevel  string
	LogFormat string
}

// Load parses args (without the program and subcommand name) on top of
// environment variables read through getenv.
func Load(args []string, getenv func(string) string, stderr io.Writer) (Config, error) {
	var c Config

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)

	str := func(p *string, name, def, usage string) {
		if v := getenv(envName(name)); v != "" {
			def = v
		}
		fs.StringVar(p, name, def, fmt.Sprintf("%s (env %s)", usage, envName(name)))
	}

	str(&c.HTTPAddr, "http-addr", ":8025", "HTTP listen address for UI, API and metrics")
	str(&c.DataDir, "data-dir", "data", "directory for the SQLite database")
	str(&c.LogLevel, "log-level", "info", "log level: debug, info, warn, error")
	str(&c.LogFormat, "log-format", "auto", "log format: auto (JSON unless TTY), json, text")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	return c, c.validate()
}

// LoadFromOS is Load with the process environment.
func LoadFromOS(args []string) (Config, error) {
	return Load(args, os.Getenv, os.Stderr)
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
	if c.DataDir == "" {
		errs = append(errs, errors.New("data-dir must not be empty"))
	}
	return errors.Join(errs...)
}

func envName(flagName string) string {
	return EnvPrefix + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}
