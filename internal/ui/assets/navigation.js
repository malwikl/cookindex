// Cross-document enhancement: ordinary links, forms and history remain native.
// No fetch router, no SPA state, and no animation dependency for navigation.
// The session stack records real history entries, rather than guessing parents.
(() => {
  const externalOriginals = new WeakMap();
  function externalLink(link) {
    if (!link?.href) return;
    const url = new URL(link.href, location.href);
    if (!/^https?:$/.test(url.protocol) || url.origin === location.origin) {
      const original = externalOriginals.get(link);
      if (original) {
        for (const [name, value] of Object.entries(original)) {
          if (value === null) link.removeAttribute(name);
          else link.setAttribute(name, value);
        }
        externalOriginals.delete(link);
      }
      return;
    }
    if (!externalOriginals.has(link)) externalOriginals.set(link, {target: link.getAttribute("target"), rel: link.getAttribute("rel")});
    link.target = "_blank";
    link.relList.add("noopener", "noreferrer");
  }
  for (const type of ["click", "auxclick"]) document.addEventListener(type, event => {
    externalLink(event.target.closest("a[href]"));
  }, true);
  document.addEventListener("DOMContentLoaded", () => {
    document.querySelectorAll("a[href]").forEach(externalLink);
    new MutationObserver(records => {
      for (const record of records) {
        if (record.type === "attributes") externalLink(record.target);
        for (const node of record.addedNodes) {
          if (node.nodeType !== Node.ELEMENT_NODE) continue;
          if (node.matches("a[href]")) externalLink(node);
          node.querySelectorAll("a[href]").forEach(externalLink);
        }
      }
    }).observe(document.body, {subtree: true, childList: true, attributes: true, attributeFilter: ["href"]});
  });
  // Embedded previews share sessionStorage with their tab, not its history.
  if (window.top && window.top !== window) return;
  const key = "ui-navigation-stack", marker = "__uiNavigation";
  const push = history.pushState.bind(history), replace = history.replaceState.bind(history);
  const id = () => window.crypto?.randomUUID?.() || `${Date.now()}-${Math.random()}`;
  let stack;
  const read = () => {
    try {
      const saved = JSON.parse(sessionStorage.getItem(key) || "null");
      if (Array.isArray(saved?.entries) && Number.isInteger(saved.index) &&
          saved.index >= 0 && saved.index < saved.entries.length &&
          saved.entries.every(entry => typeof entry.id === "string" && new URL(entry.url).origin === location.origin)) return saved;
    } catch { /* Storage is optional. */ }
    return {entries: [], index: -1};
  };
  const write = () => { try { sessionStorage.setItem(key, JSON.stringify(stack)); } catch {} };
  const marked = (state, entryID) => state == null || Object.prototype.toString.call(state) === "[object Object]"
    ? {...state, [marker]: entryID} : state;
  function snapshot() {
    const entry = stack.entries[stack.index];
    if (!entry) return;
    entry.url = location.href;
    entry.scroll = [scrollX, scrollY];
    entry.focus = document.activeElement?.id || "";
    entry.panes = [...document.querySelectorAll("[data-ui-scroll-key]")]
      .filter(pane => pane.getClientRects().length)
      .map(pane => ({key: pane.dataset.uiScrollKey, x: pane.scrollLeft, y: pane.scrollTop}));
    write();
  }
  function append() {
    const entry = {id: id(), url: location.href, scroll: [0, 0]};
    stack.entries = stack.entries.slice(0, stack.index + 1);
    stack.entries.push(entry);
    if (stack.entries.length > 80) stack.entries.shift();
    stack.index = stack.entries.length - 1;
    replace(marked(history.state, entry.id), "");
    write();
  }
  stack = read();
  const existing = stack.entries.findIndex(entry => entry.id === history.state?.[marker]);
  if (existing >= 0) {
    stack.index = existing;
    write();
  } else {
    if (history.length <= 1 || !document.referrer || stack.entries[stack.index]?.url?.split("#")[0] !== document.referrer) {
      stack = {entries: [], index: -1};
    }
    append();
  }
  history.pushState = function(state, title, url) {
    snapshot();
    push(state, title, url);
    append();
  };
  history.replaceState = function(state, title, url) {
    const currentID = stack.entries[stack.index]?.id;
    replace(marked(state, currentID), title, url);
    snapshot();
  };
  function restore() {
    const saved = read();
    const index = saved.entries.findIndex(entry => entry.id === history.state?.[marker]);
    if (index >= 0) { stack = saved; stack.index = index; write(); }
    const entry = stack.entries[stack.index];
    requestAnimationFrame(() => {
      if (entry?.focus) document.getElementById(entry.focus)?.focus({preventScroll: true});
      if (entry?.scroll) scrollTo(...entry.scroll);
      if (Array.isArray(entry?.panes)) {
        for (const pane of document.querySelectorAll("[data-ui-scroll-key]")) {
          if (!pane.getClientRects().length) continue;
          const position = entry.panes.find(position => position.key === pane.dataset.uiScrollKey);
          if (position && Number.isFinite(position.x) && Number.isFinite(position.y)) {
            pane.scrollLeft = position.x;
            pane.scrollTop = position.y;
          }
        }
      }
    });
  }
  addEventListener("pagehide", snapshot);
  addEventListener("popstate", restore);
  addEventListener("pageshow", event => {
    if (event.persisted || performance.getEntriesByType("navigation")[0]?.type === "back_forward") restore();
  });
  // Fragment consumers can announce that their replacement DOM is ready.
  document.addEventListener("ui:view-ready", restore);
  document.addEventListener("click", event => {
    const link = event.target.closest("a[data-ui-back]");
    if (!link || event.defaultPrevented || event.button || event.metaKey || event.ctrlKey ||
        event.altKey || event.shiftKey || link.target || link.hasAttribute("download")) return;
    if (stack.index <= 0) return; // Direct/deep links retain their declared fallback.
    event.preventDefault();
    snapshot();
    history.back();
  }, true);
})();

function uiRoute() {
  const main = document.querySelector("main[data-section][data-depth]");
  return main ? { section: main.dataset.section, depth: Number(main.dataset.depth) } : null;
}
function uiTransition(event, before, after) {
  const transition = event.viewTransition;
  if (!transition) return;
  transition.ready.catch(error => {
    if (error.name !== "AbortError") console.error("View transition failed", error);
  });
  if (matchMedia("(prefers-reduced-motion: reduce)").matches || document.querySelector("dialog[open]")) {
    transition.skipTransition();
    return;
  }
  const kind = !before || !after || !before.section || !after.section ||
    before.section !== after.section || before.depth === after.depth ? "fade" :
    after.depth > before.depth ? "forward" : "back";
  // Types apply to both old and new snapshots, without stale storage flags.
  transition.types?.add(kind);
}
addEventListener("pageswap", event => {
  if (!event.activation) return;
  try { sessionStorage.setItem("ui-transition", JSON.stringify({
    from: location.href, to: event.activation.entry.url, context: uiRoute(),
  })); } catch { /* Optional transition metadata. */ }
  uiTransition(event, null, null);
});
addEventListener("pagereveal", event => {
  const activation = window.navigation?.activation;
  let before;
  try {
    const saved = JSON.parse(sessionStorage.getItem("ui-transition") || "null");
    sessionStorage.removeItem("ui-transition");
    if (saved?.from === activation?.from?.url && saved.to === location.href) before = saved.context;
  } catch { /* Neutral transition when context is unavailable. */ }
  uiTransition(event, before, uiRoute());
});
