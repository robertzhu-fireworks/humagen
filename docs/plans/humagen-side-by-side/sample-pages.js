export function workPages(h){
  const {actions,button,compose,control,dialog,feedback,heading,input,jump,list,pane,pill,row,section,select,shell,status,tabs,textCard,variant}=h;
  return {
    home:()=>variant === "not-found"
      ? shell("","Unavailable page",pane(heading("Page unavailable","The page may have moved or you may need access.")+jump("home","Back to new session"),true))
      : shell("New","New session",pane(`<div class="stack center">
      <h1>What should we work on?</h1><p class="faint">Start in a project or open a new session.</p></div>
      <div class="stack">${compose("Message Humagen")}
      ${actions(button("Launch project ▾",'data-dialog="choose-project"'),button("Review environment ▾",'data-dialog="choose-env"'))}</div>
      ${dialog("choose-project","Choose project",control("Project",select("Launch","Workspace","Empty project")),"Use project","Project selected.")}
      ${dialog("choose-env","Choose environment",control("Environment",select("Review environment","Platform default")),"Use environment","Environment selected.")}${feedback}`,true)),
    project:()=>{
      if(variant.includes("project-list")) return shell("Projects","Projects",pane(heading("Projects","Open a project to find its threads, actions, and files.",button("New project",'data-dialog="new-project"',"primary"))+
        list(row("Launch","2 action items · last active today",jump("project","Open")),row("Release planning","1 action item · yesterday",pill("Project"))) + feedback +
        dialog("new-project","New project",control("Name",input("",'placeholder="Project name"')),"Create project","Project created in preview.")));
      const empty=variant.includes("project-empty")||variant.includes("workspace-project");
      const main=empty ? textCard(`<h2>Start this project</h2><p class="sub">Create a session to collect its threads and action items here.</p>${actions(jump("home","Start a session"))}`) :
        section("Action items",list(row("Verify the release checklist","Source · Launch retro and checklist",button("Assign",'data-dialog="assign"',"primary")),
          row("Confirm banner copy","Forge · GitHub issue #409",status("In progress")),row("Read the last three launch retros","Scout · Launch retro and checklist",status("Done","ok"))));
      return shell("Projects","Projects / Launch",pane(heading(empty?"New project":"Launch","",jump("home","New session"))+main+
        section("Threads",list(row("Launch retro and checklist","Launch Editor · today",jump("approval","Open")),row("November contingency","Fork · yesterday",pill("Fork"))))+
        feedback+dialog("assign","Assign release checklist",control("Project agent",select("Pulse","Scout","Forge"))+
          '<p class="sub">Pulse will receive the action item and its source thread.</p>',"Assign","Assigned to Pulse.")+
        (variant.includes("project-fork")?textCard(`<h2>Fork project</h2><p class="sub">The fork links back to Launch. Review which files, threads, and tasks to include.</p>`):"")));
    },
    sessions:()=>{
      const waiting = list(row("Launch retro and checklist","Launch · Apply the change to plan.md",jump("approval","Review decision")));
      const active = list(row("Release prep","Launch · 2 agents working",jump("runs","Open")));
      return shell("Sessions","Sessions",pane(heading("Sessions","Find the decision, run, or result you need.",jump("home","New session")) +
        tabs(["All","Needs input","Working","Done"],[waiting+active+list(row("October review","Launch · completed yesterday",status("Done","ok"))),
          waiting,active,list(row("October review","Launch · completed yesterday",status("Done","ok")))],variant.includes("waiting")?1:0)));
    },
    alerts:()=>{
      const watching = list(row("Any run fails","Run failed · Workspace",status("Watching","ok")+button("Pause",'data-toast="Watch paused in preview."')+button("Delete",'data-dialog="delete-watch"',"danger")));
      const inbox = list(row("Launch plan needs approval","Launch Editor · Launch",jump("approval","Review")),
        row("Release checklist connection expired","Pulse · Launch · Today",button("Acknowledge",'data-toast="Alert acknowledged in preview."')));
      return shell("Alerts","Alerts",pane(heading("Alerts","") +
        tabs(["Alerts","Watching"],[inbox,watching],variant.includes("watching")||variant.includes("rules")?1:0)+ feedback +
        dialog("delete-watch","Delete “Any run fails”?",'<p class="sub">The workspace rule will stop watching for run failures.</p>',"Delete watch","Watch removed in preview.",true)));
    },
    automation:()=>shell("Automations","Automations",pane(heading("Automations","",button("New automation",'data-dialog="new-automation"',"primary")) +
      list(row("Launch checklist reminder","Pulse · weekdays at 9 AM · #launch",status("Tomorrow","ok")),
        row("Weekly release recap","Launch Editor · Friday at 4 PM · Launch project",status("Paused")))+feedback +
      dialog("new-automation","New automation",control("Name",input("",'placeholder="Automation name"'))+
        control("Trigger",select("Every weekday","Every Friday","Run failed"))+control("Destination",select("Launch project","#launch")),"Create automation","Automation created in preview."))),
  };
}

