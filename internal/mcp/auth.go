package mcp

import (
	"net/http"

	"github.com/bricejulia/pigeonbox/internal/authz"
)

// authenticate resolves the caller and stores its access in the request
// context. Only API tokens are accepted (and anyone in auth=none mode):
// session cookies are refused so a browser page cannot drive the endpoint
// with the user's login.
func authenticate(d Deps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.Auth == nil {
			unauthorized(w)
			return
		}
		p, err := d.Auth.Authenticate(r)
		if err != nil {
			d.logger().ErrorContext(r.Context(), "mcp authenticate", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if p == nil || (!p.Dev && p.Token == nil) {
			unauthorized(w)
			return
		}
		access, err := authz.Load(r.Context(), p, d.Grants)
		if err != nil {
			d.logger().ErrorContext(r.Context(), "mcp load access", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(authz.WithAccess(r.Context(), access)))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="pigeonbox"`)
	http.Error(w, "API token required: Authorization: Bearer pbx_…", http.StatusUnauthorized)
}
