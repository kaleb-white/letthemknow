package middleware

import (
	"net/http"
	"slices"
)

type Chain []func(http.Handler) http.Handler

func (c *Chain) FinishWith(h http.Handler) http.Handler {
	return c.then(h)
}

func (c Chain) then(h http.Handler) http.Handler {
	for _, mw := range slices.Backward(c) {
		h = mw(h)
	}
	return h
}
