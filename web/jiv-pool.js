"use strict";
route(/^\/jiv-pool$/, async () => {
  const v = view();
  v.innerHTML = '<div class="head"><h1>Jiv free AI pool</h1><a class="btn sm" href="#/command-center">Command Centre</a></div>' +
    '<div class="card"><p>Connect additional independently authorised OpenRouter profiles using explicitly free models. Use only accounts and quotas you are permitted to use; do not create accounts to bypass service limits. Keys are protected in Rover settings. Local models remain available separately.</p>' +
    '<label for="poolName">Profile name</label><input id="poolName" maxlength="80" placeholder="My approved provider profile">' +
    '<label for="poolKey">API key</label><input id="poolKey" type="password" autocomplete="off">' +
    '<label for="poolModel">Free model ID</label><input id="poolModel" placeholder="provider/model:free">' +
    '<label class="check"><input id="poolConsent" type="checkbox">I am authorised to use this profile, agree to its limits, and allow Jiv to send instructions and permitted context when cloud AI is selected.</label>' +
    '<div class="row"><button id="poolAdd" class="primary">Save profile</button><button id="poolRefresh">Refresh</button><a class="btn" href="#/settings/ai">Other AI settings</a></div><p id="poolStatus" role="status"></p></div><div id="poolList"></div>';
  const $p = id => v.querySelector("#" + id);
  const list = $p("poolList"), status = $p("poolStatus");
  const alive = () => location.hash === "#/jiv-pool" && list.isConnected;
  let loading = false;
  const refresh = async () => {
    if (!alive() || loading) return;
    loading = true;
    try {
      const profiles = await api("GET", "/api/jiv/pool");
      if (!alive()) return;
      list.replaceChildren();
      for (const p of profiles) {
        const card = document.createElement("div");
        card.className = "card";
        const h = document.createElement("h2");
        h.textContent = p.name;
        const desc = document.createElement("p");
        desc.textContent = p.model + " · " + p.key_hint + " · " + (p.available ? "Eligible (not tested)" : "Unavailable / cooldown");
        const remove = document.createElement("button");
        remove.textContent = "Disconnect";
        remove.onclick = async () => {
          if (!window.confirm("Disconnect this AI profile?")) return;
          remove.disabled = true;
          try { await api("DELETE", "/api/jiv/pool/" + encodeURIComponent(p.id)); await refresh(); }
          catch (e) { if (alive()) status.textContent = e.message; }
          finally { remove.disabled = false; }
        };
        card.append(h, desc, remove); list.append(card);
      }
      if (!profiles.length) list.textContent = "No additional profiles. The existing free OpenRouter connection and local AI can still be used.";
    } catch (e) { if (alive()) status.textContent = e.message; }
    finally { loading = false; }
  };
  $p("poolAdd").onclick = async e => {
    const b = e.currentTarget;
    b.disabled = true;
    try {
      await api("POST", "/api/jiv/pool", {name:$p("poolName").value, key:$p("poolKey").value, model:$p("poolModel").value, consent:$p("poolConsent").checked});
      if (!alive()) return;
      $p("poolKey").value = "";
      $p("poolConsent").checked = false;
      status.textContent = "Profile saved. Free-only Jiv routing will consider it when eligible.";
      await refresh();
    } catch (e) { if (alive()) status.textContent = e.message; }
    finally { b.disabled = false; }
  };
  $p("poolRefresh").onclick = refresh;
  await refresh();
}, "jiv-pool");
