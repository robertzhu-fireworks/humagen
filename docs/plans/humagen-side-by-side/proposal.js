import {libraryPages, settingsPages, workPages} from "./sample-pages.js";

const params = new URLSearchParams(location.search);
const scene = params.get("scene") || "approval";
const variant = params.get("view") || "";
document.documentElement.dataset.tone = params.get("theme") === "light" ? "light" : "dark";
const body = document.querySelector("#scene");

const button = (label, attrs = "", tone = "") => `<button type="button" class="btn ${tone}" ${attrs}>${label}</button>`;
const feedback = `<p class="notice" role="status"></p>`;
const status = (label, tone = "") => `<span class="status ${tone}">${label}</span>`;
const pill = text => `<span class="pill">${text}</span>`;
const mark = '<span class="mark" aria-hidden="true"></span>';
const agentDot = name => `<span class="agent-dot" aria-hidden="true">${name[0]}</span>`;
const actions = (...buttons) => `<div class="actions">${buttons.join("")}</div>`;
const heading = (title, subtitle = "", action = "") => `<header class="heading"><div><h1>${title}</h1>${subtitle ? `<p class="sub">${subtitle}</p>` : ""}</div>${action}</header>`;
const section = (title, content) => `<section class="section"><h2>${title}</h2>${content}</section>`;
const list = (...rows) => `<div class="list">${rows.join("")}</div>`;
const row = (title, subtitle, right = "", attr = "") => `<div class="row" ${attr}><div><strong>${title}</strong>${subtitle ? `<span class="sub">${subtitle}</span>` : ""}</div>${right ? `<div class="side">${right}</div>` : ""}</div>`;
const pane = (content, narrow = false) => `<div class="content${narrow ? " narrow" : ""}">${content}</div>`;
const control = (title, contents) => `<label class="field">${title}${contents}</label>`;
const input = (value = "", attributes = "") => `<input value="${value}" ${attributes}>`;
const select = (...labels) => `<select>${labels.map(label => `<option>${label}</option>`).join("")}</select>`;
const dialog = (id, title, content, submit, result, danger = false) =>
  `<dialog class="dialog" id="${id}" aria-labelledby="${id}-title"><form method="dialog"><h2 id="${id}-title">${title}</h2>${content}${actions(`<button class="btn" value="cancel">Cancel</button>`,`<button class="btn ${danger ? "danger" : "primary"}" value="confirm" data-notice="${result}">${submit}</button>`)}</form></dialog>`;
const sceneLink = (name, scene) => `<a href="?scene=${scene}&theme=${document.documentElement.dataset.tone}">${name}</a>`;
const top = (title, end = "") => `<header class="topbar"><div class="top-title">${button(mark,'data-dialog="sidebar-nav" aria-label="Open navigation"',"ghost mobile-nav")}<b>${title}</b></div>${end}</header>`;
const groups = [["New","home"],["Search",null],["Sessions","sessions"],["Alerts","alerts"],["Projects","project"],["Agents","agents"],["Automations","automation"],["Artifacts","artifacts"]];
const navigation = active => `<nav class="side-nav" aria-label="Workspace navigation">${groups.map(([name,screen])=>
  screen ? `<a href="?scene=${screen}&theme=${document.documentElement.dataset.tone}"${name === active ? ' aria-current="page"' : ""}>${name}</a>` :
    button(name,'data-search-nav',"ghost")).join("")}</nav>`;
const sidebar = active => `<aside class="sidebar"><div class="logo">${mark}Humagen</div>
  ${navigation(active)}
  <div class="recent"><span>Pinned</span>${sceneLink("Launch","project")}<span>Recent</span>${sceneLink("Launch retro and checklist","approval")}${sceneLink("Release prep","runs")}</div>
  <span class="workspace">Workspace</span></aside>`;
const shell = (active, label, content, end) => `<div class="shell">${sidebar(active)}<main class="main">${top(label,end)}${content}</main>
  ${dialog("sidebar-nav","Workspace navigation",navigation(active),"Done","Navigation closed.")}
  ${dialog("sidebar-search","Search sessions",control("Search",input("",'type="search" placeholder="Search by title" data-local-search'))+
    `<div class="stack" data-search-results>${sceneLink("Launch retro and checklist","approval")}${sceneLink("Release prep","runs")}</div>`,"Done","Search closed.")}</div>`;
