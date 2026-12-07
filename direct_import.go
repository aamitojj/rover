package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type directImportSite struct {
	Slug     string `json:"slug"`
	Release  string `json:"release"`
	Disabled bool   `json:"disabled"`
	Modified int64  `json:"modified"`
	Hosts    string `json:"-"`
}

// Read-only discovery of Rover's own layout and include, not arbitrary vhosts.
func discoverDirectScript(root string) string {
	return "ROOT=" + shellQuote(root) + "\n" + `
set -e
for d in "$ROOT"/*; do
  [ -d "$d" ] && [ ! -L "$d" ] && [ -f "$d/nginx/default.conf" ] && [ -L "$d/html" ] || continue
  slug=$(basename "$d")
  case "$slug" in *[!a-z0-9-]*|'') continue;; esac
  inc="${HP_NGINX_CONFD:-/etc/nginx/conf.d}/dilreet-$slug.conf"
  disabled=0
  if [ -f "$inc" ] && [ "$(cat "$inc")" = "include $d/nginx/default.conf;" ]; then
    [ ! -e "$d/nginx/.disabled" ] || continue
  elif [ ! -e "$inc" ] && [ -f "$d/nginx/.disabled" ]; then
    disabled=1
  else
    continue
  fi
  [ ! -e "$d/nginx/.switch-backup" ] || continue
  rel=$(readlink "$d/html")
  case "$rel" in releases/*) ;; *) continue;; esac
  rel=${rel#releases/}
  case "$rel" in *[!a-z0-9-]*|'') continue;; esac
  [ -d "$d/releases/$rel" ] && [ ! -L "$d/releases/$rel" ] && [ -f "$d/releases/$rel/index.html" ] || continue
  ts=$(stat -c %Y "$d/html")
  hosts=$(tr '\r\n\t' '   ' < "$d/nginx/.hosts" 2>/dev/null || true)
  printf '%s\t%s\t%s\t%s\t%s\n' "$slug" "$rel" "$disabled" "$ts" "$hosts"
done
`
}

func parseDirectImports(raw string) []directImportSite {
	out := []directImportSite{}
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 || !validSlug(f[0]) || !releaseRe.MatchString(f[1]) || (f[2] != "0" && f[2] != "1") {
			continue
		}
		ts, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil || ts <= 0 {
			continue
		}
		out = append(out, directImportSite{Slug: f[0], Release: f[1], Disabled: f[2] == "1", Modified: ts, Hosts: f[4]})
	}
	return out
}

func listDirectImports(c *Config) ([]directImportSite, error) {
	p := findServer(c, c.ActiveServer)
	if p == nil || p.Engine != "lite" {
		return nil, errors.New("select an Nginx Direct server first")
	}
	r, err := runnerFor(c, p)
	if err != nil {
		return nil, err
	}
	raw, err := runOut(r, discoverDirectScript(remoteSitesRoot))
	if err != nil {
		return nil, err
	}
	out := []directImportSite{}
	for _, s := range parseDirectImports(raw) {
		if findSite(c, s.Slug) == nil {
			out = append(out, s)
		}
	}
	return out, nil
}

func apiDirectImportList(w http.ResponseWriter, r *http.Request) {
	c := snapshotConfig()
	sites, err := listDirectImports(&c)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"sites": sites, "server": c.ActiveServer})
}

func apiDirectImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug   string `json:"slug"`
		Server string `json:"server"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	err := withSiteLock(req.Slug, func() error {
		c := snapshotConfig()
		if !validSlug(req.Slug) || req.Server == "" || c.ActiveServer != req.Server {
			return errors.New("invalid project or changed server selection")
		}
		items, err := listDirectImports(&c)
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.Slug != req.Slug {
				continue
			}
			return withConfig(func(cfg *Config) error {
				if !sameSSHServer(c, *cfg) || findSite(cfg, item.Slug) != nil {
					return errors.New("server or project changed during import")
				}
				s := &Site{Slug: item.Slug, Name: item.Slug, Server: req.Server, CreatedAt: time.Now().UTC().Format(time.RFC3339), Release: item.Release, Disabled: item.Disabled}
				if item.Release != "initial" {
					s.LastDeploy = time.Unix(item.Modified, 0).UTC().Format(time.RFC3339)
				}
				preview := sslipHost(item.Slug, c.ServerIP)
				for _, h := range strings.Fields(item.Hosts) {
					if h == preview {
						s.InstantURL = "http://" + preview
					}
				}
				cfg.Sites = append(cfg.Sites, s)
				assignFolders(cfg)
				return nil
			})
		}
		return errors.New("project not found in the current server scan")
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"slug": req.Slug})
}
