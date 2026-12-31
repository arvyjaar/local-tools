import { showToast } from "./notifications.js";

import "./navigation.js";
import "./requests.js";
import "./dialogs.js";
import "./lazy.js";
import { initializeSort } from "./sorting.js";
import { updateSelection, clearSelection } from "./selection.js";

function initializeTables(root) {
  root.querySelectorAll("table[data-table]").forEach(table => {
    updateSelection(table);
    initializeSort(table);
  });
}

document.addEventListener("htmx:afterSettle", e => {
  if (e.detail.target?.matches?.("[data-shows-loading]")) initializeTables(e.detail.target);
});
document.addEventListener("htmx:historyRestore", () => initializeTables(document));
document.addEventListener("DOMContentLoaded", () => initializeTables(document));

// --- Copy ---

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
  } catch { // the Clipboard API needs HTTPS (or localhost)
    const area = Object.assign(document.createElement("textarea"), { value: text });
    document.body.append(area);
    area.select();
    document.execCommand("copy");
    area.remove();
  }
}

document.addEventListener("click", async (e) => {
  const button = e.target.closest("[data-copy]");
  if (!button) return;
  await copyText(button.dataset.copy);
  showToast("success", `Copied ${button.dataset.copy}`);
});

// --- Keyboard ---

// "/" focuses the search; Esc in an empty search leaves it, and otherwise clears the selection.
document.addEventListener("keydown", (e) => {
  if (document.querySelector("dialog[open]") || e.ctrlKey || e.metaKey || e.altKey) return;
  const typing = e.target.closest("input:not([type=checkbox]), textarea, select, [contenteditable]");
  if (e.key === "/" && !typing) {
    e.preventDefault();
    document.querySelector("#content .search")?.focus();
  } else if (e.key === "Escape" && e.target.matches(".search") && !e.target.value) {
    e.target.blur();
  } else if (e.key === "Escape" && !typing) {
    const tables = document.querySelectorAll("table[data-table]");
    const table = e.target.closest("table[data-table]") || (tables.length === 1 && tables[0]);
    if (table) clearSelection(table);
  }
});
