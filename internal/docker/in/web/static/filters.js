import { updateSelection } from "/static/selection.js";

// Match only resource fields. A filtered group must never offer actions on hidden rows.
function filter(bar) {
  const table = document.getElementById(bar.dataset.filters);
  const query = bar.querySelector("[data-resource-search]").value.trim().toLowerCase();
  const state = bar.querySelector("[data-state-filter]")?.value;
  let total = 0, visible = 0;

  for (const body of table.tBodies) {
    const rows = [...body.rows].filter(row => !row.classList.contains("fixed-row"));
    if (!rows.length) continue;
    const label = body.querySelector(".group-label")?.textContent || "";
    let matches = 0;
    for (const row of rows) {
      const fields = [...row.querySelectorAll(".name, .port, [data-state]")].map(cell => cell.textContent);
      const text = [label, ...fields].join(" ").toLowerCase();
      row.hidden = !text.includes(query) || (!!state && row.querySelector("[data-state]").dataset.state !== state);
      const box = row.querySelector("[data-select]");
      if (row.hidden && box) box.checked = false;
      if (!row.hidden) matches++;
    }
    body.hidden = matches === 0;
    const actions = body.querySelector(".group-actions");
    if (actions) actions.hidden = matches !== rows.length;
    total += rows.length;
    visible += matches;
  }
  table.querySelector("[data-no-match]").hidden = visible > 0 || !total;
  const count = bar.querySelector(".resource-count");
  count.dataset.summary ??= count.textContent;
  count.textContent = query || state ? `${visible} of ${total} shown` : count.dataset.summary;
  updateSelection(table);
}

document.addEventListener("input", e => {
  const bar = e.target.closest("[data-filters]");
  if (bar) filter(bar);
});
document.addEventListener("htmx:historyRestore", () => document.querySelectorAll("[data-filters]").forEach(filter));

// Keep filters when a refresh or action replaces the same resource list.
document.addEventListener("htmx:beforeSwap", e => {
  const bar = e.detail.target.querySelector("[data-filters]");
  if (!bar || !e.detail.shouldSwap) return;
  const table = document.getElementById(bar.dataset.filters);
  e.detail.requestConfig.filters = {
    table: table.dataset.table,
    query: bar.querySelector("[data-resource-search]").value,
    state: bar.querySelector("[data-state-filter]")?.value
  };
});

document.addEventListener("htmx:afterSwap", e => {
  const saved = e.detail.requestConfig?.filters;
  if (!saved) return;
  const bar = e.detail.target.querySelector("[data-filters]");
  if (!bar || document.getElementById(bar.dataset.filters).dataset.table !== saved.table) return;
  bar.querySelector("[data-resource-search]").value = saved.query;
  if (saved.state) bar.querySelector("[data-state-filter]").value = saved.state;
  filter(bar);
});
