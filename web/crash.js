// Opt-in crash reports: if Rover saved a crash report, show a small notice.
// Nothing is sent anywhere. "Report on GitHub" opens a prefilled issue that
// the user can review before submitting. "Dismiss" hides the notice.
(function () {
  async function dismiss() {
    try { await api("POST", "/api/crash/dismiss"); } catch (e) { /* ignore */ }
  }
  async function check() {
    let r;
    try { r = await api("GET", "/api/crash/pending"); } catch (e) { return; }
    if (!r || !r.pending || !/^https:\/\/github\.com\/aamitojj\/rover\/issues\/new\?/.test(r.issue_url || "")) return;
    const box = h(`<div class="toast" role="status"><div><b>Rover closed unexpectedly last time.</b><br>A crash report was saved on this PC. You can report it on GitHub if you like. Nothing is sent unless you submit the issue yourself.</div><div class="row" style="margin-top:8px"><button class="sm primary" data-a="report">Report on GitHub</button><button class="sm ghost" data-a="dismiss">Dismiss</button></div></div>`);
    box.querySelector('[data-a="report"]').onclick = async () => {
      try { await api("POST", "/api/open-external", { url: r.issue_url }); } catch (e) { err(e); return; }
      await dismiss();
      box.remove();
    };
    box.querySelector('[data-a="dismiss"]').onclick = async () => { await dismiss(); box.remove(); };
    $("#toasts").appendChild(box);
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", () => setTimeout(check, 1500));
  else setTimeout(check, 1500);
})();
