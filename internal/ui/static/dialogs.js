import { showToast } from "./notifications.js";

// --- Dialogs ---

// Buttons open and close dialogs with commandfor/command (Invoker Commands, no JavaScript needed);
// this covers browsers that do not support them yet.
if (!("command" in HTMLButtonElement.prototype)) {
  document.addEventListener("click", (e) => {
    const button = e.target.closest("button[commandfor]");
    const dialog = button && document.getElementById(button.getAttribute("commandfor"));
    if (dialog?.tagName !== "DIALOG") return;
    if (button.getAttribute("command") === "show-modal") dialog.showModal();
    if (button.getAttribute("command") === "close") dialog.close();
  });
}

// A cancelled dialog with data-reset-on-close starts empty next time. ("close" does not bubble, hence capture.)
document.addEventListener("close", (e) => {
  if (!e.target.matches("dialog[data-reset-on-close]")) return;
  e.target.querySelector("form").reset();
  e.target.querySelector(".dialog-error").textContent = "";
}, true);

// Replace the browser's confirm() for hx-confirm with the in-page #confirm-dialog. The element's
// data-confirm-detail, if any, is shown under the question. Esc and Cancel abort; Cancel has focus,
// so pressing Enter by accident does not delete.
//
// Protected items carry data-confirm-name: Delete stays disabled until that name is typed (Enter
// in the field then confirms), and the typed text is sent as "confirm", which the server checks too.
document.addEventListener("htmx:confirm", (e) => {
  if (!e.detail.question) return; // requests without hx-confirm
  e.preventDefault();

  const elt = e.detail.elt;
  const expected = elt.dataset.confirmName || "";
  const dialog = document.getElementById("confirm-dialog");
  const input = dialog.querySelector("#confirm-input");
  const okButton = dialog.querySelector("button[value=ok]");

  dialog.querySelector("#confirm-message").textContent = e.detail.question;
  dialog.querySelector("#confirm-detail").textContent = elt.dataset.confirmDetail || "";
  dialog.querySelector("#confirm-typed").hidden = !expected;
  dialog.querySelector("#confirm-expected").textContent = expected;
  dialog.querySelector("#confirm-why").textContent = elt.dataset.confirmWhy || "This is protected.";
  okButton.textContent = elt.dataset.confirmAction || "Delete";
  input.value = "";
  input.oninput = () => { okButton.disabled = input.value !== expected; };
  okButton.disabled = !!expected;

  dialog.returnValue = "";
  dialog.addEventListener("close", () => {
    if (dialog.returnValue !== "ok") return;
    if (expected) elt.dataset.confirmTyped = input.value;
    e.detail.issueRequest(true);
  }, { once: true });
  dialog.showModal();
  if (expected) input.focus();
});

// The server found protection the page did not know about (e.g. a protected folder deep inside
// the one being deleted): ask again, this time with the name typed and the server's reason.
document.addEventListener("confirm-required", (e) => {
  const elt = e.target;
  if (!elt.isConnected) return;
  if (elt.dataset.confirmName) { // already asked with the name, so it did not match the server's
    showToast("error", e.detail.message);
    return;
  }
  elt.dataset.confirmName = e.detail.name;
  elt.dataset.confirmDetail = `${e.detail.message} ${elt.dataset.confirmDetail || ""}`.trim();
  if (elt instanceof HTMLFormElement) elt.requestSubmit();
  else elt.click();
});

document.addEventListener("htmx:configRequest", (e) => {
  const typed = e.detail.elt.dataset.confirmTyped;
  if (typed === undefined) return;
  e.detail.parameters.confirm = typed;
  delete e.detail.elt.dataset.confirmTyped;
});

// --- Side panel ---

// Content loaded into a dialog[data-panel] opens it. An element with data-scroll-end starts at its end.
document.addEventListener("htmx:afterSettle", (e) => {
  const panel = e.detail.target?.closest?.("dialog[data-panel]");
  if (!panel) return;
  if (!panel.open) panel.showModal();
  const text = panel.querySelector("[data-scroll-end]");
  if (text) text.scrollTop = text.scrollHeight;
});