const tabs = (labels, panels, initial = 0) =>
  `<div data-tabs><div class="tabs" role="tablist">${labels.map((label,i)=>`<button id="tab-${i}" type="button" role="tab" aria-selected="${i === initial}" aria-controls="panel-${i}" tabindex="${i === initial ? 0 : -1}" data-tab="${i}">${label}</button>`).join("")}</div>
  ${panels.map((panel,i)=>`<section class="stack" role="tabpanel" id="panel-${i}" aria-labelledby="tab-${i}" data-panel="${i}" ${i === initial ? "" : "hidden"} style="margin-top:13px">${panel}</section>`).join("")}</div>`;
const message = (speaker, text) => speaker === "You"
  ? `<div class="message user"><p>${text}</p></div>`
  : `<div class="message"><p class="agent-name">${agentDot(speaker)}${speaker}</p><p>${text}</p></div>`;
const compose = (placeholder = "Reply") => `<div class="composer">${button("+",'data-menu="plus" aria-label="Add to message" aria-expanded="false"','icon ghost')}
  <input aria-label="${placeholder}" placeholder="${placeholder}" data-compose>${button("↑",'data-compose-send aria-label="Send preview message"','icon primary')}
  <div class="pop" data-pop hidden></div></div>`;
const chat = (messages, tray = "", placeholder) => `<div class="chat"><div class="thread">${messages}</div><div class="dock">${tray}${feedback}${compose(placeholder)}</div></div>`;
const textCard = (content) => `<div class="card stack">${content}</div>`;
const jump = (scene, label) => `<a class="btn" href="?scene=${scene}&theme=${document.documentElement.dataset.tone}">${label}</a>`;

