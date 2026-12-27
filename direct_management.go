package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Only the selected project's Rover-managed include is removed. Preserve
// the directory until the remaining nginx configuration has been validated
// and reloaded. Existing files can optionally be retained.
func directDeleteScript(base, slug string, keep bool) string {
	cleanup := "echo 'Website files retained.'"
	if !keep {
		cleanup = "rm -rf -- \"$BASE\""
	}
	return fmt.Sprintf(`set -e
BASE=%s
INC="${HP_NGINX_CONFD:-/etc/nginx/conf.d}/dilreet-%s.conf"
BAK="$INC.rover-delete-backup"
if [ -e "$BAK" ]; then
  echo "Unfinished deletion found; inspect the saved include: $BAK" >&2
  exit 1
fi
if [ -f "$INC" ]; then
  if [ "$(cat "$INC")" != "include $BASE/nginx/default.conf;" ]; then
    echo "Include differs from Rover's expected configuration; refusing deletion." >&2
    exit 1
  fi
  mv "$INC" "$BAK"
  if ! nginx -t || ! (nginx -s reload || systemctl reload nginx); then
    mv "$BAK" "$INC"
    nginx -t && nginx -s reload || true
    echo "Could not disable site; restored its include." >&2
    exit 1
  fi
  rm -f "$BAK"
fi
%s
echo "Nginx project disabled."
`, shellQuote(base), shellInDoubleQuote(slug), cleanup)
}

func deleteDirectSite(j *Job, c *Config, s *Site, p *ServerProfile, keep bool) error {
	if !validSlug(s.Slug) {
		return errors.New("invalid project id")
	}
	r, err := runnerFor(c, p)
	if err != nil {
		return err
	}
	out, err := runOut(r, directDeleteScript(siteDir(s.Slug), s.Slug, keep))
	j.Logf("%s", strings.TrimSpace(out))
	if err != nil {
		return fmt.Errorf("Nginx project deletion failed: %w", err)
	}
	return withConfig(func(cfg *Config) error {
		for i, x := range cfg.Sites {
			if x.Slug == s.Slug && x.Server == s.Server {
				cfg.Sites = append(cfg.Sites[:i], cfg.Sites[i+1:]...)
				return nil
			}
		}
		return errors.New("project configuration changed during deletion")
	})
}

func directLogScript(base string, lines int) string {
	if lines < 1 {
		lines = 1
	}
	if lines > 20000 {
		lines = 20000
	}
	return "BASE=" + shellQuote(base) + "\n" +
		"if [ ! -f \"$BASE/nginx/access.log\" ] && [ ! -f \"$BASE/nginx/error.log\" ]; then echo 'No per-project logs yet; redeploy the project to enable them.' >&2; exit 1; fi\n" +
		"for f in \"$BASE/nginx/access.log\" \"$BASE/nginx/error.log\"; do if [ -f \"$f\" ]; then tail -n " + strconv.Itoa(lines) + " \"$f\" || exit 1; fi; done"
}

func directServingScript(base, slug string, enabled bool) string {
	action := "disable"
	if enabled {
		action = "enable"
	}
	return "set -eu\nBASE=" + shellQuote(base) + "\nHP_SLUG=" + shellQuote(slug) + "\nACTION=" + shellQuote(action) + "\n" + directServingShell
}

const directServingShell = `
INC="${HP_NGINX_CONFD:-/etc/nginx/conf.d}/dilreet-$HP_SLUG.conf"
MARK="$BASE/nginx/.disabled"
BAK="$INC.rover-serving-backup"
[ -f "$BASE/nginx/default.conf" ] || { echo "Project config missing." >&2; exit 1; }
[ ! -e "$BASE/nginx/.switch-backup" ] && [ ! -e "$BAK" ] || { echo "Unfinished recovery; inspect the saved configuration." >&2; exit 1; }
EXPECTED="include $BASE/nginx/default.conf;"
if [ -e "$INC" ] && [ "$(cat "$INC")" != "$EXPECTED" ]; then
  echo "Unexpected include; refusing to overwrite it." >&2; exit 1
fi
if [ "$ACTION" = disable ]; then
  if [ -f "$INC" ]; then
    mv "$INC" "$BAK"
    if ! nginx -t || ! (nginx -s reload || systemctl reload nginx); then
      mv "$BAK" "$INC"
      nginx -t && nginx -s reload || true
      exit 1
    fi
    rm -f "$BAK"
  fi
  touch "$MARK"
else
  if [ ! -f "$INC" ]; then
    printf '%s\n' "$EXPECTED" > "$INC"
    if ! nginx -t || ! (nginx -s reload || systemctl reload nginx); then
      rm -f "$INC"
      nginx -t && nginx -s reload || true
      exit 1
    fi
  fi
  rm -f "$MARK"
fi
echo "Project serving state updated."
`

func apiDirectServing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if req.Enabled == nil {
		writeErr(w, errors.New("enabled must be specified"))
		return
	}
	slug := r.PathValue("slug")
	c := snapshotConfig()
	s := findSite(&c, slug)
	if s == nil || !validSlug(slug) || multiServer(s) {
		writeErr(w, errors.New("select a single-server project"))
		return
	}
	p := hostingProfile(&c, s)
	if p == nil || p.Engine != "lite" {
		writeErr(w, errors.New("serving controls currently require Nginx Direct"))
		return
	}
	j := newJob("project-serving", func(j *Job) error {
		return withSiteLock(slug, func() error {
			current, err := siteOr404(slug)
			if err != nil {
				return err
			}
			if current.Server != s.Server || multiServer(current) {
				return errors.New("hosting assignment changed")
			}
			r, err := runnerFor(&c, p)
			if err != nil {
				return err
			}
			out, err := runOut(r, directServingScript(siteDir(slug), slug, *req.Enabled))
			j.Logf("%s", strings.TrimSpace(out))
			if err != nil {
				return err
			}
			return withConfig(func(cfg *Config) error {
				x := findSite(cfg, slug)
				if x == nil || x.Server != s.Server {
					return errors.New("project changed before saving serving state")
				}
				x.Disabled = !*req.Enabled
				return nil
			})
		})
	})
	writeJSON(w, 200, map[string]any{"job": j.ID})
}
