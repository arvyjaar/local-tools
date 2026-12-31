async function run() {
  await waitFor(() => !find("[data-lazy]"), "folder totals never arrived");
  find('[data-select][value="a/"]').click();
  check(find(".selection-count").textContent === "1 selected", "selection count");
  find("#selection button[type=submit]").click();
  const dialog = find("#confirm-dialog");
  check(dialog.open && find("#confirm-input").matches(":focus"), "protected confirmation");
  check(find("#confirm-dialog button[value=ok]").disabled, "confirmation must start disabled");
  dialog.close();
  find("[data-clear-selection]").click();
  check(find(".selection-bar").hidden, "clear selection");
  find('[data-sort="size"]').click();
  check(find('[data-sort="size"]').parentElement.dataset.sorted === "asc", "size order");
  const second = find("table").cloneNode(true);
  const form = find("#selection").cloneNode(true);
  form.id = "second";
  second.dataset.table = "second";
  second.dataset.selectionForm = form.id;
  second.querySelectorAll("[data-select]").forEach(box => box.setAttribute("form", form.id));
  document.body.append(second, form);
  second.querySelector(".select-all").click();
  check(form.querySelector(".selection-count").textContent === "4 selected", "second table selection");
  check(!find("#results input:checked"), "selection leaked across tables");
  second.querySelector('[data-sort="size"]').click();
  check(second.querySelector('[data-sort="size"]').parentElement.dataset.sorted === "asc", "independent sort direction");
  form.querySelector("[data-clear-selection]").click();
  check(!second.querySelector(":checked"), "clear second table");
  second.remove();
  form.remove();

  const mutation = document.createElement("button");
  mutation.setAttribute("hx-post", "/change");
  mutation.setAttribute("hx-target", "#content");
  find("#content").append(mutation);
  htmx.process(mutation);
  const completed = [];
  document.addEventListener("htmx:beforeSend", e => {
    if (e.detail.target.id === "content") {
      completed.push(new Promise(resolve => e.detail.xhr.addEventListener("loadend", resolve)));
    }
  });
  mutation.click();
  find('#tree details[data-prefix="a/"] a').click();
  find('#tree details[data-prefix="b/"] a').click();
  check(completed.length === 3, "missing overlapping requests");
  await waitFor(() => find(".crumbs").dataset.prefix === "b/", "folder navigation");
  await fetch("/release", { method: "POST" });
  await Promise.all(completed);
  await new Promise(resolve => setTimeout(resolve, 70));
  check(document.title.includes("b ·"), "page title");
  check(find(".crumbs")?.dataset.prefix === "b/", "stale fragment replaced folder B");
  check(new URL(location.href).searchParams.get("prefix") === "b/", "stale URL");
  check(find("#tree .current a")?.textContent === "b", "stale tree");
  check(document.querySelectorAll(".toast-message").length === 1 && find(".toast-message").textContent === "Change finished", "lost or duplicate notification");
  check(!document.body.classList.contains("loading"), "stuck loading indicator");

  history.back();
  await waitFor(() => find(".crumbs")?.dataset.prefix === "", "back navigation");
  await waitFor(() => !find("[data-lazy]"), "restored lazy rows");
  find(".search").value = "longer";
  find(".search").dispatchEvent(new Event("input", { bubbles: true }));
  await waitFor(() => find("#results .hint")?.textContent.includes("1 match"), "search fragment");
  check(new URL(location.href).searchParams.get("q") === "longer", "search URL");

  // A root upload should work independently of the tree and its labels.
  find("#tree").remove();
  const transfer = new DataTransfer();
  transfer.items.add(new File(["test"], "new.txt"));
  const input = find("#upload-input");
  input.files = transfer.files;
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await waitFor(() => find('[data-select][value="new.txt"]'), "upload without sidebar");
  check(find("#upload-status").hidden, "upload state did not reset");
}
