const scrollOptions = { block: "nearest", inline: "nearest" };
const current = document.querySelector(".recipe-card-link[aria-current]");
if (current?.getClientRects().length) current.scrollIntoView(scrollOptions);

document.addEventListener("keydown", (event) => {
  if (document.querySelector("dialog[open]")) return;
  if (event.defaultPrevented || event.isComposing || event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
  const target = event.target;
  if (event.key === "Escape") {
    if (event.repeat) return;
    const alarm = document.querySelector(".timer[data-finished] .timer-dismiss:not([hidden])");
    if (alarm) {
      event.preventDefault();
      alarm.click();
      return;
    }
    if (document.querySelector(".settings[open], .options-menu[open], .adapt[open]")) return;
    const close = document.querySelector(".cook-close, .toolbar-leading [data-ui-back]");
    if (close) {
      event.preventDefault();
      const timerPanel = document.querySelector(".timer[open]");
      if (timerPanel) timerPanel.open = false;
      close.click();
    }
    return;
  }
  if (target.closest("input, textarea, select, [contenteditable], details")) return;

  const direction = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
  const collection = document.querySelector(".collection");
  if (!direction || !collection?.getClientRects().length) return;
  const cards = [...collection.querySelectorAll(".recipe-card-link")];
  if (!cards.length) return;
  const focused = cards.indexOf(target);
  if (focused < 0 && target !== collection && target !== document.body && target !== document.documentElement) return;

  const index = focused >= 0 ? focused : cards.findIndex((card) => card.hasAttribute("aria-current"));
  const nextIndex = index < 0 ? (direction > 0 ? 0 : cards.length - 1) : index + direction;
  const next = cards[Math.max(0, Math.min(nextIndex, cards.length - 1))];
  event.preventDefault();
  if (next === cards[index]) return;
  next.focus({ preventScroll: true });
  next.click();
});

let searchDelay;
let searchRequest;
function queueSearch(event) {
  const field = event.target;
  if (!field.matches("#query") || event.isComposing) return;
  clearTimeout(searchDelay);
  searchRequest?.abort();
  searchDelay = setTimeout(() => updateSearch(field), 300);
}

async function updateSearch(field) {
  const request = new AbortController();
  searchRequest = request;
  const url = new URL(field.form.action);
  url.search = new URLSearchParams(new FormData(field.form));
  try {
    const response = await fetch(url, { signal: request.signal });
    if (!response.ok) throw new Error("Search failed");
    const incoming = new DOMParser().parseFromString(await response.text(), "text/html");
    if (request.signal.aborted) return;
    const library = document.querySelector(".library");
    const updated = incoming.querySelector(".library");
    if (!updated) throw new Error("Search results missing");
    updateCategories(incoming);
    const count = document.querySelector(".list-count");
    const updatedCount = incoming.querySelector(".list-count");
    if (count && updatedCount) count.replaceWith(updatedCount);
    if (window.location.pathname === url.pathname) {
      library.querySelector(".collection-results").replaceWith(updated.querySelector(".collection-results"));
      library.querySelector(".collection").dataset.listUrl = updated.querySelector(".collection").dataset.listUrl;
      history.replaceState(null, "", url);
    } else {
      history.pushState(null, "", url);
      library.replaceWith(updated);
      delete document.body.dataset.recipeTitle;
      window.scrollTo(0, 0);
    }
    document.title = incoming.title;
    document.dispatchEvent(new Event("recipesupdated"));
  } catch (error) {
    if (error.name !== "AbortError") window.location.assign(url);
  }
}

document.addEventListener("input", queueSearch);
document.addEventListener("compositionend", queueSearch);
document.addEventListener("submit", (event) => {
  const field = event.target.querySelector("#query");
  if (!field) return;
  event.preventDefault();
  clearTimeout(searchDelay);
  searchRequest?.abort();
  updateSearch(field);
});
document.addEventListener("change", (event) => {
  if (event.target.matches(".adapt-form select[name='scale']")) {
    event.target.form.requestSubmit();
  }
});
document.addEventListener("appnavigation", () => {
  clearTimeout(searchDelay);
  searchRequest?.abort();
});


function updateCategories(incoming) {
  const menu = document.querySelector(".destinations nav");
  const updatedMenu = incoming.querySelector(".destinations nav");
  if (menu && updatedMenu) menu.replaceChildren(...updatedMenu.childNodes);
  const filters = document.querySelector(".filter-menu ul");
  const updatedFilters = incoming.querySelector(".filter-menu ul");
  if (filters && updatedFilters) filters.replaceChildren(...updatedFilters.childNodes);
  const settings = document.querySelector('.tabs a[href^="/settings"]');
  const updatedSettings = incoming.querySelector('.tabs a[href^="/settings"]');
  if (settings && updatedSettings) settings.href = updatedSettings.href;
  const current = document.querySelector(".settings-panel .hierarchy");
  const updated = incoming.querySelector(".settings-panel .hierarchy");
  if (current && updated) current.replaceWith(updated);
}

let stickyFrame;
function scheduleStickyTitle() {
  if (stickyFrame) return;
  stickyFrame = requestAnimationFrame(() => {
    stickyFrame = undefined;
    const bar = document.querySelector(".recipe-sticky-bar");
    if (!bar) return;
    const title = document.querySelector(".recipe-title");
    if (!title) return;
    const sticky = bar.parentElement.getBoundingClientRect();
    const titleRect = title.getBoundingClientRect();
    const progress = Math.max(0, Math.min(1, (sticky.top - titleRect.top) / Math.max(1, titleRect.height)));
    bar.style.setProperty("--sticky-progress", progress);
    bar.style.setProperty("--sticky-offset", `${(progress - 1) * bar.offsetHeight}px`);
    bar.style.setProperty("--sticky-scale", .96 + progress * .04);
    const available = progress >= .98;
    bar.inert = !available;
    bar.setAttribute("aria-hidden", String(!available));
    bar.style.pointerEvents = available ? "auto" : "none";
  });
}
document.addEventListener("scroll", scheduleStickyTitle, {capture: true, passive: true});
window.addEventListener("resize", scheduleStickyTitle);
document.addEventListener("appview", scheduleStickyTitle);
scheduleStickyTitle();
