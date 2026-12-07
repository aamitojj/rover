package main

// Snapshot only Rover-owned files. If a reload or any later shell operation
// fails before commit, restore the previous link, config, and access rules.
// A hard kill can leave a recovery directory; refuse a second switch in
// that case instead of destroying the only known-good snapshot.
func directSwitchFuncs(slug string) string {
	return "\nHP_SWITCH_SLUG=" + shellQuote(slug) + "\n" + directSwitchShell
}

const directSwitchShell = `
hp_switch_guard() {
  HP_BACK="$BASE/nginx/.switch-backup"
  if [ -e "$HP_BACK" ]; then
    echo "Unfinished Nginx switch; recovery files retained at $HP_BACK. Inspect before retrying." >&2
    return 1
  fi
  if [ -e "$BASE/html" ] && [ ! -L "$BASE/html" ]; then
    echo "Refusing to replace a non-symlink website root." >&2
    return 1
  fi
}
hp_switch_begin() {
  hp_switch_guard || return 1
  HP_SWITCH_INC="${HP_NGINX_CONFD:-/etc/nginx/conf.d}/dilreet-$HP_SWITCH_SLUG.conf"
  mkdir -m 700 "$HP_BACK" || return 1
  if [ -L "$BASE/html" ]; then
    readlink "$BASE/html" > "$HP_BACK/previous-release" || return 1
  fi
  for f in default.conf .htpasswd; do
    if [ -f "$BASE/nginx/$f" ]; then
      cp -p "$BASE/nginx/$f" "$HP_BACK/$f" || return 1
    fi
  done
  if [ -f "$HP_SWITCH_INC" ]; then
    cp -p "$HP_SWITCH_INC" "$HP_BACK/include.conf" || return 1
  fi
  HP_SWITCH_ACTIVE=1
}
hp_switch_restore() {
  if [ -f "$HP_BACK/previous-release" ]; then
    ln -sfn "$(cat "$HP_BACK/previous-release")" "$BASE/html.new" &&
      mv -Tf "$BASE/html.new" "$BASE/html" || return 1
  else
    rm -f "$BASE/html" "$BASE/html.new" || return 1
  fi
  for f in default.conf .htpasswd; do
    if [ -f "$HP_BACK/$f" ]; then
      cp -p "$HP_BACK/$f" "$BASE/nginx/$f" || return 1
    else
      rm -f "$BASE/nginx/$f" || return 1
    fi
  done
  if [ -f "$HP_BACK/include.conf" ]; then
    cp -p "$HP_BACK/include.conf" "$HP_SWITCH_INC" || return 1
  else
    rm -f "$HP_SWITCH_INC" || return 1
  fi
  nginx -t && hp_reload || return 1
  rm -rf -- "$HP_BACK"
}
hp_switch_commit() {
  rm -rf -- "$HP_BACK" || return 1
  HP_SWITCH_ACTIVE=0
}
hp_switch_exit() {
  rc=$?
  trap - EXIT
  if [ "${HP_SWITCH_ACTIVE:-0}" = 1 ]; then
    echo "Nginx switch failed; restoring previous release and configuration." >&2
    if hp_switch_restore; then
      echo "Previous release restored." >&2
    else
      echo "Automatic restore incomplete; recovery files retained at $HP_BACK." >&2
    fi
    rc=1
  fi
  if [ -n "${TMP:-}" ]; then rm -f -- "$TMP" || true; fi
  exit "$rc"
}
`
