// Click a column header to sort by it, again to reverse. "name" is the order the server sent; other
// columns sort by the number in the cells' data-<column>. Rows stay in their tbody and grouped by
// data-sort-group, and rows without a value go last. The choice is remembered per table name.
const sortKey = table => `sort:${table.dataset.table}`;

function readSort(table) {
  try {
    const sort = JSON.parse(localStorage.getItem(sortKey(table)));
    if ([1, -1].includes(sort?.dir) && [...table.querySelectorAll("[data-sort]")].some(b => b.dataset.sort === sort.key)) return sort;
  } catch { /* storage unavailable */ }
  return { key: "name", dir: 1 };
}

function sortValue(row, key) {
  const cell = row.querySelector(`[data-${key}]`);
  return cell ? Number(cell.dataset[key]) : null;
}

function sortTable(table, sort) {
  table.querySelectorAll("th .sort").forEach((button) => {
    button.parentElement.dataset.sorted = button.dataset.sort === sort.key ? (sort.dir > 0 ? "asc" : "desc") : "";
  });

  for (const tbody of table.tBodies) sortRows(tbody, sort);

  // Cells with data-lazy load their values once visible; sorting by a value needs all of them.
  if (sort.key !== "name") table.querySelectorAll("td[data-lazy]").forEach((cell) => htmx.trigger(cell, "load-lazy"));
}

function sortRows(tbody, sort) {
  const rows = [...tbody.rows].filter((row) => !row.classList.contains("fixed-row"));
  rows.forEach((row, i) => { row.dataset.pos ??= i; });

  rows.sort((a, b) => {
    const group = (a.dataset.sortGroup || 0) - (b.dataset.sortGroup || 0);
    if (group) return group;
    if (sort.key !== "name") {
      const va = sortValue(a, sort.key);
      const vb = sortValue(b, sort.key);
      if (va === null || vb === null) {
        if (va !== vb) return va === null ? 1 : -1;
      } else if (va !== vb) {
        return (va - vb) * sort.dir;
      }
    }
    return (a.dataset.pos - b.dataset.pos) * (sort.key === "name" ? sort.dir : 1);
  });
  tbody.append(...rows);
}

const sorts = new WeakMap();
const queued = new WeakSet();

export function initializeSort(table) {
  const sort = readSort(table);
  sorts.set(table, sort);
  if (sort.key !== "name" || sort.dir !== 1 || table.querySelector("tr[data-pos]")) sortTable(table, sort);
}

document.addEventListener("click", e => {
  const button = e.target.closest("table[data-table] th .sort");
  if (!button) return;
  const table = button.closest("table");
  const old = sorts.get(table) || readSort(table);
  const key = button.dataset.sort;
  const sort = { key, dir: old.key === key ? -old.dir : 1 };
  sorts.set(table, sort);
  try { localStorage.setItem(sortKey(table), JSON.stringify(sort)); } catch { /* storage unavailable */ }
  sortTable(table, sort);
});

// outerHTML detaches the old cell. Resolve the table from the new element.
document.addEventListener("htmx:afterSwap", e => {
  if (!e.detail.target?.matches?.("td[data-lazy]")) return;
  const table = e.target.closest("table[data-table]");
  if (!table || !sorts.has(table) || sorts.get(table).key === "name" || queued.has(table)) return;
  queued.add(table);
  requestAnimationFrame(() => {
    queued.delete(table);
    if (table.isConnected) sortTable(table, sorts.get(table));
  });
});