function approvals(){
  const file = `<section class="tray" data-decision="file" ${variant === "question" ? "hidden" : ""}><header class="tray-header"><span class="status warn">Needs approval · Launch Editor</span><span class="sub">1 of 2</span></header>
    <h2>Apply the change to plan.md?</h2><p class="sub">Launch workspace · File changes require your approval.</p>
    <pre class="code">  # Launch plan\n<ins>+ Keep November 12. Confirm the owner.</ins></pre>
    ${actions(button("Keep current file",'data-decision-answer="File change declined."'),button("Apply change",'data-approve-file',"primary"),button("Next request →",'data-switch-decision="question"',"ghost"))}
  </section>`;
  const question = `<section class="tray" data-decision="question" ${variant === "question" ? "" : "hidden"}><header class="tray-header"><span class="status warn">Question · Pulse</span><span class="sub">2 of 2</span></header>
    <h2>Keep November 12 as the launch date?</h2>
    ${actions(button("Yes, keep the date",'data-decision-answer="Answered · Keep November 12."',"primary"),button("No, choose another date",'data-decision-answer="Answered · Choose another date."'),button("← Previous",'data-switch-decision="file"',"ghost"))}
    ${control("Or give another answer",input("",'placeholder="Type a reply or @mention" data-answer'))}
    ${actions(button("Send answer",'data-submit-answer'))}</section>`;
  return shell("Sessions","Launch retro and checklist",chat(
    message("You","Write a multi-step plan after approval.") +
    message("Launch Editor","I drafted plan.md and noted the owner we still need to confirm.") +
    actions(button("Review file change",'data-switch-decision="file"'),button("Open launch question",'data-switch-decision="question"')),file + question +
    `<section class="tray" data-file-receipt hidden>${status("Approved · Waiting to apply","warn")}${actions(button("Simulate apply",'data-apply-file'))}</section>`));
}
function parallelRuns(){
  const working = (agent, task, state, tone, end) => row(`<span class="run-name">${agentDot(agent)}<span>${agent}<span class="sub">${task}</span></span></span>`,"",status(state,tone)+(end||""),`data-run="${agent}"`);
  const tray = `<section class="tray"><header class="tray-header"><h2>Agent runs</h2><span class="sub" data-run-count>1 complete · 2 working · 1 queued</span></header>
    <div class="run-list">
    <details><summary>${working("Scout","Read the last three launch retros","Complete","ok",'<span class="arrow" aria-hidden="true"></span>')}</summary><p class="detail">Two of three launches posted the socials late. The release checklist now calls out an owner.</p></details>
    ${working("Forge","Collect the open launch blockers","Working","",button("Stop",'data-stop="Forge" aria-label="Stop Forge"'))}
    ${working("Launch Editor","Draft the release plan","Working","",button("Stop",'data-stop="Launch Editor" aria-label="Stop Launch Editor"'))}
    ${working("Pulse","Check the release checklist","Queued","",button("Start",'data-start="Pulse" aria-label="Start Pulse"'))}
    </div></section>`;
  return shell("Sessions","Launch retro and checklist",chat(
     message("You","Review the last launch and pull together what remains.") +
     message("Launch Editor","Scout has the retros. Forge is gathering blockers while I draft the plan."),tray));
}
function composerView(){
  const quick = `<section class="tray"><h2>Reply to Launch Editor</h2><div class="tags">${pill("Launch project")}${pill("plan.md · Revision 3")}</div></section>`;
  return shell("Sessions","Launch retro and checklist",chat(
    message("Launch Editor","The draft is ready. You can reference a file or ask another agent to review it."),quick));
}
function activityView(){
  const tool = (name, note, state, result, tone) => `<details><summary>${row(name,note,status(state,tone)+'<span class="arrow" aria-hidden="true"></span>')}</summary><p class="detail">${result}</p></details>`;
  const runs = list(
    tool("Read launch retros","Scout · 3 files · 2 seconds","Complete","Two of the three launches posted socials late.","ok"),
    tool("Read open blockers","Forge · GitHub issue #409","Complete","Banner copy needs approval before the asset can ship.","ok"),
    tool("Check the release checklist","Pulse · Source request","Failed","The checklist connection expired. Reconnect it before retrying.","bad"));
  return shell("Sessions","Launch retro and checklist",pane(heading("Activity","Launch Editor · Turn 4") + tabs(["Steps","Sources","Instructions"],[
    runs,list(row("launch-retros.md","Project · read by Scout",pill("Revision 4")),row("GitHub issue #409","Connection · read by Forge",pill("Source"))),
    list(row("Coordinator instructions","Workspace · inherited by the session"),row("Launch checklist","Project · attached to this turn"))
  ],variant.includes("instructions")?2:variant.includes("sources")?1:0)));
}
function workbenchView(){
  const browser = `<div class="stack"><div class="tray-header"><span id="browser-state">${status("Stopped")}</span>${button("Resume browser",'data-browser-resume',"primary")}</div>
     <p class="sub">Release checklist · Saved at 07:58</p>
     <div class="mock-browser card" id="browser-frame"><p class="kicker">Saved frame</p><h2>Release checklist</h2>${list(row("Confirm the release owner","Launch plan",status("Open","warn")),row("Draft the announcement","Launch plan",status("Ready","ok")))}</div></div>`;
  const terminal = `<div class="stack"><p class="sub">Review environment · Output retained</p><pre class="code">$ ls\nlaunch-retros.md\nplan.md\nrelease-checklist.md\n\n$ git status --short\n M plan.md</pre></div>`;
  const changes = `<div class="stack"><div class="tray-header"><h2>plan.md</h2>${pill("Revision 4")}</div><pre class="code">  # Launch plan\n<ins>+ Keep November 12. Confirm the owner.</ins></pre>${jump("approval","Review change")}</div>`;
  const content = `<div class="split">${chat(message("Launch Editor","I found the release checklist. Review the saved browser frame or open the proposed file change."))}
    <section class="sidepane" aria-label="Workbench">${tabs(["Browser","Terminal","Changes"],[browser,terminal,changes],variant.includes("terminal")?1:variant.includes("changes")?2:0)}</section></div>`;
  return shell("Sessions","Launch retro and checklist",content,pill("Workbench"));
}
function filesView(){
  const tabsNames = ["Files","Artifacts","Memory","Sandbox"];
  return shell("Sessions","Workspace",pane(heading("Session workspace","Launch retro and checklist") + tabs(tabsNames,[
    list(row("plan.md","Launch Editor · proposed revision 4",jump("approval","Review")),row("launch-retros.md","Scout · read from Launch",pill("Source"))),
    list(row("Launch plan.odt","Revision 3 · Document",jump("artifacts","Open"))),
    list(row("Publish socials after assets clear","Project memory · Runtime source",pill("Project"))),
    list(row("Review environment","No active session pod",status("Stopped")))
  ],variant.includes("deliverable")?1:variant.includes("memory")?2:variant.includes("sandbox")?3:0)));
}
function peopleView(){
  const people = list(row("Developer","Owner · can manage access",pill("Owner")),row("Scout","Delegated run · access through Launch",pill("Agent")));
  const related = list(row("Checklist QA","Child session · Pulse",status("Working")),row("November contingency","Forked from Launch retro and checklist",pill("Fork")));
  return shell("Sessions","Launch retro and checklist",pane(heading("People and access","Launch project",button("Share",'data-dialog="share"',"primary"))+
    tabs(["People","Related sessions"],[people,related],variant.includes("related")?1:0) + feedback +
    dialog("share","Share session",control("People",input("",'placeholder="Search by name"'))+control("Access",select("Can view","Can comment")),"Share preview","Share settings saved in preview.")));
}
function publicSite(){
  if (variant === "site-not-found") return `<main class="site"><nav><div class="logo">${mark}Humagen</div></nav>
    <div class="content narrow"><h1>Page unavailable</h1><p class="sub">The page may have moved.</p><a href="?scene=site&theme=${document.documentElement.dataset.tone}">Back to Humagen</a></div></main>`;
  if (variant === "site-terms" || variant === "site-deploy") {
    const deploying = variant === "site-deploy";
    const href = deploying ? "https://docs.withhumagen.com/guides/deploy-gcp-vm/" : "https://withhumagen.com/terms/";
    const title = deploying ? "Deploy Humagen" : "Terms";
    return `<main class="site"><nav><div class="logo">${mark}Humagen</div></nav><div class="content narrow">
      <h1>${title}</h1><p class="sub">${deploying ? "Open the deployment guide for prerequisites and setup." : "Read the terms for using Humagen."}</p><a href="${href}" target="_blank" rel="noopener">Open ${deploying ? "deployment guide" : "Terms"} ↗</a></div></main>`;
  }
  return `<main class="site"><nav><div class="logo">${mark}Humagen</div>${actions(button("Docs",'data-dialog="docs"'))}</nav>
    <div class="site-grid"><article><h1>See how models behave on your own systems</h1><p class="faint">Run agents on real work. Review consequential actions and keep the result with its record.</p>
    ${actions(button("Open the review example",'data-dialog="review-example"',"primary"))}</article>
    ${textCard(`<div class="tray-header"><b>Launch review</b>${status("Awaiting review","warn")}</div>
      ${list(row("Scout","Launch retros",status("Complete","ok")),row("Launch Editor","Proposed a change to plan.md",status("Needs approval","warn")))}
      <p class="sub">A person reviews the file change before the agent applies it.</p>`)}</div>
    ${dialog("review-example","Apply the change to plan.md?",'<pre class="code"># Launch plan\n+ Keep November 12. Confirm the owner.</pre>',"Close review","Example reviewed.")}${feedback}
    ${dialog("docs","Documentation",'<p>Explore projects, agent actions, and deployment in the Humagen docs.</p><a href="https://docs.withhumagen.com/" target="_blank" rel="noopener">Open docs ↗</a>',"Done","Documentation preview closed.")}</main>`;
}
function slackView(){
  return `<main class="slack-frame"><header class="slack-head"><strong># launch</strong>${pill("Thread")}</header>
    ${message("You","Share the launch checklist update in this channel.")}
    ${message("Humagen","I drafted the update for #launch. Review it before posting.")}
    <section class="card stack" data-decision="slack"><span class="status warn">Needs approval</span><h2>Post to #launch?</h2>
    <p class="sub">Launch workspace · Channel members can see this post.</p><div class="card">Release checklist is ready. Please confirm the owner by Friday.</div>
    ${actions(button("Don’t post",'data-decision-answer="Post declined."'),button("Approve post",'data-slack-approve',"primary"))}</section>
    <section class="card stack" id="slack-receipt" hidden>${status("Posted in #launch","ok")}<p class="sub">Delivery receipt · Request launch-update</p>${button("Open receipt",'data-dialog="receipt"')}</section>
    ${feedback}${dialog("receipt","Delivery receipt",list(row("Destination","#launch"),row("Outcome","Posted once in this preview")),"Done","Receipt reviewed.")}</main>`;
}

