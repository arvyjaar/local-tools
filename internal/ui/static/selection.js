// Each table names its own selection form, including when a search returns no rows.
const anchors = new WeakMap();
const rowBoxes = table => [...table.querySelectorAll("tr:not([hidden]) input[data-select]")];

export function updateSelection(table) {
  const form = document.getElementById(table.dataset.selectionForm);
  if (!form) return;
  const checked = rowBoxes(table).filter((box) => box.checked);
  const n = checked.length;
  const what = n === 1 ? checked[0].dataset.label : `${n} items`;

  form.querySelector(".selection-bar").hidden = n === 0;
  form.querySelector(".selection-count").textContent = `${n} selected`;
  form.setAttribute("hx-confirm", `${form.dataset.confirmAction || "Delete"} ${n === 1 ? `“${what}”` : what}?`);
  if (checked.some((box) => box.hasAttribute("data-protected"))) form.dataset.confirmName = what;
  else delete form.dataset.confirmName;

  const all = table.querySelector(".select-all");
  if (all) {
    all.disabled = rowBoxes(table).length === 0;
    all.checked = n > 0 && n === rowBoxes(table).length;
    all.indeterminate = n > 0 && !all.checked;
  }
}

document.addEventListener("click", (e) => {
  const box = e.target.closest("table[data-table] input[data-select]");
  if (!box) return;
  const table = box.closest("table[data-table]");
  const lastToggled = anchors.get(table);
  const boxes = rowBoxes(table);
  if (e.shiftKey && lastToggled && boxes.includes(lastToggled)) {
    const [from, to] = [boxes.indexOf(lastToggled), boxes.indexOf(box)].sort((a, b) => a - b);
    boxes.slice(from, to + 1).forEach((b) => { b.checked = box.checked; });
  }
  anchors.set(table, box);
});

document.addEventListener("change", (e) => {
  const table = e.target.closest("table[data-table]");
  if (!table) return;
  if (e.target.matches(".select-all")) rowBoxes(table).forEach((box) => { box.checked = e.target.checked; });
  if (e.target.matches("table[data-table] :is(.select-all, input[data-select])")) updateSelection(table);
});

export function clearSelection(table) {
  rowBoxes(table).forEach(box => { box.checked = false; });
  anchors.delete(table);
  updateSelection(table);
}

document.addEventListener("click", e => {
  const form = e.target.closest("[data-clear-selection]")?.closest("form[data-selection]");
  if (!form) return;
  const table = document.querySelector(`table[data-selection-form="${CSS.escape(form.id)}"]`);
  if (table) clearSelection(table);
});
