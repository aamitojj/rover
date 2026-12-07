package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/html"
)

type formInventoryEntry struct {
	Page     string `json:"page"`
	Name     string `json:"name"`
	Method   string `json:"method"`
	Action   string `json:"action"`
	Mode     string `json:"mode"`
	Fields   int    `json:"fields"`
	Password bool   `json:"password"`
	Upload   bool   `json:"upload"`
}

type formInventoryReport struct {
	Forms     []formInventoryEntry `json:"forms"`
	Pages     int                  `json:"pages"`
	Skipped   int                  `json:"skipped"`
	Truncated bool                 `json:"truncated"`
}

func formAttrs(t html.Token) map[string]string {
	m := map[string]string{}
	for _, a := range t.Attr {
		m[strings.ToLower(a.Key)] = a.Val
	}
	return m
}

func inspectHTMLForms(page string, b []byte) []formInventoryEntry {
	out := []formInventoryEntry{}
	z := html.NewTokenizer(bytes.NewReader(b))
	var current *formInventoryEntry
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.EndTagToken:
			if z.Token().Data == "form" {
				current = nil
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			a := formAttrs(t)
			if t.Data == "form" {
				if len(out) >= 500 {
					return out
				}
				method := strings.ToUpper(strings.TrimSpace(a["method"]))
				if method == "" {
					method = "GET"
				}
				action := strings.TrimSpace(a["action"])
				mode := "local endpoint not verified"
				_, netlify := a["netlify"]
				_, dataNetlify := a["data-netlify"]
				u, err := url.Parse(action)
				if netlify || dataNetlify {
					mode = "Netlify backend required"
				} else if err != nil {
					mode = "invalid action"
				} else if u.Scheme == "mailto" {
					mode = "email client"
				} else if u.Host != "" && (u.Scheme == "" || u.Scheme == "http" || u.Scheme == "https") {
					mode = "external endpoint not verified"
				} else if u.Scheme != "" {
					mode = "unsupported action scheme"
				} else if method == "GET" {
					mode = "GET navigation"
				} else if method != "POST" {
					mode = "nonstandard form method"
				}
				// Never include submitted values, action query strings or userinfo.
				displayAction := "(same page)"
				if action != "" {
					displayAction = "(unavailable)"
					if err == nil {
						displayAction = u.EscapedPath()
						if u.Host != "" {
							displayAction = u.Host + displayAction
						}
						if u.Scheme == "mailto" {
							displayAction = "mailto:"
						}
					}
				}
				out = append(out, formInventoryEntry{Page: page, Name: firstNonEmpty(a["name"], a["id"], "(unnamed)"), Method: method, Action: displayAction, Mode: mode})
				current = &out[len(out)-1]
			} else if current != nil && (t.Data == "input" || t.Data == "textarea" || t.Data == "select") {
				if a["name"] != "" {
					current.Fields++
				}
				switch strings.ToLower(a["type"]) {
				case "password":
					current.Password = true
				case "file":
					current.Upload = true
				}
			}
		}
	}
}

func projectFormInventory(slug string) (formInventoryReport, error) {
	out := formInventoryReport{Forms: []formInventoryEntry{}}
	ws, err := studioWorkspace(slug)
	if err != nil {
		return out, err
	}
	defer ws.Close()
	entries, err := dirEntries(ws.Publish)
	if err != nil {
		return out, err
	}
	for _, e := range entries {
		p := strings.ToLower(e.Path)
		if !strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".htm") {
			continue
		}
		if len(out.Forms) >= 500 {
			out.Truncated = true
			break
		}
		if e.Size > 2<<20 {
			out.Skipped++
			continue
		}
		r, err := e.Open()
		if err != nil {
			return out, err
		}
		b, err := io.ReadAll(io.LimitReader(r, (2<<20)+1))
		closeErr := r.Close()
		if err != nil {
			return out, err
		}
		if closeErr != nil {
			return out, closeErr
		}
		if len(b) > 2<<20 {
			out.Skipped++
			continue
		}
		out.Pages++
		forms := inspectHTMLForms(e.Path, b)
		if len(forms) >= 500 || len(out.Forms)+len(forms) > 500 {
			out.Truncated = true
		}
		out.Forms = append(out.Forms, forms[:min(len(forms), 500-len(out.Forms))]...)
	}
	return out, nil
}

func registerFormInventoryRoutes(mux *http.ServeMux) {
	registerContactRoutes(mux)
	mux.HandleFunc("GET /api/analytics/{slug}/forms", func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if !validSlug(slug) {
			writeErr(w, errors.New("invalid project"))
			return
		}
		out, err := projectFormInventory(slug)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				err = errors.New("no local published files available for inspection")
			}
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, out)
	})
}
