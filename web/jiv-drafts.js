"use strict";
route(/^\/jiv-drafts$/, async () => {
  const v = view();
  const current = () => location.hash === "#/jiv-drafts";
  v.innerHTML = '<div class="head"><h1>Jiv draft queue</h1><a class="btn sm" href="#/command-center">Command Centre</a></div>' +
    '<div class="card"><p>Free-only draft generation. Up to two independent queued tasks can progress concurrently when eligible providers are available; local inference is serialised. Work resumes from the last saved draft when Rover restarts. Keep your PC powered on and awake. Drafts are not fact-checked or published.</p>' +
    '<label for="draftInstruction">Writing instructions</label><textarea id="draftInstruction" rows="4" maxlength="4000" placeholder="Write a useful, original article for each topic."></textarea>' +
    '<label for="draftTopics">Topics (one per line, up to 100)</label><textarea id="draftTopics" rows="6"></textarea>' +
    '<label class="check"><input type="checkbox" id="draftCloud">Allow eligible free cloud AI to receive these instructions, topics and the previous draft. Leave off for local-only work.</label>' +
    '<label class="check"><input type="checkbox" id="draftOvernight">Keep Rover running in the background for this task after closing its window. Reopen Rover to manage it; Quit stops the process.</label>' +
    '<div class="row"><button class="primary" id="draftStart">Queue drafts</button><button id="draftRefresh">Refresh</button></div><p class="small muted" id="draftNotice" role="status"></p></div><div id="draftList"></div>';
  const list = v.querySelector("#draftList");
  const notice = v.querySelector("#draftNotice");
  let loading = false;
  const refresh = async () => {
    if (loading || !current() || !list.isConnected) return;
    loading = true;
    try {
      const rows = await api("GET", "/api/jiv/drafts");
      if (!current() || !list.isConnected) return;
      list.replaceChildren();
      for (const task of rows) {
        const completed = task.completed || [], remaining = task.remaining || [];
        const card = document.createElement("div");
        card.className = "card";
        const heading = document.createElement("h2");
        heading.textContent = task.instruction.slice(0, 120);
        card.append(heading);
        const status = document.createElement("p");
        status.textContent = task.state + " · " + completed.length + "/" + (completed.length + remaining.length) + " drafts saved" + (task.keep_running ? " · Overnight enabled" : "");
        card.append(status);
        if (task.last_error) {
          const warning = document.createElement("p");
          warning.className = "small muted";
          warning.textContent = task.last_error + (task.state === "queued" && task.retry_after ? " Next eligible retry: " + new Date(task.retry_after).toLocaleString() : "");
          card.append(warning);
        }
        const progress = document.createElement("progress");
        progress.max = completed.length + remaining.length || 1;
        progress.value = completed.length;
        card.append(progress);
        if (remaining.length) {
          const next = document.createElement("p");
          next.textContent = "Next: " + remaining[0];
          card.append(next);
        }
        const controls = document.createElement("div");
        controls.className = "row";
        const action = (label, handler) => {
          const b = document.createElement("button");
          b.textContent = label;
          b.onclick = async () => {
            b.disabled = true;
            try { await handler(); await refresh(); }
            catch (e) { notice.textContent = e.message; }
            finally { b.disabled = false; }
          };
          controls.append(b);
        };
        if (task.state === "queued" || task.state === "paused") {
          action(task.state === "queued" ? "Pause" : "Resume", () => api("POST", "/api/jiv/drafts/" + encodeURIComponent(task.task) + "/state", {state: task.state === "queued" ? "paused" : "queued"}));
          action("Cancel", async () => {
            if (window.confirm("Cancel this task? Saved drafts will remain.")) await api("POST", "/api/jiv/drafts/" + encodeURIComponent(task.task) + "/state", {state:"cancelled"});
          });
        }
        if (completed.length) {
          action("Export Markdown", () => {
            const url = URL.createObjectURL(new Blob([completed.join("\n\n---\n\n")], {type:"text/markdown;charset=utf-8"}));
            const a = document.createElement("a");
            a.href = url; a.download = "jiv-" + task.task + ".md";
            document.body.append(a); a.click(); a.remove();
            setTimeout(() => URL.revokeObjectURL(url), 1000);
          });
        }
        card.append(controls); list.append(card);
      }
      if (!rows.length) list.textContent = "No draft tasks yet.";
    } catch (e) { if (current()) notice.textContent = e.message; }
    finally { loading = false; }
  };
  v.querySelector("#draftStart").onclick = async (e) => {
    const b = e.currentTarget;
    b.disabled = true;
    try {
      const instruction = v.querySelector("#draftInstruction").value.trim();
      const topics = v.querySelector("#draftTopics").value.split(/\r?\n/).map(s=>s.trim()).filter(Boolean);
      await api("POST", "/api/jiv/drafts", {instruction, topics, cloud:v.querySelector("#draftCloud").checked, keep_running:v.querySelector("#draftOvernight").checked});
      notice.textContent = "Task saved. Jiv will process it when an eligible model is available.";
      await refresh();
    } catch (err) { notice.textContent = err.message; }
    finally { b.disabled = false; }
  };
  v.querySelector("#draftRefresh").onclick = refresh;
  await refresh();
  const poll = async () => {
    if (!current() || !list.isConnected) return;
    if (!document.hidden && !list.contains(document.activeElement)) await refresh();
    setTimeout(poll, 5000);
  };
  setTimeout(poll, 5000);
}, "jiv-drafts");
