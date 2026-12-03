// Package config loads pigeonbox configuration from PIGEONBOX_* environment
// variables and matching command-line flags. Flags take precedence over env.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// EnvPrefix is prepended to every flag name to form its environment variable.
const EnvPrefix = "PIGEONBOX_"

// Config holds the runtime configuration for the serve command.
type Config struct {
	HTTPAddr string
	SMTPAddr string
	// SMTPPublicAddr is the host:port apps use to reach SMTP, shown in inbox
	// settings. Empty derives it from base-url and smtp-addr.
	SMTPPublicAddr string
	DataDir        string
	// SMTPDefaultInbox names an inbox that receives unauthenticated mail.
	// Empty means SMTP AUTH is required.
	SMTPDefaultInbox string
	// SMTPTLSCert and SMTPTLSKey enable STARTTLS with a certificate from disk.
	SMTPTLSCert string
	SMTPTLSKey  string
	// SMTPTLSSelfSigned enables STARTTLS with a generated certificate.
	SMTPTLSSelfSigned bool
	// SMTPRequireTLS rejects AUTH before STARTTLS.
	SMTPRequireTLS bool
	// SMTPMaxMessageBytes is the global message size limit. Inboxes may
	// lower it but not raise it.
	SMTPMaxMessageBytes int64
	LogLevel            string
	LogFormat           string
	// Auth is "oidc" or "none" (development: no login, everyone is admin).
	Auth string
	// BaseURL is the public URL of the UI (e.g. https://mail.example.com),
	// used for the OIDC redirect URI and Secure cookies.
	BaseURL      string
	OIDCIssuer   string
	OIDCClientID string
	// OIDCClientSecret is read from PIGEONBOX_OIDC_CLIENT_SECRET only.
	OIDCClientSecret string
	OIDCScopes       []string
	// MCP serves the Model Context Protocol endpoint at /mcp.
	MCP bool
	// RetentionInterval is how often expired messages are deleted.
	RetentionInterval time.Duration
	// AdminEmails are created or promoted to admin at every start; never
	// demoted (removing an email from the list changes nothing).
	AdminEmails []string
	// SecretKey is read from PIGEONBOX_SECRET_KEY only (never a flag, so it
	// does not show in process listings). Empty means use <data-dir>/secret.key.
	SecretKey string
}

// Load parses args (without the program and subcommand name) on top of
// environment variables read through getenv. Positional arguments after the
// flags are returned in rest. extra registers subcommand-specific flags.
func Load(name string, args []string, getenv func(string) string, stderr io.Writer, extra ...func(*flag.FlagSet)) (c Config, rest []string, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	for _, f := range extra {
		f(fs)
	}

	var envErrs []error
	str := func(p *string, name, def, usage string) {
		if v := getenv(envName(name)); v != "" {
			def = v
		}
		fs.StringVar(p, name, def, fmt.Sprintf("%s (env %s)", usage, envName(name)))
	}

	str(&c.HTTPAddr, "http-addr", ":8025", "HTTP listen address for UI, API and metrics")
	str(&c.SMTPAddr, "smtp-addr", ":1025", "SMTP listen address")
	str(&c.SMTPPublicAddr, "smtp-public-addr", "", "host:port apps use to reach SMTP, shown in inbox settings (default: base-url host + smtp-addr port)")
	str(&c.SMTPDefaultInbox, "smtp-default-inbox", "", "inbox name for mail sent without SMTP AUTH (created if missing); empty requires AUTH")
	boolean := func(p *bool, name string, def bool, usage string) {
		if v := getenv(envName(name)); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				envErrs = append(envErrs, fmt.Errorf("%s: invalid boolean %q", envName(name), v))
			}
			def = b
		}
		fs.BoolVar(p, name, def, fmt.Sprintf("%s (env %s)", usage, envName(name)))
	}

	size := func(p *int64, name, def, usage string) {
		if v := getenv(envName(name)); v != "" {
			def = v
		}
		*p, _ = parseSize(def)
		fs.Func(name, fmt.Sprintf("%s, e.g. 25M (env %s, default %s)", usage, envName(name), def), func(v string) (err error) {
			*p, err = parseSize(v)
			return err
		})
		if _, err := parseSize(def); err != nil {
			envErrs = append(envErrs, fmt.Errorf("%s: %w", envName(name), err))
		}
	}

	size(&c.SMTPMaxMessageBytes, "smtp-max-message-bytes", "25M", "maximum SMTP message size")
	str(&c.SMTPTLSCert, "smtp-tls-cert", "", "PEM certificate file for SMTP STARTTLS")
	str(&c.SMTPTLSKey, "smtp-tls-key", "", "PEM private key file for SMTP STARTTLS")
	boolean(&c.SMTPTLSSelfSigned, "smtp-tls-self-signed", false, "offer SMTP STARTTLS with a generated self-signed certificate")
	boolean(&c.SMTPRequireTLS, "smtp-require-tls", false, "reject SMTP AUTH until STARTTLS is done")
	boolean(&c.MCP, "mcp", true, "serve the MCP endpoint for AI agents at /mcp (API tokens only)")
	str(&c.DataDir, "data-dir", "data", "directory for the SQLite database")
	str(&c.LogLevel, "log-level", "info", "log level: debug, info, warn, error")
	str(&c.LogFormat, "log-format", "auto", "log format: auto (JSON unless TTY), json, text")

	str(&c.Auth, "auth", "oidc", "authentication: oidc, or none for local development (everyone is admin)")
	str(&c.BaseURL, "base-url", "", "public URL of pigeonbox, e.g. https://mail.example.com (required with auth=oidc)")
	str(&c.OIDCIssuer, "oidc-issuer", "", "OpenID Connect issuer URL (discovery)")
	str(&c.OIDCClientID, "oidc-client-id", "", "OpenID Connect client ID")
	var scopes string
	str(&scopes, "oidc-scopes", "openid email profile", "space-separated OIDC scopes")
	dur := func(p *time.Duration, name string, def time.Duration, usage string) {
		if v := getenv(envName(name)); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				envErrs = append(envErrs, fmt.Errorf("%s: invalid duration %q", envName(name), v))
			} else {
				def = d
			}
		}
		fs.DurationVar(p, name, def, fmt.Sprintf("%s (env %s)", usage, envName(name)))
	}
	dur(&c.RetentionInterval, "retention-interval", 5*time.Minute, "how often expired and excess messages are deleted, e.g. 5m")
	var adminEmails string
	str(&adminEmails, "admin-emails", "", "comma-separated emails created or promoted to admin at start (never demoted)")

	c.SecretKey = getenv(EnvPrefix + "SECRET_KEY")
	c.OIDCClientSecret = getenv(EnvPrefix + "OIDC_CLIENT_SECRET")

	if err := errors.Join(envErrs...); err != nil {
		return Config{}, nil, err
	}
	if err := fs.Parse(args); err != nil {
		return Config{}, nil, err
	}
	c.OIDCScopes = strings.Fields(scopes)
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	for e := range strings.SplitSeq(adminEmails, ",") {
		if e = strings.TrimSpace(e); e != "" {
			c.AdminEmails = append(c.AdminEmails, e)
		}
	}
	return c, fs.Args(), c.validate()
}

