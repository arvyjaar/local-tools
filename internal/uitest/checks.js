const check = (condition, message) => { if (!condition) throw Error(message); };
const waitFor = async (test, message) => {
  for (let i = 0; i < 150; i++) {
    if (test()) return;
    await new Promise(resolve => setTimeout(resolve, 30));
  }
  throw Error(message);
};
const find = selector => document.querySelector(selector);
const report = body => fetch("/result", {method: "POST", body});
window.addEventListener("error", event => report(event.message));
window.addEventListener("load", () => Promise.resolve().then(() => {
  const logo = find(".brand img");
  check(logo?.naturalWidth > 0, "missing logo");
  check(getComputedStyle(document.body).getPropertyValue("--accent").trim(), "missing theme");
  check(find(".sections .icon")?.getBBox().width > 0, "missing SVG symbols");
  const toggle = find(".sidebar-toggle");
  const sidebar = find("#tool-sidebar");
  const width = find("main").clientWidth;
  toggle.click();
  check(toggle.getAttribute("aria-expanded") === "false" && !sidebar.clientWidth, "sidebar did not collapse");
  check(find("main").clientWidth > width && find(".sections").clientWidth, "collapsed sidebar did not free space");
  toggle.click();
  check(toggle.getAttribute("aria-expanded") === "true" && sidebar.clientWidth > 0, "sidebar did not reopen");
  return run();
}).then(() => report("ok"), error => report(error.stack)));
