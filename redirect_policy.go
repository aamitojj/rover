package main

import (
	"errors"
	"net/http"
	"strings"
)

// errUnsafeRedirect is returned when a redirect would send a request that
// carries credentials to another host or from https to http.
var errUnsafeRedirect = errors.New("refusing a redirect to another host or to plain http")

// sameOriginRedirect is a CheckRedirect for clients that send credentials.
// Go keeps Authorization on a same-host https -> http redirect, and forwards
// custom auth headers (PRIVATE-TOKEN, apikey, x-api-key) to other hosts, so a
// redirect is followed only when it keeps the same scheme and host.
func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	prev := via[len(via)-1].URL
	if !strings.EqualFold(req.URL.Scheme, prev.Scheme) || !strings.EqualFold(req.URL.Host, prev.Host) {
		return errUnsafeRedirect
	}
	if req.URL.User != nil {
		return errUnsafeRedirect
	}
	return nil
}

// credentialHTTP is a client for requests that carry credentials and would
// otherwise use http.DefaultClient.
var credentialHTTP = &http.Client{CheckRedirect: sameOriginRedirect}

// aiRedirect is the redirect policy for AI provider requests. Besides the
// same-host, same-scheme rule, the target must pass the custom address check,
// so a redirect can never move a request to plain http on a public host.
func aiRedirect(req *http.Request, via []*http.Request) error {
	if err := sameOriginRedirect(req, via); err != nil {
		return err
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errUnsafeRedirect
	}
	return checkCustomBase(req.URL.String())
}

// noRedirect stops a client from following redirects.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
