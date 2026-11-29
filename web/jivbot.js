"use strict";
(function () {
  const bot = document.getElementById("jivBot");
  const dock = document.getElementById("jivDock");
  const jiv = document.getElementById("jiv");
  const status = document.getElementById("jivBotStatus");
  if (!bot || !dock || !jiv || !status) return;
  let pos = store("jivBotPosition") || null;
  let drag = null, suppressClick = false;
  function place() {
    const w = bot.offsetWidth || 100, h = bot.offsetHeight || 48;
    const x = Math.max(8, Math.min(window.innerWidth - w - 8, pos ? pos.x : window.innerWidth - w - 20));
    const y = Math.max(8, Math.min(window.innerHeight - h - 8, pos ? pos.y : window.innerHeight - h - 20));
    bot.style.left = x + "px"; bot.style.top = y + "px";
    const dw = Math.min(460, window.innerWidth - 16);
    dock.style.left = Math.max(8, Math.min(window.innerWidth - dw - 8, x + w - dw)) + "px";
    dock.style.width = dw + "px";
    const below = y < window.innerHeight / 2;
    dock.style.top = below ? (y + h + 8) + "px" : "auto";
    dock.style.bottom = below ? "auto" : (window.innerHeight - y + 8) + "px";
    dock.style.setProperty("--jiv-room", Math.max(100, below ? window.innerHeight-y-h-75 : y-75) + "px");
  }
  bot.addEventListener("pointerdown", e => {
    if (e.button !== 0) return;
    const rect = bot.getBoundingClientRect();
    drag = {id:e.pointerId, x:e.clientX, y:e.clientY, left:rect.left, top:rect.top, moved:false};
    bot.setPointerCapture(e.pointerId);
  });
  bot.addEventListener("pointermove", e => {
    if (!drag || drag.id !== e.pointerId) return;
    if (Math.hypot(e.clientX-drag.x,e.clientY-drag.y)>5) drag.moved=true;
    if (drag.moved) { pos={x:drag.left+e.clientX-drag.x,y:drag.top+e.clientY-drag.y}; place(); }
  });
  function finish(e) {
    if (!drag || drag.id !== e.pointerId) return;
    if (drag.moved) { suppressClick=true; const r=bot.getBoundingClientRect(); pos={x:r.left,y:r.top}; store("jivBotPosition",pos); }
    drag=null;
  }
  bot.addEventListener("pointerup",finish);
  bot.addEventListener("pointercancel",finish);
  bot.addEventListener("pointerdown",()=>{suppressClick=false;});
  bot.addEventListener("click",()=>{
    if(suppressClick){suppressClick=false;return;}
    if(jiv.classList.contains("full")) return;
    jivOpen(!jiv.classList.contains("open"));
    if(jiv.classList.contains("open")) document.getElementById("cIn").focus();
  });
  bot.addEventListener("keydown",e=>{
    if(e.key==="Home"){e.preventDefault();pos=null;store("jivBotPosition",null);place();}
  });
  function refresh() {
    const full=jiv.classList.contains("full"), open=jiv.classList.contains("open");
    bot.hidden=full; bot.setAttribute("aria-expanded",String(open&&!full));
    let p;
    for (let i = chat.length - 1; i >= 0; i--) {
      const candidate = chat[i].plan;
      if (candidate && ["running","waiting","failed"].includes(candidate.state)) { p = candidate; break; }
    }
    const before = status.textContent;
    if(p) {
      const pct=Number.isFinite(p.progress)?p.progress:Math.floor(100*p.steps.filter(s=>s.state==="done").length/Math.max(1,p.steps.length));
      status.textContent=p.state==="failed"?"Needs help":p.steps.some(s=>s.state==="needs_confirm")?"Confirm "+pct+"%":(p.state==="waiting"?"Waiting ":"Working ")+pct+"%";
    } else status.textContent=chatAbort?"Thinking…":"Jiv";
    if (before !== status.textContent || !bot.style.left) place();
  }
  window.jivBotRefresh=refresh;
  new MutationObserver(refresh).observe(jiv,{attributes:true,attributeFilter:["class"]});
  window.addEventListener("resize",place);
  setInterval(() => { if (!document.hidden) refresh(); },1500);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
  refresh();
})();