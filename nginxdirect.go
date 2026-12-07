package main

// Rover 0.9: independent nginx hosting over SSH. Reuses the 0.7 lite
// engine (config test + restore on failure, atomic releases) and adds
// an installer that works on Ubuntu, Debian and Oracle Linux (amd64 and
// arm64), tuned for 1 GB RAM, plus optional certbot HTTP-01.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func registerNginxDirectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/servers/{id}/engine", apiSetServerEngine)
	mux.HandleFunc("POST /api/sites/{slug}/ssl/certbot", apiCertbot)
	mux.HandleFunc("POST /api/sites/{slug}/serving", apiDirectServing)
	mux.HandleFunc("GET /api/direct/sites", apiDirectImportList)
	mux.HandleFunc("POST /api/direct/import", apiDirectImport)
}

func apiSetServerEngine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Engine string `json:"engine"` // nginx | coolify
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	id := r.PathValue("id")
	switch req.Engine {
	case "nginx", "lite":
		req.Engine = "lite"
	case "coolify", "":
		req.Engine = ""
	default:
		writeErr(w, fmt.Errorf("engine must be nginx or coolify"))
		return
	}
	if req.Engine == "lite" {
		c := snapshotConfig()
		if id != c.ActiveServer || findServer(&c, id) == nil {
			writeErr(w, errors.New("select the active SSH server before setting up Nginx"))
			return
		}
		sid := id
		j := newJob("nginx-install", func(j *Job) error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			j.Logf("Checking SSH and existing Nginx installation on %s...", c.ServerIP)
			r, err := runnerFor(&c, findServer(&c, sid))
			if err != nil {
				return err
			}
			if err := r.Run(ctx, nginxInstallScript(), j); err != nil {
				return fmt.Errorf("Nginx setup: %w (see SSH output above)", err)
			}
			return withConfig(func(c *Config) error {
				p := findServer(c, sid)
				if p != nil {
					p.Engine = "lite"
					return nil
				}
				if sid == c.ActiveServer || sid == "" {
					for _, s := range c.Servers {
						if s.ID == c.ActiveServer {
							s.Engine = "lite"
						}
					}
				}
				return nil
			})
		})
		writeJSON(w, 200, map[string]any{"job": j.ID, "engine": "nginx"})
		return
	}
	if err := withConfig(func(c *Config) error {
		p := findServer(c, id)
		if p == nil {
			return errors.New("unknown server")
		}
		p.Engine = ""
		return nil
	}); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "engine": "coolify"})
}

func apiCertbot(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	c := snapshotConfig()
	s := findSite(&c, slug)
	if s == nil || s.Domain == "" {
		writeErr(w, errors.New("this project has no domain yet"))
		return
	}
	p := hostingProfile(&c, s)
	if p == nil || p.Engine != "lite" {
		writeErr(w, errors.New("Certbot setup is only supported for Nginx Direct projects"))
		return
	}
	if s.Disabled {
		writeErr(w, errors.New("enable the project before requesting a certificate"))
		return
	}
	email := firstNonEmpty(p.AdminEmail, c.AdminEmail, "admin@"+s.Domain)
	hosts := siteHosts(s)
	j := newJob("certbot", func(j *Job) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		r, err := runnerFor(&c, p)
		if err != nil {
			return err
		}
		if err := withSiteLock(slug, func() error {
			current, err := siteOr404(slug)
			if err != nil {
				return err
			}
			if current.Disabled || current.Server != s.Server || current.Domain != s.Domain || current.IncludeWWW != s.IncludeWWW {
				return errors.New("project settings changed before SSL setup")
			}
			return r.Run(ctx, certbotScript(s.Slug, email, hosts), j)
		}); err != nil {
			return err
		}
		for _, h := range hosts {
			if err := tlsCheck(h); err != nil {
				return fmt.Errorf("certificate command completed, but HTTPS verification failed for %s: %w", h, err)
			}
		}
		return withConfig(func(c *Config) error {
			st := findSite(c, slug)
			if st == nil || st.Server != s.Server || st.Domain != s.Domain || st.IncludeWWW != s.IncludeWWW {
				return errors.New("project changed before saving verified HTTPS status")
			}
			st.HTTPSActive = true
			return nil
		})
	})
	writeJSON(w, 200, map[string]any{"job": j.ID})
}

