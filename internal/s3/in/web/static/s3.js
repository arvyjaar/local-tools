import "./uploads.js";
import { base, currentPrefix } from "./location.js";

// --- Folder tree sidebar ---

const treeURL = (params) => `${base}/tree?` + new URLSearchParams(params);

// Narrow screens collapse the tree behind the "Folders" button; opening a folder closes it again.
function setTreeOpen(open) {
  document.querySelector(".sidebar")?.classList.toggle("tree-open", open);
  document.querySelector(".tree-toggle")?.setAttribute("aria-expanded", String(open));
}
document.addEventListener("click", (e) => {
  if (e.target.closest(".tree-toggle")) setTreeOpen(!document.querySelector(".sidebar").classList.contains("tree-open"));
});

// Highlight the folder shown in #content and expand the tree down to it. If the sidebar has not
// loaded that folder yet (navigation from the listing or the back button), reload the tree
// expanded to it; the server marks it current.
function syncTree() {
  if (!document.getElementById("tree")) return;
  const prefix = currentPrefix();
  document.querySelectorAll("#tree .current").forEach((el) => el.classList.remove("current"));

  if (prefix === "") {
    document.querySelector("#tree .tree-root")?.classList.add("current");
    return;
  }

  const node = document.querySelector(`#tree details[data-prefix="${CSS.escape(prefix)}"]`);
  if (!node) {
    htmx.ajax("GET", treeURL({ open: prefix }), { target: "#tree-nodes", swap: "outerHTML" });
    return;
  }

  node.querySelector(":scope > summary").classList.add("current");
  node.open = true; // also lazy-loads its subfolders
  for (let d = node.parentElement.closest("details"); d; d = d.parentElement.closest("details")) d.open = true;
  node.scrollIntoView({ block: "nearest" });
}

document.addEventListener("htmx:afterSettle", (e) => {
  if (e.detail.target?.id !== "content") return;
  syncTree();
  setTreeOpen(false);
});
document.addEventListener("htmx:historyRestore", syncTree);

// Sent by the server (HX-Trigger) after a folder is created or deleted: reload that folder's
// children in the sidebar if they are loaded. Unloaded ones fetch fresh data when first opened.
document.addEventListener("folders-changed", (e) => {
  const list = document.querySelector(`#tree ul[data-children-of="${CSS.escape(e.detail.prefix)}"][data-loaded]`);
  if (list) htmx.ajax("GET", treeURL({ prefix: e.detail.prefix }), { target: list, swap: "outerHTML" });
});