export function libraryPages(h){
  const {actions,button,control,dialog,feedback,heading,input,jump,list,pane,pill,row,section,select,shell,status,tabs,textCard,variant}=h;
  return {
    agents:()=>{
      const roster = list(row("Launch Editor","Plans the release and verifies the result",status("Available","ok")+jump("agent","Settings")),
        row("Scout","Finds source evidence",status("Available","ok")),row("Pulse","Checks open action items",status("Available","ok")));
      const store = list(row("Humagen Writer","Drafts editable documents",button("View package",'data-dialog="package"')),
        row("Review team","Reviews pull requests with specialist agents",button("View package",'data-dialog="package"')));
      return shell("Agents","Agents",pane(heading("Agents","",button("New agent",'data-dialog="new-agent"',"primary")) +
        tabs(["Agents","Store","Network"],[roster,store,list(row("Launch Editor → Scout","Delegation · Launch retro and checklist",jump("people","Open session")))],
          variant.includes("store")||variant.includes("package")?1:variant.includes("network")||variant.includes("handoff")?2:0) + feedback +
        dialog("new-agent","New agent",control("Name",input("",'placeholder="Agent name"'))+control("What should it do?",'<textarea rows="3" placeholder="Describe the task"></textarea>'),"Create agent","Agent created in preview.")+
        dialog("package","Agent package",'<p>Review the included agents and the tools they request before enabling a package.</p>',"Done","Package reviewed.")));
    },
    agent:()=>{
      const form = h.textCard(control("Provider",select("Anthropic","OpenAI","Local provider"))+control("Model",select("Claude Sonnet","Workspace default"))+
        actions(button("Save",'data-toast="Model preference saved in preview."',"primary")));
      const access = list(row("Who can use this agent","Launch project members",pill("Project")),row("Can call Scout and Pulse","Delegation allowed by workspace policy",pill("Allowed")));
      const operationTabs = /(evals|review|queue|revisions|alerts|slack)/.test(variant);
      const operation = list(row("Revision 4","Developer · current",status("Active","ok")),row("Pull request reviews","Launch project · no active review",pill("Review")));
      return shell("Agents","Agents / Launch Helper",pane(heading("Launch Helper","Agent settings · Revision 4") +
        tabs(["Models","Instructions","Access","Operations"],[form,textCard(control("Prompt",'<textarea rows="7">Review the Launch project. Cite sources for findings and ask before changing shared files.</textarea>')+
          button("Save prompt",'data-toast="Prompt saved in preview."',"primary")),access,operation],
          operationTabs?3:variant.includes("access")?2:variant.includes("prompt")||variant.includes("context")?1:0) + feedback));
    },
    artifacts:()=>{
      const missing = textCard(`<h2>Artifact unavailable</h2><p class="sub">This file may have moved or you may need access.</p>${actions(button("Back to artifacts",'data-switch-view="artifacts"'))}`);
      const formats = actions(button("+ Document",'data-toast="Document starter · ODT"'),button("+ Sheet",'data-toast="Sheet starter · ODS"'),button("+ Slides",'data-toast="Slides starter · ODP"'));
      const artifacts = formats + list(row("Launch plan.odt","Launch · revision 3 · Document",button("Open",'data-dialog="artifact"')),
        row("Release dependencies.ods","Launch · revision 2 · Sheet",pill("ODS")),
        row("Launch briefing.odp","Launch · revision 1 · Slides",pill("ODP")),
        row("Earlier launch plan","Example of an unavailable artifact",button("Open",'data-switch-view="missing"')));
      return shell("Artifacts","Library / Artifacts",pane(heading("Artifacts","")+
        `<div data-view-panel="artifacts" ${variant.includes("missing")?"hidden":""}>${artifacts}</div><div data-view-panel="missing" ${variant.includes("missing")?"":"hidden"}>${missing}</div>`+feedback+
        dialog("artifact","Launch plan.odt",'<p class="sub">Launch · Revision 3 · Published by Launch Editor</p><pre class="code"># Launch plan\nConfirm the owner before announcement.</pre>',"Done","Artifact preview closed.")));
    },
    knowledge:()=>{
      if (variant.includes("graph")) {
        return shell("Agents","Library / Knowledge graph",pane(heading("Knowledge graph","Launch project · Relationships by source")+
          list(row("Launch plan → Release checklist","Plan cites two checklist entries",pill("File reference")),
            row("Launch Editor → Scout","Delegation from the current session",pill("Agent call")),
            row("Launch project → Launch retros","Source attached to the project",pill("Project source")))));
      }
      const sources = list(row("Launch retros","Project · launch-retros.md · checked today",pill("Project")),row("Release checklist","GitHub connection · checked yesterday",pill("Connected")));
      return shell("Agents","Library",pane(heading("Knowledge and skills","") +
        tabs(["Sources","Skills","Memory"],[sources,list(row("Review a release","Workspace skill · version 2",pill("Enabled")),row("Summarize a retrospective","Launch project skill",pill("Project"))),
          list(row("Publish socials after assets clear","Launch project · proposed by Scout",pill("Review")),row("Prefer neutral review summaries","Personal memory · saved yesterday",pill("Personal")))],
          variant.includes("skills")?1:variant.includes("memory")?2:0)));
    },
  };
}

