package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(h http.Handler, p string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
	return rec
}

func TestHandler(t *testing.T) {
	h := Handler(fstest.MapFS{
		"index.html":                  {Data: []byte("<html>app</html>")},
		"favicon.png":                 {Data: []byte("png")},
		"_app/immutable/entry.abc.js": {Data: []byte("js")},
	})

	tests := []struct {
		path, wantBody, wantCache string
		wantCode                  int
	}{
		{"/", "app", "no-cache", 200},
		{"/inbox/42", "app", "no-cache", 200},
		{"/favicon.png", "png", "no-cache", 200},
		{"/_app/immutable/entry.abc.js", "js", "immutable", 200},
		{"/missing.js", "", "", 404},
	}
	for _, tt := range tests {
		rec := get(h, tt.path)
		if rec.Code != tt.wantCode {
			t.Errorf("%s: code %d, want %d", tt.path, rec.Code, tt.wantCode)
			continue
		}
		if !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("%s: body %q", tt.path, rec.Body)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), tt.wantCache) {
			t.Errorf("%s: cache-control %q", tt.path, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestPlaceholderWhenNotBuilt(t *testing.T) {
	rec := get(Handler(fstest.MapFS{}), "/anything")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "not built") {
		t.Fatalf("placeholder: %d %s", rec.Code, rec.Body)
	}
}
