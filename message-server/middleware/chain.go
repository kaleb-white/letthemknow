package middleware

import (
	"net/http"
	"slices"
)

type Chain []func(http.Handler) http.Handler

func (c *Chain) Then(h http.Handler) http.Handler {
	return c.then(h)
}

func (c Chain) then(h http.Handler) http.Handler {
	for _, mw := range slices.Backward(c) {
		h = mw(h)
	}
	return h
}

func (c *Chain) Continue(m func(http.Handler) http.Handler) *Chain {
	newChain := Chain{}
	for _, existingM := range *c {
		newChain = append(newChain, existingM)
	}
	newChain = append(newChain, m)
	return &newChain
}
