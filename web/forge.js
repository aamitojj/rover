"use strict";
(function () {
  const nav = document.getElementById("nav");
  if (nav) {
    const before = nav.querySelector('a[data-route="settings"]');
    for (const [key,label,icon] of [["jiv-workbench","Jiv Workbench","cpu"],["jiv-pool","AI Pool","network"],["jiv-drafts","Draft Queue","list-todo"]]) {
      if (nav.querySelector('a[data-route="' + key + '"]')) continue;
      const a = document.createElement("a");
      a.href = "#/" + key; a.dataset.route = key;
      a.innerHTML = ic(icon) + "<span>" + label + "</span>";
      a.title = label; a.setAttribute("aria-label",label);
      nav.insertBefore(a,before);
    }
    const names = () => nav.querySelectorAll("a[data-route]").forEach(a => {
      const s = a.querySelector("span");
      if (s && s.textContent.trim()) { a.title = s.textContent.trim(); a.setAttribute("aria-label",s.textContent.trim()); }
    });
    names();
    new MutationObserver(names).observe(nav,{childList:true});
  }
  const search = document.getElementById("forgeSearch");
  if (search) {
    search.insertAdjacentHTML("afterbegin",ic("search"));
    search.onclick = () => document.getElementById("palBtn")?.click();
  }
  const bell = document.getElementById("forgeBell");
  if (bell) { bell.innerHTML=ic("bell"); bell.onclick=()=>document.getElementById("bell")?.click(); }
  const settings = document.getElementById("forgeSettings");
  if (settings) settings.innerHTML=ic("settings");
})();

