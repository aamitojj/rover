package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

type workbenchSEOPage struct {
	File         string   `json:"file"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Words        int      `json:"words"`
	H1           int      `json:"h1"`
	Links        int      `json:"internal_link_candidates"`
	MissingAlt   int      `json:"missing_alt"`
	Canonical    bool     `json:"canonical"`
	Noindex      bool     `json:"noindex"`
	CanonicalURL string   `json:"canonical_url,omitempty"`
	CanonicalRaw string   `json:"-"`
	MetaRefresh  bool     `json:"meta_refresh"`
	BrokenLinks  []string `json:"broken_internal_links,omitempty"`
	BodyHash     string   `json:"-"`
	Hrefs        []string `json:"-"`
	Findings     []string `json:"findings"`
}

func seoAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return strings.TrimSpace(a.Val), true
		}
	}
	return "", false
}

func inspectWorkbenchHTML(r io.Reader, file string) (workbenchSEOPage, error) {
	p := workbenchSEOPage{File: file, Findings: []string{}}
	root, err := html.Parse(r)
	if err != nil {
		return p, err
	}
	var bodyText strings.Builder
	var walk func(*html.Node, bool, bool)
	walk = func(n *html.Node, body, excluded bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "body":
				body = true
			case "script", "style", "template", "noscript", "nav", "footer", "header":
				excluded = true
			case "title":
				if n.FirstChild != nil && n.FirstChild.Type == html.TextNode {
					p.Title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "meta":
				name, _ := seoAttr(n, "name")
				equiv, _ := seoAttr(n, "http-equiv")
				if strings.EqualFold(equiv, "refresh") {
					p.MetaRefresh = true
				}
				if strings.EqualFold(name, "robots") || strings.EqualFold(name, "googlebot") {
					content, _ := seoAttr(n, "content")
					for _, directive := range strings.FieldsFunc(strings.ToLower(content), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
						if directive == "noindex" || directive == "none" {
							p.Noindex = true
						}
					}
				}
				if strings.EqualFold(name, "description") {
					p.Description, _ = seoAttr(n, "content")
				}
			case "link":
				rel, _ := seoAttr(n, "rel")
				href, _ := seoAttr(n, "href")
				if strings.EqualFold(rel, "canonical") && href != "" {
					p.Canonical = true
					p.CanonicalURL = seoDisplayURL(href)
					p.CanonicalRaw = href
				}
			case "h1":
				p.H1++
			case "img":
				if _, ok := seoAttr(n, "alt"); !ok {
					p.MissingAlt++
				}
			case "a":
				href, _ := seoAttr(n, "href")
				if href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "//") && !strings.Contains(href, ":") {
					p.Links++
					if len(p.Hrefs) < 1000 {
						p.Hrefs = append(p.Hrefs, href)
					}
				}
			}
		}
		if n.Type == html.TextNode && body && !excluded {
			words := strings.Fields(n.Data)
			p.Words += len(words)
			if len(words) > 0 {
				bodyText.WriteString(strings.ToLower(strings.Join(words, " ")))
				bodyText.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, body, excluded)
		}
	}
	walk(root, false, false)
	if p.Words >= 30 {
		p.BodyHash = fmt.Sprintf("%x", sha256.Sum256([]byte(bodyText.String())))
	}
	if p.Noindex {
		p.Findings = append(p.Findings, "Noindex directive present: verify this is intentional")
	}
	if p.Title == "" {
		p.Findings = append(p.Findings, "Missing title")
	}
	if p.Description == "" {
		p.Findings = append(p.Findings, "Missing meta description")
	}
	if p.H1 == 0 {
		p.Findings = append(p.Findings, "No H1 heading")
	}
	if p.Words < 150 {
		p.Findings = append(p.Findings, "Low static word count: review page purpose and rendered content")
	}
	if p.MissingAlt > 0 {
		p.Findings = append(p.Findings, "Images without alt attributes")
	}
	if p.Links == 0 {
		p.Findings = append(p.Findings, "No relative internal link candidates")
	}
	return p, nil
}

func apiWorkbenchSEO(w http.ResponseWriter, r *http.Request) {
	ws, err := studioWorkspace(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	defer ws.Close()
	pages := []workbenchSEOPage{}
	skipped := 0
	titles := map[string]int{}
	descriptions := map[string]int{}
	bodies := map[string]int{}
	for _, name := range ws.Files.sorted() {
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".html" && ext != ".htm" {
			continue
		}
		if len(pages) >= 300 {
			skipped++
			continue
		}
		p, err := safeJoin(ws.Publish, name)
		if err != nil {
			skipped++
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			skipped++
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			skipped++
			continue
		}
		page, err := inspectWorkbenchHTML(io.LimitReader(f, 1<<20), name)
		f.Close()
		if err != nil {
			skipped++
			continue
		}
		titles[strings.ToLower(page.Title)]++
		descriptions[strings.ToLower(page.Description)]++
		if page.BodyHash != "" {
			bodies[page.BodyHash]++
		}
		page.BrokenLinks = seoMissingLinks(ws.Files, name, page.Hrefs)
		page.File = filepath.ToSlash(filepath.Join(ws.PublishRel, name))
		pages = append(pages, page)
	}
	for i := range pages {
		p := &pages[i]
		if p.BodyHash != "" && bodies[p.BodyHash] > 1 {
			p.Findings = append(p.Findings, "Identical normalized static body text on multiple sampled pages")
		}
		if len(p.BrokenLinks) > 0 {
			p.Findings = append(p.Findings, "Unresolved local link targets: check redirects and client-side routes")
		}
		if p.Title != "" && titles[strings.ToLower(p.Title)] > 1 {
			p.Findings = append(p.Findings, "Duplicate title within sampled pages")
		}
		if p.Description != "" && descriptions[strings.ToLower(p.Description)] > 1 {
			p.Findings = append(p.Findings, "Duplicate description within sampled pages")
		}
	}
	writeJSON(w, 200, map[string]any{"pages": pages, "skipped": skipped, "sitemap": seoSitemapStatus(ws), "note": "Static heuristic audit, not a Google ranking or AdSense assessment. Short pages may be appropriate; rendered JavaScript content is not measured."})
}
