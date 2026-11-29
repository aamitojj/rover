"use strict";
route(/^\/command-center$/, async () => {
  const v = view();
  const current = () => location.hash === "#/command-center";
  v.innerHTML = '<div class="head"><h1>Command Centre</h1></div><p class="muted" role="status">Loading local workspace…</p>';
  let running = false;
  const refresh = async () => {
    if (!current() || running) return;
    running = true;
    try {
      const d = await api("GET", "/api/command-center");
      if (!current()) return;
      const rows = (d.tasks || []).map(t => `<tr><td>${esc(t.kind)}</td><td>${esc(t.state)}</td><td>${t.progress >= 0 ? `<progress max="100" value="${Math.min(100,t.progress)}" aria-label="Task progress"></progress> ${t.progress}%` : "Unknown"}</td><td>${esc(ago(t.started))}</td></tr>`).join("");
      v.innerHTML = `<div class="head"><div><h1>Command Centre</h1><div class="small muted">Your workspace at a glance · Rover ${esc(d.version)}</div></div><span class="grow"></span><button id="ccRefresh">Refresh</button><a class="btn primary" href="#/new">New project</a></div>
      <div class="stats"><a class="stat" href="#/hosting"><b>${d.servers}</b><span>Saved servers</span></a><a class="stat" href="#/integrations"><b>${d.integrations}</b><span>Integrations</span></a><a class="stat" href="#/domains"><b>${d.domains}</b><span>Domains</span></a><a class="stat" href="#/jiv"><b>${(d.tasks||[]).filter(t=>t.state==="running"||t.state==="waiting").length}</b><span>Active tasks</span></a></div>
      <div class="grid2"><div class="card"><h2>Infrastructure</h2><p>${d.ssh_connected ? "SSH connected" : "No active SSH connection"} · ${esc(d.engine||"Engine not configured")}</p><div class="row"><a class="btn sm" href="#/hosting">Servers</a><a class="btn sm" href="#/monitor">Monitoring</a><a class="btn sm" href="#/integrations">Cloud services</a></div></div>
      <div class="card"><h2>Safety checks</h2><p>${d.tls_not_confirmed} domain(s) without confirmed HTTPS · ${d.backup_enabled?"Automatic backups configured":"Automatic backups off"}</p><p class="small muted">Saved configuration, not a live security scan. Cloud context: ${d.cloud_context_disabled?"disabled":"allowed subject to consent"}.</p><div class="row"><a class="btn sm" href="#/domains">HTTPS</a><a class="btn sm" href="#/settings/backups">Backups</a><a class="btn sm" href="#/settings/ai">AI settings</a></div></div></div>
      <div class="card"><div class="card-head"><h2>Task centre</h2><span class="grow"></span><a class="btn sm" href="#/jiv">Open Jiv controls</a></div><p class="small muted">Current Rover session. Plans and underlying jobs may both appear. Percentages reflect measured progress, not elapsed time.</p><div style="overflow:auto"><table><thead><tr><th>Operation</th><th>Status</th><th>Progress</th><th>Started</th></tr></thead><tbody>${rows||'<tr><td colspan="4">No tasks yet.</td></tr>'}</tbody></table></div></div>
      <div class="card"><h2>Quick actions</h2><div class="row"><a class="btn" href="#/projects">Projects</a><a class="btn" href="#/deploys">Deployment history</a><a class="btn" href="#/testing">Test website</a><a class="btn" href="#/analytics">Analytics</a><a class="btn" href="#/settings/updates">Updates</a></div></div>`;
      $("#ccRefresh").onclick = refresh;
    } catch(e) {
      if(current()) v.innerHTML = `<div class="alert bad">${esc(e.message)}</div><button id="ccRetry">Retry</button>`;
      if(current() && $("#ccRetry")) $("#ccRetry").onclick = refresh;
    } finally { running = false; }
  };
  await refresh();
}, "dashboard");
