"use strict";
let ccGeneration = 0;
route(/^\/command-center$/, async () => {
  const generation = ++ccGeneration;
  const v = view();
  const current = () => generation === ccGeneration && location.hash === "#/command-center";
  v.innerHTML = '<div class="head"><h1>Command Centre</h1></div><p class="muted" role="status">Loading local workspace…</p>';
  let running = false;
  const taskRows = d => (d.tasks || []).map(t => `<tr><td>${esc(t.kind)}${t.kind === "Jiv plan" ? ` <button class="sm" data-cc-plan="${esc(t.id)}">Open</button>` : ""}</td><td>${esc(t.state)}</td><td>${t.progress >= 0 ? `<progress max="100" value="${Math.min(100,t.progress)}" aria-label="Task progress"></progress> ${t.progress}%` : "Unknown"}</td><td>${esc(ago(t.started))}</td></tr>`).join("");
  const refresh = async () => {
    if (!current() || running) return;
    running = true;
    try {
      const d = await api("GET", "/api/command-center");
      if (!current()) return;
      const rows = taskRows(d);
      v.innerHTML = `<div class="head"><div><h1>Command Centre</h1><div class="small muted">Your workspace at a glance · Rover ${esc(d.version)}</div></div><span class="grow"></span><button id="ccRefresh">Refresh</button><a class="btn primary" href="#/new">New project</a></div>
      <div class="stats"><a class="stat" href="#/hosting"><b>${d.servers}</b><span>Saved servers</span></a><a class="stat" href="#/integrations"><b>${d.integrations}</b><span>Integrations</span></a><a class="stat" href="#/domains"><b>${d.domains}</b><span>Domains</span></a><a class="stat" href="#/jiv"><b>${(d.tasks||[]).filter(t=>t.state==="running"||t.state==="waiting").length}</b><span>Active tasks</span></a></div>
      <div class="grid2"><div class="card"><h2>Infrastructure</h2><p>${d.ssh_connected ? "SSH connected" : "No active SSH connection"} · ${esc(d.engine||"Engine not configured")}</p><div class="row"><a class="btn sm" href="#/hosting">Servers</a><a class="btn sm" href="#/monitor">Monitoring</a><a class="btn sm" href="#/integrations">Cloud services</a></div></div>
      <div class="card"><h2>Safety checks</h2><p>${d.tls_not_confirmed} domain(s) without confirmed HTTPS · ${d.backup_enabled?"Automatic backups configured":"Automatic backups off"}</p><p class="small muted">Saved configuration, not a live security scan. Cloud context: ${d.cloud_context_disabled?"disabled":"allowed subject to consent"}.</p><div class="row"><a class="btn sm" href="#/domains">HTTPS</a><a class="btn sm" href="#/settings/backups">Backups</a><a class="btn sm" href="#/settings/ai">AI settings</a></div></div></div>
      <div class="card"><div class="card-head"><h2>Task centre</h2><span class="grow"></span><a class="btn sm" href="#/jiv-workbench">Jiv Workbench</a><a class="btn sm" href="#/jiv-pool">Free AI pool</a><a class="btn sm" href="#/jiv-studio">Project Studio</a><a class="btn sm" href="#/jiv-drafts">Persistent draft queue</a><a class="btn sm" href="#/jiv">Open Jiv controls</a></div><p class="small muted">Live and recent saved tasks. Interrupted operations are never replayed automatically. Plans and underlying jobs may both appear. Percentages reflect measured progress, not elapsed time.</p><div style="overflow:auto"><table><thead><tr><th>Operation</th><th>Status</th><th>Progress</th><th>Started</th></tr></thead><tbody id="ccTaskRows">${rows||'<tr><td colspan="4">No tasks yet.</td></tr>'}</tbody></table></div></div>
      <div class="card"><h2>AI usage · this session</h2><p class="small muted">Free-only routing request counts, not a billing statement. No prompts or API keys are recorded.</p><div style="overflow:auto"><table><thead><tr><th>Provider</th><th>Attempts</th><th>Success</th><th>Failures</th><th>Limit events</th></tr></thead><tbody>${(d.ai_usage||[]).map(u=>`<tr><td>${esc(u.provider)}</td><td>${u.attempts}</td><td>${u.success}</td><td>${u.failures}</td><td>${u.limited}</td></tr>`).join("")||'<tr><td colspan="5">No free-mode requests yet.</td></tr>'}</tbody></table></div><a class="btn sm" href="#/jiv">Choose AI mode</a></div>
      <div class="card"><h2>Quick actions</h2><div class="row"><a class="btn" href="#/projects">Projects</a><a class="btn" href="#/deploys">Deployment history</a><a class="btn" href="#/testing">Test website</a><a class="btn" href="#/analytics">Analytics</a><a class="btn" href="#/settings/updates">Updates</a></div></div>`;
      $("#ccRefresh").onclick = refresh;
      v.insertAdjacentHTML("beforeend", '<div id="ccPlan"></div>');
      $("#ccTaskRows").onclick = async e => {
        const b = e.target.closest("[data-cc-plan]");
        if (!b) return;
        try {
          const r = await api("GET", `/api/jiv/plans/${encodeURIComponent(b.dataset.ccPlan)}`);
          if (!current()) return;
          const slot = $("#ccPlan");
          slot.replaceChildren(planEl(r.plan));
          slot.scrollIntoView({block:"nearest"});
          plan8Poll(r.plan.id);
        } catch (x) { if (current()) toast(x.message, "error"); }
      };
    } catch(e) {
      if(current()) v.innerHTML = `<div class="alert bad">${esc(e.message)}</div><button id="ccRetry">Retry</button>`;
      if(current() && $("#ccRetry")) $("#ccRetry").onclick = refresh;
    } finally { running = false; }
  };
  await refresh();
  const poll = async () => {
    if (!current()) return;
    if (!document.hidden && !running && $("#ccTaskRows")) {
      running = true;
      try {
        const d = await api("GET", "/api/command-center");
        if (current() && $("#ccTaskRows") && !$("#ccTaskRows").contains(document.activeElement)) {
          $("#ccTaskRows").innerHTML = taskRows(d) || '<tr><td colspan="4">No tasks yet.</td></tr>';
        }
      } catch (_) {
        // Keep the last snapshot; manual refresh remains available.
      } finally { running = false; }
    }
    if (current()) setTimeout(poll, 5000);
  };
  if (current()) setTimeout(poll, 5000);
}, "command-center");
