package main

import (
	"errors"
	"fmt"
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
`, shellQuote(base), slug, cleanup)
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