const helpers = {actions,button,compose,control,dialog,feedback,heading,input,jump,list,pane,pill,row,section,select,shell,status,tabs,textCard,variant};
const renderers = {approval:approvals,runs:parallelRuns,composer:composerView,activity:activityView,workbench:workbenchView,
  files:filesView,people:peopleView,site:publicSite,slack:slackView,...workPages(helpers),...libraryPages(helpers),...settingsPages(helpers)};
body.innerHTML = (renderers[scene] || approvals)();

function announce(message) {
  const target = body.querySelector(".notice");
  if (target) target.textContent = message;
}
function switchDecision(key) {
  for (const request of body.querySelectorAll("[data-decision]")) {
    request.hidden = request.dataset.decision !== key || request.dataset.resolved === "true";
    if (!request.hidden) {
      const label = request.querySelector("h2");
      label.tabIndex = -1;
      label.focus({preventScroll:true});
    }
  }
}
function resolveDecision(control, message) {
  const request = control.closest("[data-decision]");
  if (request) {
    request.dataset.resolved = "true";
    request.hidden = true;
  }
  const next = body.querySelector('[data-decision]:not([data-resolved="true"])');
  if (next) switchDecision(next.dataset.decision);
  else body.querySelector("[data-compose]")?.focus();
  announce(message);
}

