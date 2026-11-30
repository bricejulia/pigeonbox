package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(t *testing.T, d Deps, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	New(mux, d)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	if rec := serve(t, Deps{}, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body)
	}
}

func TestReadyz(t *testing.T) {
	okCheck := func(context.Context) error { return nil }
	badCheck := func(context.Context) error { return errors.New("db down") }

	if rec := serve(t, Deps{Readiness: []ReadinessCheck{okCheck}}, "/readyz"); rec.Code != http.StatusOK {
		t.Fatalf("ready: %d", rec.Code)
	}
	if rec := serve(t, Deps{Readiness: []ReadinessCheck{okCheck, badCheck}}, "/readyz"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("not ready: %d", rec.Code)
	}
}

func TestVersion(t *testing.T) {
	rec := serve(t, Deps{Version: "v1.2.3"}, "/api/v1/version")
	var body struct{ Version string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Version != "v1.2.3" {
		t.Fatalf("version: %q", body.Version)
	}
}

func TestOpenAPIHidesProbes(t *testing.T) {
	a := New(http.NewServeMux(), Deps{})
	spec := a.OpenAPI()
	if spec.OpenAPI != "3.1.0" {
		t.Fatalf("openapi version %s", spec.OpenAPI)
	}
	if _, ok := spec.Paths["/healthz"]; ok {
		t.Fatal("probes must be hidden from spec")
	}
	if _, ok := spec.Paths["/api/v1/version"]; !ok {
		t.Fatal("version op missing from spec")
	}
}
