// Command pigeonbox runs the pigeonbox email sandbox.
package main

import (
	"context"
	"encoding/json"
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
  pigeonbox serve [flags]   start the server (run "pigeonbox serve -h" for flags)
  pigeonbox openapi         print the OpenAPI spec as JSON
  pigeonbox version         print the version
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
	cfg, err := config.LoadFromOS(args)
	if err != nil {
		return err
	}
	log := logging.New(os.Stderr, cfg.LogLevel, cfg.LogFormat)
	log.Info("starting pigeonbox", "version", version)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Run(ctx, cfg, version, log)
}

func writeOpenAPI(w io.Writer) error {
	a := api.New(http.NewServeMux(), api.Deps{Version: version})
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(a.OpenAPI())
}
