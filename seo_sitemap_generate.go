package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type sitemapLocation struct {
	Loc string `xml:"loc"`
}

type generatedSitemap struct {
	XMLName xml.Name          `xml:"urlset"`
	NS      string            `xml:"xmlns,attr"`
	URLs    []sitemapLocation `xml:"url"`
}

func sitemapBase(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("enter the canonical HTTPS origin, such as https://example.com")
	}
	return u, nil
}

// Conservative export from actual published HTML. No invented clean URLs,
// no redirect or noindex pages, and no cross-origin canonical URLs.
func generateSitemap(ws *Workspace, base *url.URL) ([]byte, int, int, error) {
	out := generatedSitemap{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	skipped := 0
	seen := map[string]bool{}
	for _, name := range ws.Files.sorted() {
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".html" && ext != ".htm" {
			continue
		}
		if strings.EqualFold(filepath.Base(name), "404.html") || strings.EqualFold(filepath.Base(name), "500.html") {
			skipped++
			continue
		}
		fp, err := safeJoin(ws.Publish, name)
		if err != nil {
			return nil, 0, skipped, err
		}
		st, err := os.Stat(fp)
		if err != nil {
			return nil, 0, skipped, err
		}
		if !st.Mode().IsRegular() || st.Size() > 1<<20 {
			skipped++
			continue
		}
		b, err := os.ReadFile(fp)
		if err != nil {
			return nil, 0, skipped, err
		}
		p, err := inspectWorkbenchHTML(bytes.NewReader(b), name)
		if err != nil {
			return nil, 0, skipped, err
		}
		if p.Noindex || p.MetaRefresh {
			skipped++
			continue
		}
		u := *base
		u.Path = "/" + name
		if filepath.Base(name) == "index.html" {
			u.Path = strings.TrimSuffix(u.Path, "index.html")
		}
		if p.Canonical {
			c, err := url.Parse(p.CanonicalRaw)
			if err != nil || c.RawQuery != "" || c.ForceQuery || c.Fragment != "" || c.User != nil {
				skipped++
				continue
			}
			c = u.ResolveReference(c)
			if c.Scheme != u.Scheme || !strings.EqualFold(c.Host, u.Host) || c.Path != u.Path {
				// A non-self canonical may point to a duplicate or a route
				// whose existence cannot be established from these files.
				skipped++
				continue
			}
		}
		if !seen[u.String()] {
			seen[u.String()] = true
			out.URLs = append(out.URLs, sitemapLocation{Loc: u.String()})
		}
	}
	if len(out.URLs) == 0 {
		return nil, 0, skipped, errors.New("no eligible static HTML pages found")
	}
	sort.Slice(out.URLs, func(i, j int) bool { return out.URLs[i].Loc < out.URLs[j].Loc })
	b, err := xml.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, 0, skipped, err
	}
	return append([]byte(xml.Header), append(b, '\n')...), len(out.URLs), skipped, nil
}

func apiGeneratedSitemap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Origin string `json:"origin"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	base, err := sitemapBase(req.Origin)
	if err != nil {
		writeErr(w, err)
		return
	}
	ws, err := studioWorkspace(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	defer ws.Close()
	b, n, skipped, err := generateSitemap(ws, base)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"xml": string(b), "entries": n, "skipped": skipped, "url": fmt.Sprintf("%s://%s/sitemap.xml", base.Scheme, base.Host), "note": "Candidate sitemap only. Review custom routes, robots rules and canonical choices before publishing. Existing sitemap and live files are unchanged."})
}
