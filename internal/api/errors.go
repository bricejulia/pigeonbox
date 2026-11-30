package api

import (
	"errors"

	"github.com/danielgtaylor/huma/v2"

	"github.com/bricejulia/pigeonbox/internal/store"
)

// storeErr maps store sentinel errors to HTTP errors. Other errors become a
// 500 without leaking details.
func storeErr(err error, what string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return huma.Error404NotFound(what + " not found")
	case errors.Is(err, store.ErrInvalid):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, store.ErrConflict):
		return huma.Error409Conflict(err.Error())
	default:
		return huma.Error500InternalServerError("internal error", err)
	}
}
