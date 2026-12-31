// --- Toasts ---

// Show a toast. Success toasts close after a few seconds (not while the pointer is on them);
// errors stay until dismissed, so they can be read and copied.
export function showToast(level, message) {
  const toast = document.getElementById("toast-template").content.firstElementChild.cloneNode(true);
  toast.classList.add(`toast-${level}`);
  if (level === "error") toast.setAttribute("role", "alert");
  toast.querySelector(".toast-message").textContent = message;
  toast.querySelector(".toast-close").addEventListener("click", () => toast.remove());
  document.getElementById("toasts").append(toast);
  if (level === "error") return;

  let timer = setTimeout(() => toast.remove(), 5000);
  toast.addEventListener("mouseenter", () => clearTimeout(timer));
  toast.addEventListener("mouseleave", () => { timer = setTimeout(() => toast.remove(), 2000); });
}

// Sent by the server (HX-Trigger) with every result and error. An error for a form in an open
// dialog shows in that dialog: a modal dialog makes the page behind it, toasts included, inert.
document.addEventListener("notify", (e) => {
  const dialogError = document.querySelector("dialog[open] .dialog-error");
  if (e.detail.level === "error" && dialogError) dialogError.textContent = e.detail.message;
  else showToast(e.detail.level, e.detail.message);
});

// htmx sends the event from the element that made the request. When that is gone by then, because the
// user opened another page or another answer replaced the rows, it does not reach the document.
document.addEventListener("htmx:beforeSwap", (e) => {
  if (e.detail.requestConfig.elt.isConnected) return;
  const { notify } = JSON.parse(e.detail.xhr.getResponseHeader("HX-Trigger") || "{}");
  if (notify) document.dispatchEvent(new CustomEvent("notify", { detail: notify }));
});

// Errors the server did not explain with a "notify" event, e.g. a proxy in front of it failing.
// confirm-required responses are handled by the delete dialog.
document.addEventListener("htmx:responseError", (e) => {
  if (e.detail.xhr.getResponseHeader("HX-Trigger")) return;
  showToast("error", `Request failed: ${e.detail.xhr.status} ${e.detail.xhr.statusText}`);
});

// htmx sends no response events when the server cannot be reached. Elements with data-background ask
// again and again by themselves; a toast each time would be too much.
document.addEventListener("htmx:sendError", (e) => {
  if (!e.detail.elt.matches("[data-background]")) showToast("error", "Server unreachable.");
});
