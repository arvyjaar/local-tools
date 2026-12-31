import { showToast } from "/static/notifications.js";
import { base, currentPrefix } from "./location.js";

// --- Uploads ---

// #upload-form sits outside #content (page.html), so an upload survives opening another folder.
// It uploads into the folder shown when it started; its response, that folder's listing, is
// only swapped in if the user is still there.
const uploadForm = () => document.getElementById("upload-form");
const uploadInput = () => document.getElementById("upload-input");
let upload = null; // {prefix} while an upload runs

document.addEventListener("click", (e) => {
  if (!e.target.closest("[data-upload]")) return;
  if (upload) showToast("info", "Wait for the current upload to finish.");
  else uploadInput().click();
});

// Upload files into the current folder, as if picked with the button.
function uploadFiles(files) {
  if (upload) {
    showToast("info", "Wait for the current upload to finish.");
    return;
  }
  const transfer = new DataTransfer();
  for (const file of files) transfer.items.add(file);
  uploadInput().files = transfer.files;
  uploadInput().dispatchEvent(new Event("change", { bubbles: true }));
}

document.addEventListener("htmx:configRequest", (e) => {
  if (e.detail.elt !== uploadForm()) return;
  const files = uploadInput().files;
  upload = { prefix: currentPrefix() };
  e.detail.path = `${base}/files?prefix=${encodeURIComponent(upload.prefix)}`;

  const status = document.getElementById("upload-status");
  const where = upload.prefix || uploadForm().dataset.bucket;
  status.querySelector(".upload-status-text").textContent =
    `Uploading ${files.length === 1 ? files[0].name : `${files.length} files`} to ${where}`;
  status.querySelector("progress").removeAttribute("value"); // indeterminate until progress comes in
  status.hidden = false;
  document.body.classList.add("uploading");
});

document.addEventListener("htmx:xhr:progress", (e) => {
  if (e.target !== uploadForm() || !e.detail.lengthComputable) return;
  document.querySelector("#upload-status progress").value = (e.detail.loaded / e.detail.total) * 100;
});

document.addEventListener("htmx:beforeSwap", (e) => {
  // detail.elt is the swap target here; the element that sent the request is in requestConfig.
  if (e.detail.requestConfig.elt === uploadForm() && upload && upload.prefix !== currentPrefix()) e.detail.shouldSwap = false;
});

// Clear the picked files, so picking the same files again after an error fires "change".
document.addEventListener("htmx:afterRequest", (e) => {
  if (e.detail.elt !== uploadForm()) return;
  uploadForm().reset();
  upload = null;
  document.getElementById("upload-status").hidden = true;
  document.body.classList.remove("uploading");
});

// Closing or reloading the tab would cut the upload off.
window.addEventListener("beforeunload", (e) => {
  if (upload) e.preventDefault();
});

// Drag and drop files anywhere on the page. Browsers give dropped folders no readable content,
// so they are skipped with a message.
let dragDepth = 0;
const dragsFiles = (e) => e.dataTransfer?.types.includes("Files") && !document.querySelector("dialog[open]");

document.addEventListener("dragenter", (e) => {
  if (!dragsFiles(e)) return;
  e.preventDefault();
  if (dragDepth++ === 0) {
    const where = currentPrefix() || uploadForm().dataset.bucket;
    document.querySelector(".drop-message").textContent = `Drop to upload to ${where}`;
    document.body.classList.add("dropping");
  }
});
document.addEventListener("dragover", (e) => {
  if (dragsFiles(e)) e.preventDefault(); // allows the drop
});
document.addEventListener("dragleave", () => {
  if (dragDepth > 0 && --dragDepth === 0) document.body.classList.remove("dropping");
});
document.addEventListener("drop", (e) => {
  dragDepth = 0;
  document.body.classList.remove("dropping");
  if (!dragsFiles(e)) return;
  e.preventDefault();

  const files = [];
  let folders = 0;
  for (const item of e.dataTransfer.items) {
    if (item.kind !== "file") continue;
    if (item.webkitGetAsEntry?.()?.isDirectory) folders++;
    else files.push(item.getAsFile());
  }
  if (folders) showToast("error", `Folders cannot be uploaded; skipped ${folders === 1 ? "1 folder" : `${folders} folders`}.`);
  if (files.length) uploadFiles(files);
});
