// Browsers open only six connections to the app. Values that take long to work out must not occupy
// all of them, or every click would wait too; so only a few cells load at a time.
const maxLazy = 3;
const lazyQueue = [];
const lazySeen = new WeakSet(); // becoming visible and sorting can both ask for a cell
let lazyRunning = 0;

function loadNextLazy() {
  while (lazyRunning < maxLazy && lazyQueue.length) {
    const { elt, issueRequest } = lazyQueue.shift();
    if (elt.isConnected) issueRequest(true); // else its page was left
  }
}

document.addEventListener("htmx:confirm", (e) => {
  if (!e.detail.elt.matches("td[data-lazy]")) return;
  e.preventDefault();
  if (lazySeen.has(e.detail.elt)) return;
  lazySeen.add(e.detail.elt);
  lazyQueue.push(e.detail);
  loadNextLazy();
});
document.addEventListener("htmx:beforeSend", (e) => {
  if (!e.detail.elt.matches("td[data-lazy]")) return;
  lazyRunning++;
  // Not htmx:afterRequest, which does not reach the document when the cell is gone by then.
  e.detail.xhr.addEventListener("loadend", () => { lazyRunning--; loadNextLazy(); });
});