// nginxInstallScript installs or reuses nginx, writes a 1 GB RAM-friendly
// main config, and prints swap advice. It never disables SELinux or the
// firewall; it only opens 80/443 when firewalld or ufw is already in use.
func nginxInstallScript() string {
	return `set -eu
# Rover 0.9 nginx direct installer. Safe to re-run.
OS=unknown
if [ -f /etc/os-release ]; then . /etc/os-release; OS=${ID:-unknown}; fi
ARCH=$(uname -m)
MEM_KB=$(awk '/MemTotal/{print $2}' /proc/meminfo 2>/dev/null || echo 0)
echo "Host: ${OS} ${ARCH}, RAM ${MEM_KB} kB"

install_nginx() {
  if command -v nginx >/dev/null 2>&1; then
    echo "nginx is already installed: $(nginx -v 2>&1)"
    return 0
  fi
  case "$OS" in
    ubuntu|debian)
      export DEBIAN_FRONTEND=noninteractive
      apt-get update -y
      apt-get install -y nginx
      ;;
    ol|oracle|rhel|centos|almalinux|rocky|fedora)
      if command -v dnf >/dev/null 2>&1; then dnf install -y nginx; else yum install -y nginx; fi
      ;;
    *)
      echo "Unsupported OS '$OS'. Install nginx yourself, then re-run." >&2
      return 1
      ;;
  esac
  echo "Installed nginx: $(nginx -v 2>&1)"
}

tune_1g() {
  # Small worker counts for 1 GB RAM. Do not overwrite a file Rover did not write
  # unless it is the default package file we can detect.
  CONF=/etc/nginx/nginx.conf
  if [ -f "$CONF" ] && grep -q 'Rover-1g' "$CONF" 2>/dev/null; then
    echo "1 GB RAM nginx tuning already present"
    return 0
  fi
  WORKERS=1
  if [ "${MEM_KB:-0}" -gt 1800000 ]; then WORKERS=auto; fi
  # Write a drop-in rather than replacing the whole file when possible.
  mkdir -p /etc/nginx/conf.d
  cat > /etc/nginx/conf.d/rover-1g.conf <<EOF
# Rover-1g: conservative defaults for small VPS (around 1 GB RAM).
# worker_processes is set in nginx.conf if it is still the package default.
EOF
  if grep -qE '^\s*worker_processes' "$CONF" 2>/dev/null; then
    sed -i "s/^\s*worker_processes.*/worker_processes $WORKERS; # Rover-1g/" "$CONF" || true
  fi
  # Limit worker connections if still at a high package default.
  if grep -qE '^\s*worker_connections\s+[0-9]+' "$CONF"; then
    sed -i 's/^\s*worker_connections\s\+[0-9]\+/    worker_connections 128/' "$CONF" || true
  fi
  echo "Tuned worker_processes=$WORKERS, worker_connections=128"
}

swap_advice() {
  SWAP=$(awk '/SwapTotal/{print $2}' /proc/meminfo 2>/dev/null || echo 0)
  if [ "${MEM_KB:-0}" -le 1500000 ] && [ "${SWAP:-0}" -lt 500000 ]; then
    echo "ADVICE: this machine has little RAM and little or no swap."
    echo "ADVICE: adding 1 GB of swap is recommended, for example:"
    echo "ADVICE:   fallocate -l 1G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile"
    echo "ADVICE: Rover does not create swap automatically."
  fi
}

open_ports() {
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi '^Status: active'; then
    ufw allow 80/tcp || true
    ufw allow 443/tcp || true
    echo "Opened 80 and 443 in ufw (firewall was already active)."
  fi
  if command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state 2>/dev/null | grep -q running; then
    firewall-cmd --permanent --add-service=http || true
    firewall-cmd --permanent --add-service=https || true
    firewall-cmd --reload || true
    echo "Opened http/https in firewalld (firewall was already running)."
  fi
  if command -v getenforce >/dev/null 2>&1; then
    echo "SELinux is $(getenforce). Rover will not disable it. On Oracle Linux you may need: setsebool -P httpd_can_network_connect 1"
  fi
}

if command -v nginx >/dev/null 2>&1; then
  echo "Reusing installed nginx without rewriting its main configuration."
else
  install_nginx
  tune_1g
fi
if ! nginx -t; then
  echo "nginx -t failed; leaving the service as-is." >&2
  exit 1
fi
if systemctl is-active --quiet nginx; then
  echo "Existing nginx service is running; no restart needed."
else
  systemctl enable nginx 2>/dev/null || true
  systemctl start nginx || service nginx start || nginx
fi
open_ports
swap_advice
echo ok
`
}

