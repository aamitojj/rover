package main

import (
	"encoding/xml"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

func seoDisplayURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(invalid URL)"
	}
	u.RawQuery, u.Fragment, u.User = "", "", nil
	u.ForceQuery = false
	return u.String()
}

// Do not guess redirects or SPA routes. Report only unresolved relative
// paths that look like static files or pages; never fetch network URLs.
func seoMissingLinks(files *siteFiles, page string, hrefs []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range hrefs {
		u, err := url.Parse(raw)
		if err != nil || u.Host != "" || u.Scheme != "" || u.Path == "" {
			continue
		}
		target := strings.TrimPrefix(path.Clean("/"+path.Join(path.Dir(page), u.Path)), "/")
		if strings.HasPrefix(u.Path, "/") {
			target = strings.TrimPrefix(path.Clean(u.Path), "/")
		}
		if target == "." {
			target = ""
		}
		if files.IsFile(target) || files.IsFile(path.Join(target, "index.html")) || files.IsFile(target+".html") || files.IsFile(target+".htm") {
			continue
		}
		if !seen[target] {
			seen[target] = true
			out = append(out, "/"+target)
		}
		if len(out) == 50 {
			break
		}
	}
	sort.Strings(out)
	return out
}

type seoSitemapReport struct {
	Present bool     `json:"present"`
	Robots  bool     `json:"robots_present"`
	Entries int      `json:"entries"`
	Kind    string   `json:"kind,omitempty"`
	Issues  []string `json:"issues"`
}

func inspectSitemap(r io.Reader, out *seoSitemapReport) {
	d := xml.NewDecoder(io.LimitReader(r, (5<<20)+1))
	var root string
	depth := 0
	seen := map[string]bool{}
	for {
		t, err := d.Token()
		if err == io.EOF {
			if root == "" || depth != 0 {
				out.Issues = append(out.Issues, "Empty or incomplete sitemap XML")
			}
			if out.Entries == 0 {
				out.Issues = append(out.Issues, "No sitemap location entries")
			}
			return
		}
		if err != nil {
			out.Issues = append(out.Issues, "Invalid or oversized sitemap XML")
			return
		}
		switch n := t.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if root != "" {
					out.Issues = append(out.Issues, "Multiple XML roots")
					return
				}
				root, out.Kind = n.Name.Local, n.Name.Local
				if root != "urlset" && root != "sitemapindex" {
					out.Issues = append(out.Issues, "Unexpected sitemap root")
					return
				}
			}
			if depth == 3 && n.Name.Local == "loc" {
				var loc string
				if err := d.DecodeElement(&loc, &n); err != nil {
					out.Issues = append(out.Issues, "Invalid location entry")
					return
				}
				depth--
				out.Entries++
				u, err := url.Parse(strings.TrimSpace(loc))
				if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Fragment != "" || u.User != nil {
					if len(out.Issues) < 25 {
						out.Issues = append(out.Issues, "Invalid absolute HTTP(S) location")
					}
				} else if seen[loc] && len(out.Issues) < 25 {
					out.Issues = append(out.Issues, "Duplicate sitemap location")
				}
				seen[loc] = true
				if out.Entries > 50000 {
					out.Issues = append(out.Issues, "More than 50000 sitemap locations")
					return
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}

func seoSitemapStatus(ws *Workspace) seoSitemapReport {
	out := seoSitemapReport{Present: ws.Files.IsFile("sitemap.xml"), Robots: ws.Files.IsFile("robots.txt"), Issues: []string{}}
	if !out.Present {
		out.Issues = append(out.Issues, "No sitemap.xml at publish root; a sitemap elsewhere may be valid")
		return out
	}
	f, err := os.Open(filepath.Join(ws.Publish, "sitemap.xml"))
	if err != nil {
		out.Issues = append(out.Issues, "Could not open sitemap.xml")
		return out
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > 5<<20 {
		out.Issues = append(out.Issues, "Sitemap exceeds local audit limit or could not be inspected")
		return out
	}
	inspectSitemap(f, &out)
	return out
}
