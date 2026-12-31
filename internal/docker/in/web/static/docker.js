import "./filters.js";

// The Mac's figures are dimmed while the server does not answer, since they are old then.
document.addEventListener("htmx:afterRequest", (e) => {
  if (e.detail.elt.matches(".mac")) e.detail.elt.classList.toggle("outdated", !e.detail.successful);
});

const cleanupForm = () => document.getElementById("cleanup");

function formatSize(bytes) { // as ui.Size
  if (bytes < 1024) return `${bytes} B`;
  let i = -1;
  do { bytes /= 1024; i++; } while (bytes >= 1024 && i < 5);
  return `${bytes.toFixed(1)} ${"KMGTPE"[i]}iB`;
}

function updateCleanup() {
  const form = cleanupForm();
  if (!form) return;

  form.querySelectorAll(".cleanup-group").forEach((group) => {
    const all = group.querySelector(".group-all");
    if (!all) return;
    const items = [...group.querySelectorAll(".cleanup-item")];
    const ticked = items.filter((item) => item.checked).length;
    all.checked = ticked === items.length;
    all.indeterminate = ticked > 0 && ticked < items.length;
  });

  const ticked = [...form.querySelectorAll(".cleanup-item:checked")];
  const size = formatSize(ticked.reduce((sum, item) => sum + Number(item.dataset.bytes), 0));
  const cache = ticked.some((item) => item.name === "cache");
  const items = ticked.length - (cache ? 1 : 0);
  const volumes = ticked.filter((item) => item.name === "volume").length;
  // The n-th volume of the list carries the text to type for n volumes, as the server expects it.
  const toType = form.querySelectorAll("[data-to-type]")[volumes - 1]?.dataset.toType;
  const parts = [];
  if (items) parts.push(items === 1 ? "1 item" : `${items} items`);
  if (cache) parts.push("the build cache");
  const what = parts.join(" and ");

  form.querySelector(".selection-bar").hidden = !what;
  form.querySelector(".selection-count").textContent = `${ticked.length} selected · ≈ ${size}`;
  form.querySelector("button[type=submit]").disabled = !what;
  form.setAttribute("hx-confirm", `Remove ${what}?`);
  form.dataset.confirmDetail = `Frees about ${size}. This cannot be undone.`;
  if (toType) form.dataset.confirmName = toType;
  else delete form.dataset.confirmName;
}

document.addEventListener("click", e => {
  const form = cleanupForm();
  if (!form?.contains(e.target)) return;
  const toggle = e.target.closest(".cleanup-toggle");
  if (toggle) {
    const collapse = toggle.getAttribute("aria-expanded") === "true";
    toggle.setAttribute("aria-expanded", String(!collapse));
    // Collapsing a category keeps its selection, including typed volume confirmation.
    toggle.closest("tbody").querySelectorAll("tr:not(.group-row)").forEach(row => row.hidden = collapse);
  }
  if (e.target.closest("[data-clear-selection]")) {
    form.querySelectorAll(".cleanup-item").forEach(item => item.checked = false);
    updateCleanup();
  }
});

document.addEventListener("change", (e) => {
  if (!cleanupForm()?.contains(e.target)) return;
  if (e.target.matches(".group-all")) {
    e.target.closest(".cleanup-group").querySelectorAll(".cleanup-item").forEach((item) => { item.checked = e.target.checked; });
  }
  updateCleanup();
});

document.addEventListener("htmx:afterSettle", updateCleanup);
document.addEventListener("htmx:historyRestore", updateCleanup);
document.addEventListener("DOMContentLoaded", updateCleanup);
