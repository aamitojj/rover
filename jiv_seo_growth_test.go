package main

import (
	"strings"
	"testing"
)

func TestGrowthSEOContentAndLinks(t *testing.T) {
	body := strings.Repeat("Useful original content for readers. ", 10)
	p, err := inspectWorkbenchHTML(strings.NewReader("<html><head><meta name='robots' content='follow, noindex'></head><body>"+body+"<a href='/missing?q=private'>Link</a></body></html>"), "index.html")
	if err != nil || !p.Noindex || p.BodyHash == "" || len(p.Hrefs) != 1 {
		t.Fatalf("unexpected result: %+v %v", p, err)
	}
	files := &siteFiles{files: map[string]fileInfo{"index.html": {}, "about/index.html": {}, "blog/next.html": {}}}
	missing := seoMissingLinks(files, "blog/post.html", []string{"/", "/about/", "next.html", "/missing?token=x", "/missing#anchor", "https://example.org"})
	if len(missing) != 1 || missing[0] != "/missing" {
		t.Fatalf("unexpected missing links: %v", missing)
	}
}

func TestGrowthSitemap(t *testing.T) {
	var got seoSitemapReport
	inspectSitemap(strings.NewReader("<urlset><url><loc>https://example.org/a</loc></url><url><loc>https://example.org/a</loc></url><url><loc>/relative</loc></url></urlset>"), &got)
	if got.Kind != "urlset" || got.Entries != 3 || len(got.Issues) != 2 {
		t.Fatalf("unexpected sitemap report: %+v", got)
	}
	got = seoSitemapReport{}
	inspectSitemap(strings.NewReader("<urlset><url>"), &got)
	if len(got.Issues) == 0 {
		t.Fatal("invalid sitemap accepted")
	}
}