window.forgeDashboard = async function (root) {
  if (!root) return;
  const alive = () => root.isConnected && (location.hash === "" || location.hash === "#/dashboard");
  const add = (parent,tag,text,cls) => {
    const el = document.createElement(tag);
    if (text != null) el.textContent = text;
    if (cls) el.className = cls;
    parent.append(el); return el;
  };
  const card = (icon,title) => {
    const c = add(root,"div",null,"card");
    const h = add(c,"h2",null);
    h.innerHTML = ic(icon) + " " + title;
    return c;
  };
  const traffic = card("chart-line","Website analytics");
  const taskCard = card("cpu","Jiv & deployment tasks");
  const tools = add(traffic,"div",null,"forge-traffic");
  const selector = add(tools,"select"); selector.setAttribute("aria-label","Analytics project");
  const summary = add(traffic,"div","Loading project list…","muted small");
  const taskList = add(taskCard,"div","Loading task summaries…","muted small");
  let sequence = 0;
  const link = (parent,href,label) => { const a = add(parent,"a",label,"btn sm"); a.href=href; return a; };
  link(taskCard,"#/command-center","Open Command Centre");
  link(taskCard,"#/jiv-drafts","Draft queue");
  link(traffic,"#/analytics","Full analytics");
  const fmt = n => Number(n || 0).toLocaleString();
  const val = n => Math.max(0,Number.isFinite(Number(n)) ? Number(n) : 0);
  const renderTraffic = async () => {
    const slug = selector.value, seq = ++sequence;
    summary.replaceChildren(); add(summary,"p","Loading recorded traffic…");
    if (!slug) { summary.textContent="No project selected."; return; }
    try {
      const d = await api("GET","/api/analytics/"+encodeURIComponent(slug)+"?days=28");
      if (!alive() || seq !== sequence) return;
      summary.replaceChildren();
      add(summary,"strong",fmt(d.pageviews)+" recorded pageviews","forge-traffic-total");
      add(summary,"p","Past 28 days · "+fmt(d.errors)+" recorded HTTP errors","small muted");
      const daily = (d.days || []).filter(x=>/^\d{4}-\d{2}-\d{2}$/.test(x.name)).sort((a,b)=>a.name.localeCompare(b.name));
      if (!daily.length) add(summary,"p","No daily traffic records returned. Check tracking before interpreting zero counts.");
      else {
        const days = daily.map(x=>val(x.count)), peak=Math.max(1,...days);
        const points=days.map((n,i)=>[20+((days.length===1?.5:i/(days.length-1))*560),130-110*n/peak]);
        const line=points.map(p=>p.map(n=>n.toFixed(1)).join(",")).join(" ");
        const svg=document.createElementNS("http://www.w3.org/2000/svg","svg");
        svg.setAttribute("viewBox","0 0 600 150");svg.setAttribute("class","forge-chart");
        svg.setAttribute("role","img");svg.setAttribute("aria-label","Recorded pageviews on "+daily.length+" dates; peak "+peak);
        const shape=(name,attrs)=>{const n=document.createElementNS(svg.namespaceURI,name); for(const [k,v] of Object.entries(attrs))n.setAttribute(k,String(v));svg.append(n);};
        for(const y of [20,57,94,130]) shape("line",{x1:20,x2:580,y1:y,y2:y,class:"gridline"});
        shape("polygon",{points:points[0][0]+",130 "+line+" "+points[points.length-1][0]+",130",class:"area"});
        shape("polyline",{points:line,class:"trend"});
        if(points.length===1)shape("circle",{cx:points[0][0],cy:points[0][1],r:3,fill:"var(--accent)"});
        summary.append(svg);
        const labels=add(summary,"div",null,"forge-chart-labels");
        add(labels,"span",daily[0].name);add(labels,"span","Peak: "+fmt(peak));add(labels,"span",daily[daily.length-1].name);
      }
      const breakdown=add(summary,"div",null,"forge-breakdown");
      for(const [title,rows] of [["Top referrers",d.referrers],["Top countries",d.countries]]){
        const group=add(breakdown,"div");add(group,"h3",title);
        const top=(rows||[]).slice(0,5);const max=Math.max(1,...top.map(x=>val(x.count)));
        if(!top.length)add(group,"p","No records","small muted");
        for(const x of top){
          const row=add(group,"div",null,"forge-bar-row");const name=add(row,"span",String(x.name||"Unknown"));name.title=name.textContent;
          const meter=add(row,"span",null,"forge-meter"); const bar=add(meter,"i");bar.style.width=(100*val(x.count)/max)+"%";
          add(row,"span",fmt(x.count));
        }
      }
    }catch(err){if(alive()&&seq===sequence)summary.textContent="Analytics unavailable: "+err.message;}
  };
  selector.onchange=renderTraffic;
  const trafficLoad = (async()=>{
    try{
      const data=await api("GET","/api/sites");
      if(!alive())return;
      for(const s of data.sites||(Array.isArray(data)?data:[])){
        if(!s.slug||s.archived)continue;
        const o=add(selector,"option",s.name||s.slug);o.value=s.slug;
      }
      if(!selector.options.length){summary.textContent="Add a project to view recorded analytics.";selector.disabled=true;return;}
      await renderTraffic();
    }catch(err){if(alive())summary.textContent="Project list unavailable: "+err.message;}
  })();
  const tasksLoad=(async()=>{
    try{
      const d=await api("GET","/api/command-center");
      if(!alive())return;
      taskList.replaceChildren();
      add(taskList,"p",fmt(d.servers)+" saved servers · "+fmt(d.integrations)+" integrations","small muted");
      const rows=(d.tasks||[]).slice(0,5);
      if(!rows.length)add(taskList,"p","No recent job or Jiv plan records.");
      for(const t of rows){
        const row=add(taskList,"div",null,"forge-task");const head=add(row,"div",null,"row");
        add(head,"b",String(t.kind||"Task"));add(head,"span",String(t.state||"unknown"),"small muted");
        const pct=Math.min(100,val(t.progress));
        const p=add(row,"progress");p.max=100;p.value=pct;p.setAttribute("aria-label",pct+"% measured progress");
        add(row,"span",pct+"% measured progress","small muted");
      }
    }catch(err){if(alive())taskList.textContent="Task summaries unavailable: "+err.message;}
  })();
  await Promise.all([trafficLoad,tasksLoad]);
};
