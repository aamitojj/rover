package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

func scientificText(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var b strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt == html.TextToken {
			b.WriteString(string(z.Text()))
			b.WriteByte(' ')
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if len(s) > 2400 {
		s = s[:2400]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

func scientificReferences(ctx context.Context, query string) ([]workbenchSource, error) {
	q := url.Values{"query": {query}, "format": {"json"}, "pageSize": {"5"}, "resultType": {"core"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.ebi.ac.uk/europepmc/webservices/rest/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "RoverResearch/1.0 (https://github.com/aamitojj/rover)")
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("scientific reference service unavailable")
	}
	var data struct {
		ResultList struct {
			Result []struct {
				ID           string `json:"id"`
				Source       string `json:"source"`
				Title        string `json:"title"`
				AbstractText string `json:"abstractText"`
				PubYear      string `json:"pubYear"`
			} `json:"result"`
		} `json:"resultList"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&data); err != nil {
		return nil, err
	}
	out := []workbenchSource{}
	for _, r := range data.ResultList.Result {
		// MED denotes PubMed records. Do not implicitly include preprints.
		if r.Source != "MED" || r.ID == "" || strings.Trim(r.ID, "0123456789") != "" || r.Title == "" || r.AbstractText == "" {
			continue
		}
		out = append(out, workbenchSource{Title: scientificText(r.Title) + " (" + r.PubYear + ")", URL: "https://europepmc.org/article/MED/" + r.ID, Extract: scientificText(r.AbstractText), Provider: "Europe PMC abstract"})
		if len(out) == 5 {
			break
		}
	}
	return out, nil
}
