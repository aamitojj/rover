"use strict";
route(/^\/jiv-studio$/, async () => {
  const v = view();
  const current = () => location.hash === "#/jiv-studio";
  v.innerHTML = '<div class="head"><h1>Jiv Project Studio</h1><a class="btn sm" href="#/command-center">Command Centre</a></div>' +
    '<div class="card"><p>Scan a local project snapshot, ask local AI to explain check results and Rover analytics, or review coordinated replacements for up to three text files. No production files or servers are changed. Static checks are not a complete security audit or application build.</p>' +
    '<label for="studioProject">Project</label><select id="studioProject"></select>' +
    '<div class="row"><button class="primary" id="studioScan">Scan project</button><button id="studioInsights">AI insights</button></div><p id="studioStatus" role="status" class="small muted"></p></div>' +
    '<div id="studioReport"></div><div class="card" id="studioEditor" hidden><h2>Review a file change</h2><label for="studioFile">Eligible text file</label><select id="studioFile"></select><label for="studioRelated">Related files (optional; choose up to two using Ctrl)</label><select id="studioRelated" multiple size="5"></select><label for="studioInstruction">Change instructions</label><textarea id="studioInstruction" rows="4" maxlength="4000" placeholder="Improve this page without changing its existing features."></textarea><button id="studioPropose">Generate and check changes</button><div id="studioReview"></div></div><div class="card"><h2>Clone to staging</h2><p>Copy the selected project’s local website files into a draft of another existing project. No live site is changed.</p><label for="studioCloneTarget">Destination project</label><select id="studioCloneTarget"></select><button id="studioClone">Create staged copy</button><div id="studioCloneJob"></div></div>';
  const el = id => v.querySelector("#" + id);
  const status = el("studioStatus");
  const project = el("studioProject");
  const report = el("studioReport");
  const editor = el("studioEditor");
  const review = el("studioReview");
  let busy = false;
  const alive = () => current() && status.isConnected;
  const withWork = async (label, fn) => {
    if (busy || !alive()) return;
    busy = true;
    project.disabled = true;
    for (const b of v.querySelectorAll("button")) b.disabled = true;
    status.textContent = label;
    try { await fn(); if (alive()) status.textContent = "Ready."; }
    catch (e) { if (alive()) status.textContent = e.message; }
    finally {
      busy = false;
      if (alive()) {
        project.disabled = false;
        for (const b of v.querySelectorAll("button")) b.disabled = false;
      }
    }
  };
  const endpoint = suffix => "/api/jiv/studio/" + encodeURIComponent(project.value) + "/" + suffix;
  const option = (select, value, label) => {
    const o = document.createElement("option");
    o.value = value; o.textContent = label; select.append(o);
  };
  const textBlock = (parent, tag, value) => {
    const node = document.createElement(tag);
    node.textContent = value;
    parent.append(node);
    return node;
  };
  const card = (parent, title) => {
    const node = document.createElement("div");
    node.className = "card";
    textBlock(node, "h2", title);
    parent.append(node);
    return node;
  };
  const showReport = d => {
    report.replaceChildren();
    const c = card(report, "Static project scan");
    textBlock(c, "p", (d.project?.framework || "Project") + " · " + d.files + " published files");
    textBlock(c, "p", Object.entries(d.counts || {}).map(([k,n]) => k + ": " + n).join(" · "));
    for (const check of d.checks || []) {
      if (check.status !== "warn" && check.status !== "fail") continue;
      const detail = document.createElement("details");
      textBlock(detail, "summary", check.status.toUpperCase() + " · " + check.title);
      textBlock(detail, "p", check.fix || check.explain || check.summary);
      for (const item of (check.items || []).slice(0,20)) textBlock(detail, "p", (item.file || "") + (item.line ? ":" + item.line : "") + " " + item.detail);
      c.append(detail);
    }
  };
  project.onchange = () => { report.replaceChildren(); review.replaceChildren(); editor.hidden = true; };
  el("studioScan").onclick = () => withWork("Scanning local snapshot…", async () => {
    const d = await api("GET", endpoint("scan"));
    if (!alive()) return;
    showReport(d.report);
    el("studioFile").replaceChildren();
    el("studioRelated").replaceChildren();
    for (const file of d.files || []) { option(el("studioFile"), file, file); option(el("studioRelated"), file, file); }
    review.replaceChildren();
    editor.hidden = !(d.files || []).length;
  });
  el("studioInsights").onclick = () => withWork("Running local AI analysis; this may take several minutes…", async () => {
    const d = await api("POST", endpoint("insights"), {});
    if (!alive()) return;
    const c = card(report, "Local AI analysis");
    textBlock(c, "pre", JSON.stringify(d.observations, null, 2));
    const answer = textBlock(c, "div", d.analysis);
    answer.style.whiteSpace = "pre-wrap";
  });
  el("studioPropose").onclick = () => withWork("Generating and checking a replacement locally…", async () => {
    review.replaceChildren();
    const files = [...new Set([el("studioFile").value, ...Array.from(el("studioRelated").selectedOptions, x => x.value)])];
    if (files.length > 3) throw new Error("Choose at most three files");
    const d = await api("POST", endpoint("batch-propose"), {files, instruction:el("studioInstruction").value.trim()});
    if (!alive()) return;
    textBlock(review, "p", "Before: " + JSON.stringify(d.before) + " · After: " + JSON.stringify(d.after));
    for (const edit of d.edits) {
      textBlock(review, "h3", edit.file);
      for (const [label, value] of [["Original",edit.original],["Proposed replacement",edit.replacement]]) {
        textBlock(review, "h4", label);
        const pre = textBlock(review, "pre", value);
        pre.style.maxHeight = "320px"; pre.style.overflow = "auto";
      }
    }
    if (d.blocked) { textBlock(review, "p", d.blocked); return; }
    const b = document.createElement("button");
    b.className = "primary";
    b.textContent = "Approve and save staging draft";
    const job = document.createElement("div");
    b.onclick = () => withWork("Rechecking and saving isolated draft…", async () => {
      if (!window.confirm("Approve all reviewed changes? No website will be published.")) return;
      const x = await api("POST", endpoint("batch-stage"), {confirmed:true, edits:d.edits.map(({file,sha256,replacement})=>({file,sha256,replacement}))});
      await jobPanel(x.job, job, {title:"Saving staging draft", doneTitle:"Draft saved"});
    });
    review.append(b, job);
    const a = document.createElement("a");
    a.href = "#/project/" + encodeURIComponent(project.value) + "/deploys";
    a.textContent = "Open deployment history to preview or publish";
    review.append(a);
    textBlock(review, "p", "Generated code is not executed by these static checks. Preview and test before publishing.");
  });
  el("studioClone").onclick = () => withWork("Creating staged copy…", async () => {
    const target = el("studioCloneTarget").value;
    if (!target || target === project.value) throw new Error("Choose a different destination project");
    if (!window.confirm("Copy website files into the destination as an unpublished draft?")) return;
    const x = await api("POST", endpoint("clone-stage"), {target, confirmed:true});
    await jobPanel(x.job, el("studioCloneJob"), {title:"Creating staged copy", doneTitle:"Staged copy saved"});
  });
  try {
    const data = await api("GET", "/api/sites");
    if (!alive()) return;
    for (const site of data.sites || (Array.isArray(data) ? data : [])) {
      if (site.slug && !site.archived) { option(project, site.slug, site.name || site.slug); option(el("studioCloneTarget"), site.slug, site.name || site.slug); }
    }
    if (!project.options.length) {
      status.textContent = "No local projects available.";
      el("studioScan").disabled = true;
      el("studioInsights").disabled = true;
    }
  } catch (e) { if (alive()) status.textContent = e.message; }
}, "jiv");
