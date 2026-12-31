// The rail is always available. Remember each tool's panel separately.
const storageKey = () => "sidebar:" + document.querySelector(".sections a.current")?.pathname;

function setCollapsed(collapsed) {
  document.documentElement.toggleAttribute("data-sidebar-collapsed", collapsed);
  const control = document.querySelector(".sidebar-toggle");
  control.setAttribute("aria-expanded", String(!collapsed));
  control.title = collapsed ? "Show sidebar" : "Hide sidebar";
}

function restoreNavigation() {
  let collapsed = false;
  try { collapsed = localStorage.getItem(storageKey()) === "collapsed"; } catch { /* private browsing */ }
  setCollapsed(collapsed);
  // Scroll the tool list only. Leave restored page and folder scroll positions alone.
  const list = document.querySelector(".sections");
  const current = list.querySelector(".current");
  if (current) {
    const item = current.getBoundingClientRect();
    const bounds = list.getBoundingClientRect();
    list.scrollBy(item.x - bounds.x + (item.width - bounds.width) / 2,
      item.y - bounds.y + (item.height - bounds.height) / 2);
  }
}

document.addEventListener("click", event => {
  const button = event.target.closest(".sidebar-toggle");
  if (!button) return;
  const collapsed = button.getAttribute("aria-expanded") === "true";
  setCollapsed(collapsed);
  try { localStorage.setItem(storageKey(), collapsed ? "collapsed" : "open"); } catch { /* private browsing */ }
});
document.addEventListener("htmx:historyRestore", restoreNavigation);
restoreNavigation();
