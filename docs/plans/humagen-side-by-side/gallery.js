import {scenes} from "./scenes.js";

const byId = id => document.getElementById(id);
const source = new URL(location.href);
const state = {
  scene: scenes.find(entry => entry.id === source.searchParams.get("scene")) || scenes[0],
  theme: source.searchParams.get("theme") === "light" ? "light" : "dark",
  view: source.searchParams.get("view") === "phone" ? "phone" : source.searchParams.get("view") === "desktop" ? "desktop" :
    matchMedia("(max-width:610px)").matches ? "phone" : "desktop",
  route: source.searchParams.get("route") || "",
};
const archive = await fetch("archive.json").then(response => response.json());
const archiveResponse = await fetch("all/available.json").catch(() => null);
const expanded = archiveResponse?.ok && archiveResponse.headers.get("content-type")?.includes("json");
const dimensions = { desktop: [1280,800], phone: [390,844] };

function option(value, label) {
  const element = document.createElement("option");
  element.value = value;
  element.textContent = label;
  return element;
}
function setScene(next, route = "") {
  state.scene = next;
  state.route = route;
  render();
}
function initNav() {
  const groups = new Map();
  for (const scene of scenes) {
    if (!groups.has(scene.group)) {
      const section = document.createElement("section");
      const title = document.createElement("h2");
      title.textContent = scene.group;
      section.append(title);
      byId("scenes").append(section);
      groups.set(scene.group,section);
    }
    const link = document.createElement("a");
    link.href = "?scene="+scene.id;
    link.textContent = scene.title;
    link.dataset.scene = scene.id;
    link.addEventListener("click", event => {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      setScene(scene);
    });
    groups.get(scene.group).append(link);
    byId("area").append(option(scene.id,scene.title));
  }
  byId("area").addEventListener("change", event => setScene(scenes.find(scene=>scene.id===event.target.value)));
  byId("route").addEventListener("change", event => {
    state.route = event.target.value;
    render();
  });
  for (const control of document.querySelectorAll(".segment button")) {
    control.addEventListener("click", () => {
      if (control.dataset.theme) state.theme = control.dataset.theme;
      else state.view = control.dataset.view;
      render();
    });
  }
  byId("reset").addEventListener("click", renderProposal);
}
function sizeFrames() {
  const [width,height] = dimensions[state.view];
  for (const stage of document.querySelectorAll(".stage")) {
    const zoom = Math.min(1,stage.clientWidth / width);
    stage.style.height = `${height * zoom}px`;
    stage.style.setProperty("--zoom", zoom);
    const image = stage.querySelector("img");
    if (image) image.style.width = `${width * zoom}px`;
  }
}
function renderProposal() {
  const params = new URLSearchParams({scene:state.scene.id,theme:state.theme,view:state.route});
  const url = "proposal.html?" + params;
  byId("proposal").src = url;
  byId("proposal-link").href = url;
}
function render() {
  const {scene,theme,view} = state;
  const label = `${theme === "dark" ? "Dark" : "Light"}, ${view}`;
  byId("title").textContent = scene.title;
  byId("summary").textContent = scene.text;
  byId("try").textContent = scene.try;
  byId("area").value = scene.id;
  for (const link of document.querySelectorAll("[data-scene]")) {
    if (link.dataset.scene === scene.id) link.setAttribute("aria-current","page");
    else link.removeAttribute("aria-current");
  }
  for (const control of document.querySelectorAll(".segment button")) {
    control.setAttribute("aria-pressed",String(control.dataset.theme === theme || control.dataset.view === view));
  }
  const archived = archive.filter(entry=>entry.scene===scene.id);
  const available = expanded ? archived : archived.filter(entry=>entry.local);
  if (!available.some(entry=>entry.id===state.route)) state.route = available[0]?.id || "";
  const selected = available.find(entry=>entry.id===state.route);
  const [width,height] = dimensions[view];
  byId("capture").src = selected?.path
    ? (selected.local ? "baseline/" : `all/${theme}-${width}/`) + selected.path.replace("{theme}",theme).replace("{width}",width)
    : `baseline/${scene.id}-${theme}-${width}.webp`;
  byId("capture").alt = `${selected?.label || scene.title}, current screen. ${label}.`;
  byId("image-link").href = byId("capture").src;
  byId("proposal").width = width;
  byId("proposal").height = height;
  byId("route").replaceChildren(...available.map(entry=>option(entry.id,entry.label)));
  byId("route").value = state.route;
  byId("route-control").hidden = available.length < 2;
  byId("capture-note").textContent = scene.id === "slack" ? "Local Slack fixture. The renderer uses a light background in both themes." :
    scene.id === "site" ? "Local public website build." : `${selected?.label || dimensions[view].join(" × ")} · Audit capture`;
  byId("count").textContent = `${scenes.length} proposals · ${archive.filter(entry=>entry.audited).length} audited console views indexed`;
  const query = new URLSearchParams({scene:scene.id,view,theme});
  if (state.route) query.set("route",state.route);
  history.replaceState(null,"","?"+query.toString());
  sizeFrames();
  renderProposal();
}

initNav();
new ResizeObserver(sizeFrames).observe(document.querySelector(".comparison"));
render();
