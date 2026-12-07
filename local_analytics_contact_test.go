package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestLocalBeaconProjectIsolation(t *testing.T) {
	isolate(t)
	if err := withConfig(func(c *Config) error {
		c.Sites = []*Site{{Slug: "first"}, {Slug: "second"}}
		c.Analytics = &AnalyticsSettings{Enabled: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c := snapshotConfig()
	r := httptest.NewRequest("GET", "http://first.localhost/__rover/e?site=second&p=/about%3Fsecret%3D1", nil)
	r.Header.Set("User-Agent", "Mozilla/5.0")
	w := httptest.NewRecorder()
	collectBeacon(w, r, "first", c.Analytics, "192.0.2.10", true)
	if w.Code != 204 || analyticsSummary("first", 1, false).Pageviews != 1 || analyticsSummary("second", 1, false).Pageviews != 0 {
		t.Fatal("beacon crossed project boundary or was not saved")
	}
	if s := analyticsSummary("first", 1, false); len(s.Pages) != 1 || s.Pages[0].Name != "/about" {
		t.Fatal("query leaked into page statistics")
	}
	if uniqueHash(time.Now().UTC().Format("2006-01-02"), "192.0.2.10", "Mozilla/5.0") == "" {
		t.Fatal("visitor salt unavailable")
	}
}
