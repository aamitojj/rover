package main

import "testing"

func TestSitemapPropertyBoundaries(t *testing.T) {
	if !validSitemapProperty("sc-domain:example.com", "https://www.example.com/sitemap.xml", "example.com") || !validSitemapProperty("https://example.com/", "https://example.com/sitemap.xml", "example.com") {
		t.Fatal("valid property rejected")
	}
	for _, u := range []string{"https://evil.example/sitemap.xml", "http://example.com/sitemap.xml", "https://example.com/sitemap.xml?x=1", "https://example.com/other.xml"} {
		if validSitemapProperty("sc-domain:example.com", u, "example.com") {
			t.Fatal("accepted unrelated sitemap " + u)
		}
	}
	if validSitemapProperty("sc-domain:example.com.evil", "https://example.com/sitemap.xml", "example.com") {
		t.Fatal("accepted unrelated property")
	}
	if got := scientificText("<p>One <b>two</b></p>"); got != "One two" {
		t.Fatalf("unexpected abstract text: %q", got)
	}
}
