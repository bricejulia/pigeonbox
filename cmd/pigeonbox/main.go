// Command pigeonbox runs the pigeonbox email sandbox.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/bricejulia/pigeonbox/internal/api"
	"github.com/bricejulia/pigeonbox/internal/config"
	"github.com/bricejulia/pigeonbox/internal/logging"
	"github.com/bricejulia/pigeonbox/internal/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `pigeonbox — self-hosted email sandbox

Usage:
  pigeonbox serve [flags]                start the server (run "pigeonbox serve -h" for flags)
  pigeonbox inbox create [flags] <name>  create an inbox and print its SMTP credentials
  pigeonbox openapi                      print the OpenAPI spec as JSON
  pigeonbox version                      print the version
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "inbox":
		return inboxCmd(args[1:], stdout)
	case "openapi":
		return writeOpenAPI(stdout)
	case "version":
		_, err := fmt.Fprintln(stdout, version)
		return err
	case "help", "-h", "--help":
		_, err := fmt.Fprint(stdout, usage)
		return err
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func serve(args []string) error {
	cfg, rest, err := config.LoadFromOS("serve", args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return fmt.Errorf("unexpected arguments: %v", rest)
	}
	log := logging.New(os.Stderr, cfg.LogLevel, cfg.LogFormat)
	log.Info("starting pigeonbox", "version", version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Run(ctx, cfg, version, log)
}

func inboxCmd(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "create" {
		return errors.New(`usage: pigeonbox inbox create [flags] <name>`)
	}
	cfg, rest, err := config.LoadFromOS("inbox create", args[1:])
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New(`usage: pigeonbox inbox create [flags] <name>`)
	}
	log := logging.New(os.Stderr, cfg.LogLevel, cfg.LogFormat)

	ctx := context.Background()
	app, err := server.Open(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer func() { _ = app.Close() }()

	in, creds, err := app.Inbox.Create(ctx, rest[0])
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Inbox:    %s (%s)\nSMTP:     %s\nUsername: %s\nPassword: %s\n",
		in.Name, in.ID, cfg.SMTPAddr, creds.Username, creds.Password)
	return err
}

func writeOpenAPI(w io.Writer) error {
	a := api.New(http.NewServeMux(), api.Deps{Version: version})
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(a.OpenAPI())
}
