package api

import (
	"net/http"

	"github.com/WiFiGUY512/aeolus/internal/access"
)

// asKey is the context key of a request the manager makes of its own API,
// in its own process, as one of its accounts (0205). Only code in the
// manager can put it there: no request from outside carries it.
type asKey struct{}

// asAccount is the account a request the manager made of itself is made
// as, if it is one.
func asAccount(r *http.Request) (access.AccountID, bool) {
	who, ok := r.Context().Value(asKey{}).(access.AccountID)
	return who, ok
}