export function settingsPages(h){
  const {actions,button,control,dialog,feedback,heading,input,list,pane,pill,row,section,select,shell,status,tabs,textCard,variant}=h;
  const settings = (label, content) => shell("","Settings / "+label,pane(content));
  const rule = (label,detail,current) => row(label,detail,
    `<select class="rule-choice" aria-label="${label}">${[...new Set([current,"Inherit","Ask first","Block"])].map(value=>`<option>${value}</option>`).join("")}</select>`);
  return {
    workspace:()=>{
      const assignment=(title,detail,options)=>`<details><summary>${row(title,detail,pill(options[0])+'<span class="arrow" aria-hidden="true"></span>')}</summary>
        <div class="detail stack">${control("Assigned agent",select(...options))}${control("Required capability",select("Workspace-approved tools","Read-only tools","Project tools"))}
        ${actions(button("Save assignment",'data-toast="Assignment saved in preview."',"primary"))}</div></details>`;
      return settings("Workspace",heading("Agent assignments","Set who coordinates work and handles workspace automations.")+
        section("Platform roles",list(assignment("Coordinator","Runs sessions and delegates work",["Humagen","Launch Editor"]),assignment("Approval","Evaluates policy escalations",["Approver","Launch Editor"])))+
        section("Automations",list(assignment("Session naming","Names the session after its first turn",["No agent","Humagen"]),
          assignment("Memory","Proposes useful notes after a turn",["No agent","Scout"]),assignment("Alert triage","Suggests a cause and next action",["Use rules","Pulse"])))+feedback);
    },
    controls:()=>variant.includes("policies")?settings("Action policies",heading("Action policy","Inherited permissions and approval rules for this scope.")+
      control("Scope",select(...new Set([variant.replace("-policies","").replace(/^./,c=>c.toUpperCase()),"Workspace","Project","Agent","Personal"])))+
      list(rule("Read project files","Inherited from Workspace · Allowed","Inherit"),rule("Write shared files","Applies to Launch","Ask first"),
        rule("Post to Slack","Requires destination and draft review","Ask first"))+
      actions(button("Save policy",'data-toast="Policy changes saved in preview."',"primary"))+feedback):
      settings("Agent controls",heading("Workspace controls","")+
      section("Run state",textCard(`<div class="tray-header"><div><h3>New agent work</h3><p class="sub">Running work can finish and keeps its recorded outcome.</p></div><span id="pause-state">${status("Accepting work","ok")}</span></div>
        ${actions(button("Pause all agents",'data-dialog="pause"',"danger"))}`))+
      section("Reminders",textCard(control("Unanswered questions (minutes)",input("240",'type="number" min="0"'))+
        control("Blocked work (minutes)",input("120",'type="number" min="0"'))+
        actions(button("Save reminders",'data-toast="Reminder settings saved in preview."',"primary"))))+
      feedback+dialog("pause","Pause all agents?",'<p>Agents will stop accepting new work across this workspace. Active work will finish.</p>',"Pause new work","Workspace paused.",true)),
    personal:()=>{
      const profile = list(row("Signed in as","Developer",pill("Workspace admin")),row("Workspace","Humagen",pill("Access")),row("Permissions","Manage agents, projects, and settings",pill("Details")));
      const voice = textCard(`<h2>Duplex voice</h2><p class="sub">Enable a live two-way voice conversation from the composer.</p>${actions(button("Enable duplex voice",'data-toast="Duplex voice enabled in preview."',"primary"))}`);
      return settings("Personal",heading("Personal settings","")+
        tabs(["Profile","Appearance","Notifications","Voice"],[profile,list(row("Theme","Use the device setting",pill("System"))),
          list(row("Quiet hours","Weekdays · 6 PM to 8 AM",pill("On"))),voice],
          variant.includes("voice")?3:variant.includes("notifications")?2:variant.includes("appearance")?1:0)+feedback);
    },
    environments:()=>settings("Environments",heading("Environments","",button("+ New environment",'data-dialog="new-env"',"primary"))+
      tabs(["Environments","Credential vault"],[
        list(row("Platform default","python:3.13-alpine · Managed by workspace",status("Ready","ok")),
          row("Review environment","Revision 3 · Pinned image · starts on demand",status("Ready","ok")+button("Manage",'data-dialog="new-env"')),
          row("Host filesystem","Mounts require a platform binding",pill("No mount"))),
        list(row("GitHub access","Workspace vault · Review environment",pill("Reference")),row("Package registry","Workspace vault · build only",pill("Reference")))
      ])+feedback+dialog("new-env","New environment",control("Name",input("",'placeholder="Review environment"'))+
        control("Base image",input("python:3.13-alpine"))+
        control("Setup script",'<textarea rows="3" placeholder="Install dependencies when building the image"></textarea>')+
        control("Credential scope",select("Build only","Session runtime","None")),"Create environment","Environment configuration saved in preview.")),
    integrations:()=>{
      if (variant === "providers" || variant === "routing-alias") {
        return settings("Model providers",heading("Model providers","Select models on each agent. Manage provider access here.") +
          section("Configured",list(row("Anthropic","Workspace access · 2 agents",status("Connected","ok")+button("Manage",'data-dialog="provider"'))))+
          section("Available",list(row("OpenAI","Workspace provider",button("Set up",'data-dialog="provider"')),row("Local provider","Workspace endpoint",button("Set up",'data-dialog="provider"'))))+
          feedback+dialog("provider","Model provider",control("Credential",select("Use a workspace credential","Add a reference")),"Done","Provider reviewed."));
      }
      const entries = [["Slack","Messages and approvals","Sandbox connected","ok"],["GitHub","Repositories and review delivery","Connected","ok"],
        ["Notion","Pages and workspace notes","Available",""],["Linear","Issues and projects","Available",""],["Granola","Meeting notes and transcripts","Available",""],["Atlassian","Jira and Confluence","Available",""]];
      const all = list(...entries.map(([name,detail,value,tone])=>row(name,detail,status(value,tone)+button(tone?"Manage":"Set up",`data-connector="${name}"`))));
      return settings("Integrations",heading("Apps and plugins","") + tabs(["Apps","Work tools"],[all,
        list(...entries.slice(2).map(([name,detail])=>row(name,detail,button("Set up",`data-connector="${name}"`))))],
        /(plugin|tools|legacy)/.test(variant)?1:0)+feedback+
        dialog("connector","Manage integration",'<p class="sub" data-connection-copy></p>'+control("Access scope",select("Workspace","Launch project")),"Done","Connection details reviewed."));
    },
    operations:()=>{
      const metrics = `<div class="tiles">${["Jobs|24","Succeeded|92%","Time range|7 days"].map(v=>{const [label,count]=v.split("|");return `<div class="card metric"><span class="sub">${label}</span><b>${count}</b></div>`;}).join("")}</div>`;
      const usage = metrics+list(row("Launch Editor","13 runs · 2 awaiting review",pill("Launch")),row("Scout","11 runs · all complete",pill("Launch")));
      const health = list(row("Webhook receiver","GitHub and Slack · last check 1 minute ago",status("Ready","ok")),row("Browser provider","Starts on demand",status("Ready","ok")));
      const audit = list(row("File change approved","Developer · plan.md · 07:58",pill("Approval")),row("Change applied","Launch Editor · Artifact revision 4",pill("Receipt")));
      const deletion = list(row("Old launch draft","Queued · Developer",button("Review",'data-dialog="deletion"')));
      return settings("Operations",heading("Operations","") +
        tabs(["Usage","Health","Audit","Deletion queue"],[usage,health,audit,deletion],
          variant.includes("deletion")?3:variant.includes("audit")?2:variant.includes("health")?1:0)+feedback+
          dialog("deletion","Review deletion","<p>Old launch draft is queued for deletion.</p>","Done","Deletion record reviewed."));
    },
  };
}