func certbotScript(slug, email string, hosts []string) string {
	if !validSlug(slug) {
		return "echo 'Invalid project ID' >&2; exit 1"
	}
	var names []string
	for _, h := range hosts {
		h = strings.TrimSpace(strings.ToLower(h))
		if validCertHost(h) {
			names = append(names, " -d "+shellQuote(h))
		}
	}
	if len(names) == 0 {
		return "echo 'No valid host names' >&2; exit 1"
	}
	return "set -eu\nBASE=" + shellQuote(siteDir(slug)) + "\nEMAIL=" + shellQuote(email) + "\n" +
		liteShellFuncs(slug) + directSwitchFuncs(slug) + fmt.Sprintf(`
hp_switch_guard
if [ -f "$BASE/nginx/.disabled" ]; then echo "Enable the project first." >&2; exit 1; fi
if ! command -v certbot >/dev/null 2>&1 || ! certbot plugins --text 2>/dev/null | grep -q '^\\* nginx'; then
  if command -v apt-get >/dev/null 2>&1; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -y
    apt-get install -y certbot python3-certbot-nginx
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y certbot python3-certbot-nginx
  else
    echo "Install Certbot and its nginx plugin first." >&2; exit 1
  fi
fi
certbot plugins --text | grep -q '^\\* nginx' || { echo "Certbot nginx plugin unavailable." >&2; exit 1; }
nginx -t
if grep -E '^[[:space:]]*ssl_certificate[[:space:]]' "$BASE/nginx/default.conf" | grep -v 'ssl-cert-snakeoil.pem' | grep -vF "/rover-$HP_SWITCH_SLUG/fullchain.pem" >/dev/null; then
  echo "Custom certificate detected; manage it externally or migrate it explicitly. Rover will not replace it." >&2; exit 1
fi
# Obtain a named certificate without permanently rewriting the site config.
certbot certonly --nginx --cert-name %s --agree-tos --non-interactive -m "$EMAIL" --keep-until-expiry --expand --deploy-hook 'nginx -t && nginx -s reload'%s
hp_switch_begin
trap hp_switch_exit EXIT
hp_conf_install "$BASE/nginx/default.conf"
grep -Fq "/rover-$HP_SWITCH_SLUG/fullchain.pem" "$BASE/nginx/default.conf" || { echo "Managed certificate not installed in nginx config." >&2; exit 1; }
hp_reload
hp_switch_commit
if command -v systemctl >/dev/null 2>&1; then
  if systemctl enable --now certbot.timer 2>/dev/null || systemctl enable --now certbot-renew.timer 2>/dev/null; then
    echo "Certificate renewal timer enabled."
  elif systemctl is-active --quiet certbot.timer || systemctl is-active --quiet certbot-renew.timer; then
    echo "Certificate renewal timer already active."
  else
    echo "WARNING: Certificate renewal timer not verified. Check the host's Certbot cron or timer." >&2
  fi
fi
echo "Certificate installed; Rover will verify HTTPS."
`, shellQuote("rover-"+slug), strings.Join(names, ""))
}

func validCertHost(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