const commandItems = {
  plus: [["Attach files","Choose a file"],["Agents","Find an agent"],["Approval mode","Manual"]],
  slash: [["/approval","Review approval mode"],["/context","Show attached sources"],["/environment","Switch environment"]],
  mention: [["@Scout","Agent"],["@Pulse","Agent"],["@plan.md","Project file"]],
};
function setMenu(kind) {
  const menu = body.querySelector("[data-pop]");
  if (!menu) return;
  const trigger = body.querySelector('[data-menu="plus"]');
  trigger.setAttribute("aria-expanded",String(kind === "plus"));
  menu.hidden = !kind;
  menu.innerHTML = commandItems[kind]?.map(([name,description]) =>
    `<button type="button" data-command="${name}"><span>${name}</span><small>${description}</small></button>`).join("") || "";
  if (kind === "plus") menu.querySelector("button")?.focus();
}

function chooseTab(tab) {
  const group = tab.closest("[data-tabs]");
  for (const name of group.querySelectorAll("[data-tab]")) {
    name.setAttribute("aria-selected", String(name === tab));
    name.tabIndex = name === tab ? 0 : -1;
  }
  for (const panel of group.querySelectorAll("[data-panel]")) {
    panel.hidden = panel.dataset.panel !== tab.dataset.tab;
  }
}
function updateRun(control, next) {
  const entry = control.closest("[data-run]");
  const state = entry.querySelector(".status");
  state.textContent = next;
  if (next === "Stopped") control.hidden = true;
  else {
    delete control.dataset.start;
    control.dataset.stop = entry.dataset.run;
    control.textContent = "Stop";
    control.setAttribute("aria-label", "Stop " + entry.dataset.run);
  }
  const states = [...body.querySelectorAll("[data-run] .status")].map(element => element.textContent);
  const labels = ["Complete","Working","Queued","Stopped"];
  body.querySelector("[data-run-count]").textContent = labels.map(label =>
    [states.filter(state => state === label).length, label.toLowerCase()]).filter(([count])=>count).map(pair=>pair.join(" ")).join(" · ");
  announce(entry.dataset.run+" · "+next);
}

