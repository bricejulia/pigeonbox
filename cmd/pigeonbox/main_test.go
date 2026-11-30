package main

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func TestOpenAPICommand(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"openapi"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var spec struct {
		OpenAPI string         `json:"openapi"`
		Paths   map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(out.Bytes(), &spec); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if spec.OpenAPI != "3.1.0" || len(spec.Paths) == 0 {
		t.Fatalf("unexpected spec: %+v", spec)
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run([]string{"nope"}, io.Discard, io.Discard); err == nil {
		t.Fatal("expected error")
	}
}
