package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hostpanel/prov"
)

func validSitemapProperty(property, raw, domain string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "/sitemap.xml" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" || (host != domain && host != "www."+domain) {
		return false
	}
	if strings.HasPrefix(property, "sc-domain:") {
		d := strings.ToLower(strings.TrimPrefix(property, "sc-domain:"))
		return d != "" && (host == d || strings.HasSuffix(host, "."+d))
	}
	p, err := url.Parse(property)
	return err == nil && p.Scheme == "https" && strings.EqualFold(p.Host, u.Host) && (p.Path == "/" || p.Path == "") && p.User == nil && p.RawQuery == "" && p.Fragment == ""
}

func apiSubmitSitemap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL       string `json:"url"`
		Confirmed bool   `json:"confirmed"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if !req.Confirmed {
		writeErr(w, errors.New("confirm the sitemap is already published and ready to submit"))
		return
	}
	c := snapshotConfig()
	s := findSite(&c, r.PathValue("slug"))
	if s == nil || s.Archived || s.Disabled {
		writeErr(w, errors.New("choose an active project"))
		return
	}
	id := siteServiceID(s, "seo", "search-console")
	a := findIntegration(&c, id)
	if id == "" || a == nil || a.Provider != "search-console" || a.Status == "disconnected" {
		writeErr(w, errors.New("assign a Search Console integration to this project; a write-authorised credential is required"))
		return
	}
	// Do not reuse the general Google login or an unassigned account.
	cr := integCred(a)
	property := firstNonEmpty(cr["site_url"], cr["site"])
	if property == "" || !validSitemapProperty(property, req.URL, s.Domain) {
		writeErr(w, errors.New("the sitemap must match the assigned Search Console property and the project's domain"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if err := prov.GSCSubmitSitemap(ctx, integTransport(), cr, property, req.URL); err != nil {
		// Provider text may contain account information; keep the UI generic.
		writeErr(w, errors.New("Google did not accept the submission; verify property ownership, write scope and credentials"))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "note": "Google accepted the sitemap submission request. This does not prove that the sitemap was fetched or that any URL is indexed."})
}
