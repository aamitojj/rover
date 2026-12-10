"use strict";
route(/^\/jiv-workbench$/, async () => {
  const v = view();
  v.innerHTML = '<div class="head"><h1>Jiv Workbench</h1><a class="btn sm" href="#/command-center">Command Centre</a></div>' +
    '<div class="card"><h2>Project batch editing</h2><p>Generate changes locally for up to eight selected or new files, review all replacements, then export an isolated ZIP or save an unpublished deployment draft. No deployment or shell execution.</p><label>Project<select id="wbProject"></select></label><button id="wbLoad">List eligible files</button><label>Existing files (Ctrl-click to select several)<select id="wbFiles" multiple size="6"></select></label><label>New file paths, one per line (optional)<textarea id="wbNew" rows="3"></textarea></label><label>Instructions<textarea id="wbInstruction" rows="5" maxlength="4000"></textarea></label><div class="row"><button id="wbPropose" class="primary">Generate batch</button><button id="wbSEO">SEO audit</button><button id="wbSitemap">Generate sitemap</button><button id="wbSubmitSitemap">Submit published sitemap</button><button id="wbGoogle">Google Analytics insights</button></div><p id="wbStatus" role="status"></p><div id="wbResult"></div></div>' +
    '<div class="card"><h2>Public reference research</h2><p>Search Wikipedia introductions and optional biomedical abstracts as starting references. Your query is sent to the selected public providers; do not include private information. Local AI can summarise the extracts, but primary-source verification is still required.</p><label>Public topic<input id="wbQuery" maxlength="300"></label><label class="check"><input id="wbSummarize" type="checkbox">Summarise using local AI</label><label class="check"><input id="wbScientific" type="checkbox">Include Europe PMC scientific abstracts</label><button id="wbResearch">Find references</button><button id="wbResearchDraft">Research and draft article</button><div id="wbSources"></div></div>';
  const e = id => v.querySelector("#" + id);
  const project = e("wbProject"), status = e("wbStatus"), result = e("wbResult");
  const alive = () => location.hash === "#/jiv-workbench" && status.isConnected;
  const endpoint = suffix => "/api/jiv/workbench/" + encodeURIComponent(project.value) + "/" + suffix;
  let running = false;
  const work = async (label, fn) => {
    if (running || !alive()) return;
    running = true;
    project.disabled = true;
    for (const b of v.querySelectorAll("button")) b.disabled = true;
    status.textContent = label;
    try { await fn(); if (alive()) status.textContent = "Ready."; }
    catch (err) { if (alive()) status.textContent = err.message; }
    finally {
      running = false;
      if (alive()) {
        project.disabled = false;
        for (const b of v.querySelectorAll("button")) b.disabled = false;
      }
    }
  };
  const put = (parent, tag, text) => {
    const n = document.createElement(tag);
    n.textContent = text;
    parent.append(n);
    return n;
  };
  const pre = (parent, value) => {
    const n = put(parent, "pre", typeof value === "string" ? value : JSON.stringify(value, null, 2));
    n.style.maxHeight = "320px"; n.style.overflow = "auto"; n.style.whiteSpace = "pre-wrap";
    return n;
  };
  const option = (select, value, label) => {
    const o = document.createElement("option"); o.value = value; o.textContent = label; select.append(o);
  };
  project.onchange = () => { e("wbFiles").replaceChildren(); result.replaceChildren(); };
  e("wbLoad").onclick = () => work("Loading eligible files…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    const d = await api("GET", "/api/jiv/studio/" + encodeURIComponent(project.value) + "/scan");
    if (!alive()) return;
    e("wbFiles").replaceChildren();
    for (const name of d.files || []) option(e("wbFiles"), name, name);
  });
  e("wbPropose").onclick = () => work("Generating local proposals; keep this page open…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    result.replaceChildren();
    const d = await api("POST", endpoint("propose"), {
      files:Array.from(e("wbFiles").selectedOptions, o=>o.value),
      new_files:e("wbNew").value.split(/\r?\n/).map(s=>s.trim()).filter(Boolean),
      instruction:e("wbInstruction").value.trim()
    });
    if (!alive()) return;
    put(result, "p", "Before: " + JSON.stringify(d.before) + " · After: " + JSON.stringify(d.after));
    for (const edit of d.edits) {
      const detail = document.createElement("details");
      put(detail, "summary", (edit.create ? "New: " : "Edit: ") + edit.file);
      if (!edit.create) { put(detail, "h4", "Original"); pre(detail, edit.original); }
      put(detail, "h4", "Replacement"); pre(detail, edit.replacement);
      result.append(detail);
    }
    if (d.blocked) { put(result, "p", d.blocked); return; }
    const b = put(result, "button", "Approve all and export ZIP");
    b.onclick = () => work("Rechecking the snapshot and exporting…", async () => {
      if (!window.confirm("Export all reviewed changes? This will not deploy anything.")) return;
      const res = await fetch(endpoint("export"), {method:"POST",headers:{"X-Rover":"1","Content-Type":"application/json"},body:JSON.stringify({manifest:d.manifest,edits:d.edits.map(({file,sha256,replacement,create})=>({file,sha256,replacement,create}))})});
      if (!res.ok) throw new Error((await res.json()).error || "Export failed");
      const url = URL.createObjectURL(await res.blob()), a = document.createElement("a");
      a.href = url; a.download = "rover-jiv-batch.zip"; document.body.append(a); a.click(); a.remove();
      setTimeout(()=>URL.revokeObjectURL(url),1000);
    });
    const stage = put(result, "button", "Approve all and save staging draft");
    const panel = document.createElement("div");
    result.append(panel);
    stage.onclick = () => work("Rechecking the snapshot and saving draft…", async () => {
      if (!window.confirm("Save all reviewed changes as an unpublished draft?")) return;
      const x = await api("POST", endpoint("stage"), {confirmed:true, manifest:d.manifest, edits:d.edits.map(({file,sha256,replacement,create})=>({file,sha256,replacement,create}))});
      await jobPanel(x.job, panel, {title:"Saving draft", doneTitle:"Draft saved"});
    });
  });
  e("wbSEO").onclick = () => work("Auditing static HTML…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    const d = await api("GET", endpoint("seo"));
    if (!alive()) return;
    result.replaceChildren();
    put(result, "p", d.note + " Pages inspected: " + d.pages.length + "; skipped: " + d.skipped);
    put(result, "h3", "Sitemap and robots");
    pre(result, d.sitemap);
    for (const p of d.pages) {
      if (!p.findings.length) continue;
      const detail = document.createElement("details");
      put(detail, "summary", p.file + " · " + p.findings.length + " findings");
      pre(detail, p);
      const b = put(detail, "button", "Use these findings as editing instructions");
      b.onclick = () => {
        const file = Array.from(e("wbFiles").options).find(o=>o.value===p.file);
        if (file) file.selected = true;
        e("wbInstruction").value = "Review " + p.file + ": " + p.findings.join("; ") + ". Unresolved link targets: " + (p.broken_internal_links || []).join(", ") + ". Improve only supported findings. Do not invent facts or URLs.";
      };
      result.append(detail);
    }
  });
  e("wbSitemap").onclick = () => work("Generating a candidate sitemap from local HTML…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    const origin = window.prompt("Canonical HTTPS origin (e.g. https://example.com)");
    if (!origin) return;
    const d = await api("POST", endpoint("sitemap"), {origin});
    if (!alive()) return;
    result.replaceChildren();
    put(result, "p", d.note + " " + d.entries + " URLs; " + d.skipped + " HTML pages excluded.");
    put(result, "p", "Intended location: " + d.url);
    pre(result, d.xml);
    const b = put(result, "button", "Download sitemap.xml");
    b.onclick = () => {
      const url = URL.createObjectURL(new Blob([d.xml], {type:"application/xml;charset=utf-8"}));
      const a = document.createElement("a"); a.href=url; a.download="sitemap.xml"; document.body.append(a); a.click(); a.remove(); setTimeout(()=>URL.revokeObjectURL(url),1000);
    };
  });
  e("wbSubmitSitemap").onclick = () => work("Submitting published sitemap to assigned Search Console property…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    const url = window.prompt("Already-published HTTPS sitemap URL (must be on this project's domain)");
    if (!url || !window.confirm("Submit this published sitemap using the project's assigned Google Search Console integration? Write-authorised credentials are required.")) return;
    const d = await api("POST", endpoint("sitemap-submit"), {url, confirmed:true});
    if (!alive()) return;
    result.replaceChildren(); put(result, "p", d.note);
  });
  e("wbGoogle").onclick = () => work("Retrieving assigned Google reports and local analysis…", async () => {
    if (!project.value) throw new Error("Choose a project first.");
    const d = await api("POST", endpoint("google"), {analyze:true});
    if (!alive()) return;
    result.replaceChildren(); put(result, "p", d.note); pre(result, d.observations);
    if (d.analysis) pre(result, d.analysis);
    if (d.analysis_error) put(result, "p", d.analysis_error);
  });
  const research = draft => work(draft ? "Fetching references and drafting locally…" : "Fetching public references…", async () => {
    const d = await api("POST", "/api/jiv/research", {query:e("wbQuery").value.trim(),summarize:e("wbSummarize").checked,draft,scientific:e("wbScientific").checked});
    if (!alive()) return;
    const sources = e("wbSources"); sources.replaceChildren();
    put(sources, "p", d.note);
    for (const warning of d.warnings || []) put(sources, "p", warning);
    for (const [i,s] of d.sources.entries()) {
      put(sources, "h3", (i+1) + ". " + s.title);
      put(sources, "p", (s.provider || "Public source") + " · " + s.url);
      put(sources, "p", s.extract);
    }
    if (!d.sources.length) put(sources, "p", "No matching extracts returned.");
    if (d.analysis) {
      pre(sources, d.analysis);
      if (draft) {
        const download = put(sources, "button", "Export draft with source list");
        download.onclick = () => {
          const text = d.analysis + "\n\n## Retrieved source list\n" + d.sources.map((s,i)=>(i+1)+". "+s.title+" — "+s.url).join("\n") + "\n\nDraft: verify primary sources before publication.\n";
          const url = URL.createObjectURL(new Blob([text], {type:"text/markdown;charset=utf-8"}));
          const a = document.createElement("a"); a.href=url; a.download="jiv-research-draft.md"; document.body.append(a); a.click(); a.remove(); setTimeout(()=>URL.revokeObjectURL(url),1000);
        };
      }
    }
    if (d.analysis_error) put(sources, "p", d.analysis_error);
  });
  e("wbResearch").onclick = () => research(false);
  e("wbResearchDraft").onclick = () => research(true);
  try {
    const d = await api("GET", "/api/sites");
    if (!alive()) return;
    for (const s of d.sites || (Array.isArray(d) ? d : [])) {
      if (s.slug && !s.archived) option(project, s.slug, s.name || s.slug);
    }
  } catch (err) { if (alive()) status.textContent = err.message; }
}, "jiv-workbench");
