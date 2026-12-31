import { showToast } from "./notifications.js";

// Navigations and searches share one sequence, even across different links.
// History restoration also invalidates requests from the previous view.
let generation = 0;
let loading = 0;
const latest = new WeakMap();
window.addEventListener("popstate", () => { generation++; }, true);

document.addEventListener("htmx:beforeSend", e => {
  const { elt, target, xhr, requestConfig } = e.detail;
  const read = requestConfig.verb === "get";
  const navigation = read && target.matches("[data-shows-loading]");
  if (navigation) generation++;
  const started = generation;
  const href = location.href;
  if (read && !navigation) latest.set(target, xhr);

  const visible = target.matches("[data-shows-loading]") && !elt.matches("[data-quiet]");
  if (visible && ++loading === 1) document.body.classList.add("loading");

  // Listen on the sender itself. It may be detached when the response arrives.
  // Stop obsolete responses before htmx handles headers, history or out-of-band swaps.
  function receive(event) {
    if (event.detail.xhr !== xhr) return;
    const staleView = started !== generation || (!navigation && href !== location.href);
    const staleRead = read && !navigation && latest.get(target) !== xhr;
    // A one-shot cell or subtree owns its data until that node is replaced.
    // Leaving it pending after an unrelated search would prevent another load.
    const local = read && elt.matches("[data-background], [data-lazy], [data-local-read]");
    if (target.isConnected && !staleRead && (!staleView || local)) return;

    event.preventDefault();
    if (read) return;

    // The operation still ran. Report its result without changing the new view.
    const events = JSON.parse(xhr.getResponseHeader("HX-Trigger") || "{}");
    if (events.notify) showToast(events.notify.level, events.notify.message);
    else if (events["confirm-required"]) showToast("error", events["confirm-required"].message);
    else if (xhr.status >= 400) showToast("error", `Request failed: ${xhr.status}`);
  }
  elt.addEventListener("htmx:beforeOnLoad", receive);
  xhr.addEventListener("loadend", () => {
    elt.removeEventListener("htmx:beforeOnLoad", receive);
    if (visible && --loading === 0) document.body.classList.remove("loading");
  });
});