// LoadFromOS is Load with the process environment.
func LoadFromOS(name string, args []string, extra ...func(*flag.FlagSet)) (Config, []string, error) {
	return Load(name, args, os.Getenv, os.Stderr, extra...)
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
	if (c.SMTPTLSCert == "") != (c.SMTPTLSKey == "") {
		errs = append(errs, errors.New("smtp-tls-cert and smtp-tls-key must be set together"))
	}
	if c.SMTPTLSCert != "" && c.SMTPTLSSelfSigned {
		errs = append(errs, errors.New("smtp-tls-self-signed cannot be combined with smtp-tls-cert"))
	}
	if c.SMTPRequireTLS && c.SMTPTLSCert == "" && !c.SMTPTLSSelfSigned {
		errs = append(errs, errors.New("smtp-require-tls needs smtp-tls-cert/key or smtp-tls-self-signed"))
	}
	if c.Auth != "none" && c.Auth != "oidc" {
		errs = append(errs, fmt.Errorf("invalid auth %q (want oidc or none)", c.Auth))
	}
	if c.RetentionInterval < 10*time.Second {
		errs = append(errs, errors.New("retention-interval must be at least 10s"))
	}
	if c.SMTPMaxMessageBytes <= 0 {
		errs = append(errs, errors.New("smtp-max-message-bytes must be positive"))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("data-dir must not be empty"))
	}
	return errors.Join(errs...)
}

// parseSize parses a byte count with an optional binary suffix K, M or G
// (e.g. "512K", "25M", "1048576").
func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	s = strings.TrimSuffix(strings.TrimSuffix(s, "B"), "I")
	mult := int64(1)
	if n := len(s); n > 0 {
		switch s[n-1] {
		case 'K':
			mult = 1 << 10
		case 'M':
			mult = 1 << 20
		case 'G':
			mult = 1 << 30
		}
		if mult > 1 {
			s = s[:n-1]
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return v * mult, nil
}

func envName(flagName string) string {
	return EnvPrefix + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

// ValidateServe checks settings only the server needs (CLI commands that just
// open the data directory do not need OIDC settings).
func (c Config) ValidateServe() error {
	if c.Auth != "oidc" {
		return nil
	}
	var errs []error
	var missing []string
	for name, v := range map[string]string{"base-url": c.BaseURL, "oidc-issuer": c.OIDCIssuer, "oidc-client-id": c.OIDCClientID} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		errs = append(errs, fmt.Errorf("auth=oidc needs %s (or set PIGEONBOX_AUTH=none for local development)", strings.Join(missing, ", ")))
	}
	if u, err := url.Parse(c.BaseURL); c.BaseURL != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "") {
		errs = append(errs, fmt.Errorf("invalid base-url %q (want http(s)://host[:port])", c.BaseURL))
	}
	if !slices.Contains(c.OIDCScopes, "openid") {
		errs = append(errs, errors.New("oidc-scopes must include openid"))
	}
	return errors.Join(errs...)
}

// SMTPPublic returns the SMTP host and port apps should use.
func (c Config) SMTPPublic() (host string, port int) {
	host, portStr, err := net.SplitHostPort(c.SMTPPublicAddr)
	if err != nil || c.SMTPPublicAddr == "" {
		host = "localhost"
		if u, err := url.Parse(c.BaseURL); err == nil && u.Hostname() != "" {
			host = u.Hostname()
		}
		_, portStr, _ = net.SplitHostPort(c.SMTPAddr)
	}
	port, err = strconv.Atoi(portStr)
	if err != nil {
		port = 1025
	}
	return host, port
}