body.addEventListener("click", (event) => {
  const target = event.target.closest("button");
  if (!target) return;
  const d = target.dataset;
  if (d.tab !== undefined) chooseTab(target);
  else if (d.dialog) document.getElementById(d.dialog)?.showModal();
  else if ("searchNav" in d) {
    target.closest("dialog")?.close();
    document.getElementById("sidebar-search")?.showModal();
  }
  else if (d.toast) announce(d.toast);
  else if ("notice" in d) {
    announce(d.notice);
    if (target.closest("dialog").id === "pause") document.getElementById("pause-state").innerHTML = status("Paused","warn");
  }
  else if (d.menu) setMenu(target.getAttribute("aria-expanded") === "true" ? "" : d.menu);
  else if (d.command) {
    const field = body.querySelector("[data-compose]");
    if (d.command.startsWith("@")) field.value = d.command + " ";
    else announce(d.command + " selected in preview.");
    setMenu("");
    field.focus();
  }
  else if ("composeSend" in d) {
    const field = body.querySelector("[data-compose]");
    if (field.value.trim()) {
      field.value = "";
      setMenu("");
      announce("Reply recorded in preview.");
    }
  }
  else if (d.stop) updateRun(target,"Stopped");
  else if (d.start) updateRun(target,"Working");
  else if (d.switchDecision) switchDecision(d.switchDecision);
  else if ("approveFile" in d) {
    resolveDecision(target,"Approved · File change queued.");
    body.querySelector("[data-file-receipt]").hidden = false;
  }
  else if ("applyFile" in d) {
    body.querySelector("[data-file-receipt]").innerHTML = status("Applied · plan.md revision 4","ok") + jump("artifacts","Open result");
    announce("File change applied in preview.");
  }
  else if (d.decisionAnswer) resolveDecision(target,d.decisionAnswer);
  else if ("submitAnswer" in d) {
    const answer = body.querySelector("[data-answer]");
    if (answer.value.trim()) resolveDecision(target,"Answer recorded in preview.");
    else answer.focus();
  }
  else if ("browserResume" in d) {
    const state = body.querySelector("#browser-state");
    target.disabled = true;
    target.textContent = "Starting…";
    state.innerHTML = status("Starting");
    setTimeout(() => {
      target.hidden = true;
      state.innerHTML = status("Live preview","ok");
      body.querySelector("#browser-frame .kicker").textContent = "Browser preview";
      announce("Browser resumed in preview.");
    }, 420);
  }
  else if ("slackApprove" in d) {
    resolveDecision(target,"Approval recorded in preview.");
    body.querySelector("#slack-receipt").hidden = false;
  }
  else if (d.switchView) {
    for (const panel of body.querySelectorAll("[data-view-panel]")) panel.hidden = panel.dataset.viewPanel !== d.switchView;
  }
  else if (d.connector) {
    document.querySelector("#connector-title").textContent = d.connector;
    document.querySelector("[data-connection-copy]").textContent = "Review " + d.connector + " access and connection status.";
    document.querySelector("#connector").showModal();
  }
});
body.addEventListener("input", (event) => {
  if (event.target.matches("[data-local-search]")) {
    const query = event.target.value.trim().toLowerCase();
    for (const result of body.querySelectorAll("[data-search-results] a")) {
      result.hidden = !result.textContent.toLowerCase().includes(query);
    }
  }
  if (!event.target.matches("[data-compose]")) return;
  setMenu(event.target.value.startsWith("/") ? "slash" : /(?:^|\s)@\w*$/.test(event.target.value) ? "mention" : "");
});

if (scene === "composer") {
  body.querySelector("[data-compose]").value = "/";
  setMenu("slash");
}
body.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && body.querySelector("[data-pop]:not([hidden])")) {
    event.preventDefault();
    setMenu("");
    body.querySelector("[data-compose]")?.focus();
  }
  const tab = event.target.closest("[data-tab]");
  if (!tab || !["ArrowLeft","ArrowRight","Home","End"].includes(event.key)) return;
  const list = [...tab.closest('[role="tablist"]').querySelectorAll("[data-tab]")];
  const index = list.indexOf(tab);
  const next = event.key === "Home" ? list[0] : event.key === "End" ? list.at(-1) :
    list[(index + (event.key === "ArrowRight" ? 1 : -1) + list.length) % list.length];
  event.preventDefault();
  chooseTab(next);
  next.focus();
});
