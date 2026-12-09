(() => {
  const root = document.documentElement;

  const minFontScale = 80;
  const maxFontScale = 160;
  const fontScaleStep = 10;
  let fontScale = 100;
  try {
    const savedScale = Number(localStorage.getItem("myrecipes.fontScale"));
    if (savedScale >= minFontScale && savedScale <= maxFontScale && savedScale % fontScaleStep === 0) {
      fontScale = savedScale;
    }
  } catch {}

  function applyFontScale() {
    root.style.fontSize = fontScale === 100 ? "" : fontScale + "%";
    const select = document.querySelector("[data-font-scale], #font-scale");
    if (select) {
      select.value = String(fontScale);
      select.closest("[data-font-setting]").hidden = false;
    }
  }

  function setFontScale(value) {
    fontScale = Math.max(minFontScale, Math.min(maxFontScale, value));
    try {
      if (fontScale === 100) localStorage.removeItem("myrecipes.fontScale");
      else localStorage.setItem("myrecipes.fontScale", fontScale);
    } catch {}
    applyFontScale();
  }

  document.addEventListener("change", (event) => {
    if (event.target.matches("[data-font-scale], #font-scale")) setFontScale(Number(event.target.value));
  });
  document.addEventListener("keydown", (event) => {
    if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
        event.target.closest("input, textarea, select, [contenteditable]")) return;
    if (!["+", "-", "0"].includes(event.key)) return;
    event.preventDefault();
    setFontScale(event.key === "0" ? 100 : fontScale + (event.key === "+" ? fontScaleStep : -fontScaleStep));
  });
  document.addEventListener("appview", applyFontScale);
  applyFontScale();

  function rememberAppearance() {
    try {
      localStorage.setItem("myrecipes.theme", root.dataset.theme || "auto");
      const language = root.dataset.languageChoice;
      if (language && language !== "auto") localStorage.setItem("myrecipes.languageOverride", language);
      else localStorage.removeItem("myrecipes.languageOverride");
    } catch {}
  }
  if (!document.body.hasAttribute("data-offline-home") && !document.body.hasAttribute("data-offline")) {
    rememberAppearance();
    new MutationObserver(rememberAppearance).observe(root, {attributeFilter: ["data-theme"]});
  }

  let installPrompt;
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    installPrompt = event;
    document.querySelectorAll("[data-install]").forEach((button) => button.hidden = false);
  });
  window.addEventListener("appinstalled", () => {
    installPrompt = null;
    document.querySelectorAll("[data-install]").forEach((button) => button.hidden = true);
  });

  const worker = "serviceWorker" in navigator && isSecureContext
    ? navigator.serviceWorker.register("/sw.js").then(() => navigator.serviceWorker.ready).catch(() => null)
    : Promise.resolve(null);

  function activateOfflineControls() {
    if (!navigator.serviceWorker?.controller) return;
    document.querySelectorAll("[data-clear-offline]").forEach((button) => button.hidden = false);
  }

  async function rememberRecipe() {
    const title = document.body.dataset.recipeTitle;
    if (!title || document.body.hasAttribute("data-offline")) return;
    const url = location.href;
    const registration = await worker;
    registration?.active?.postMessage({type: "remember", title, url});
  }

  async function showCopies() {
    const list = document.querySelector("[data-offline-list]");
    if (!list) return;
    let lang = navigator.language.slice(0, 2);
    try {
      lang = localStorage.getItem("myrecipes.languageOverride") || lang;
      root.dataset.theme = localStorage.getItem("myrecipes.theme") || "auto";
    } catch {}
    if (lang === "de") {
      root.lang = lang;
      document.querySelector("[data-offline-heading]").textContent = "Offline-Rezepte";
      const toolbarTitle = document.querySelector(".toolbar-title span");
      if (toolbarTitle) toolbarTitle.textContent = "Offline-Rezepte";
      document.title = "Offline-Rezepte · CookIndex";
      const tabs = document.querySelectorAll(".tabs a > span");
      ["Rezepte", "Kochbücher", "Einstellungen"].forEach((label, index) => {
        if (tabs[index]) tabs[index].textContent = label;
      });
      document.querySelector("[data-offline-empty]").textContent = "Auf diesem Gerät sind noch keine Rezepte gespeichert.";
      const clear = document.querySelector("[data-clear-offline]");
      clear.title = "Offline-Kopien löschen";
      clear.setAttribute("aria-label", clear.title);
    }
    await worker;
    if (!navigator.serviceWorker?.controller) return;
    const records = await fetch("/offline-list").then((response) => response.json()).catch(() => []);
    list.replaceChildren(...records.map(({key, title}) => {
      const item = document.createElement("li");
      item.className = "list-group-item";
      const link = document.createElement("a");
      link.href = "/recipes/" + key;
      link.textContent = title;
      item.append(link);
      return item;
    }));
    document.querySelector("[data-offline-empty]").hidden = records.length !== 0;
  }
  navigator.serviceWorker?.addEventListener("controllerchange", () => {
    activateOfflineControls();
    showCopies();
  });
  worker.then(activateOfflineControls);
  document.addEventListener("click", async (event) => {
    if (event.target.closest("[data-install]") && installPrompt) await installPrompt.prompt();
    const clear = event.target.closest("[data-clear-offline]");
    if (!clear) return;
    const registration = await worker;
    if (!registration?.active) return;
    const channel = new MessageChannel();
    clear.disabled = true;
    channel.port1.onmessage = ({data: cleared}) => {
      channel.port1.close();
      clear.disabled = false;
      showCopies();
      const status = clear.parentNode.querySelector("[data-clear-status]") || document.createElement("p");
      status.dataset.clearStatus = "";
      status.setAttribute("role", "status");
      status.textContent = root.lang === "de"
        ? (cleared ? "Offline-Kopien gelöscht." : "Offline-Kopien konnten nicht gelöscht werden.")
        : (cleared ? "Offline copies cleared." : "Could not clear offline copies.");
      clear.after(status);
    };
    registration.active.postMessage({type: "clear"}, [channel.port2]);
  });

  let navigation;
  let submitting = false;
  const appPath = /^\/(?:$|about$|offline$|import\/link$|(?:recipes|cook)\/[A-Za-z0-9_-]+(?:\/(?:edit|delete))?$)/;

  const collectionPositions = new Map();
  const lastSelectedRecipes = new Map();

  function rememberCollection(screen) {
    const collection = screen.querySelector(".collection[data-list-url]");
    if (!collection) return;
    const selected = collection.querySelector(".recipe-list a[aria-current]");
    if (selected) lastSelectedRecipes.set(collection.dataset.listUrl, selected.pathname);
    if (!collection.getClientRects().length) return;

    const key = collection.dataset.listUrl + (screen.querySelector(".detail") ? "|list" : "|grid");
    collectionPositions.set(key, {pane: collection.scrollTop, page: window.scrollY});
  }

  function restoreCollection(screen, keepListFocus) {
    window.scrollTo(0, 0);
    const collection = screen.querySelector(".collection[data-list-url]");
    if (!collection?.getClientRects().length) return;

    const selected = screen.querySelector(".detail");
    const key = collection.dataset.listUrl + (selected ? "|list" : "|grid");
    const position = collectionPositions.get(key);
    if (position) {
      collection.scrollTop = position.pane;
      window.scrollTo(0, position.page);
    }

    const recipe = selected
      ? collection.querySelector(".recipe-list a[aria-current]")?.pathname
      : lastSelectedRecipes.get(collection.dataset.listUrl);
    if (!recipe) return;
    const links = [...collection.querySelectorAll(".recipe-list a")].filter((link) => link.pathname === recipe);
    const bounds = collection.getBoundingClientRect();
    const top = Math.max(0, bounds.top);
    const bottom = Math.min(window.innerHeight, bounds.bottom);
    const visibleLink = links.find((link) => {
      const rect = link.getBoundingClientRect();
      return rect.top >= top && rect.bottom <= bottom;
    });
    const anchor = visibleLink || links[0];
    if (!anchor) return;
    // Returning to a photographic gallery must retain the exact reading
    // position, even when a tall card is only partly visible.
    if (!visibleLink && (selected || !position)) {
      anchor.scrollIntoView({block: selected ? "nearest" : "center", inline: "nearest"});
    }
    if (!selected || keepListFocus) anchor.focus({preventScroll: true});
    return !selected || keepListFocus;
  }

  function replaceView(incoming, url, historyMode, keepListFocus) {
    const screen = document.querySelector("#app-screen");
    const updated = incoming.querySelector("#app-screen");
    if (!updated || incoming.body.hasAttribute("data-offline-home") ||
        document.body.hasAttribute("data-offline-home") || incoming.documentElement.lang !== root.lang) {
      location.assign(url);
      return;
    }
    rememberCollection(screen);
    // Record the outgoing DOM's scroll/focus before replacing it.
    if (historyMode && url.href !== location.href) history[historyMode + "State"](null, "", url);
    for (const selector of [".toolbar-title", "main > .page-title"]) {
      const current = document.querySelector(selector);
      const next = incoming.querySelector(selector);
      if (current && next) current.replaceChildren(...Array.from(next.childNodes, (node) => node.cloneNode(true)));
    }
    // The framework toolbar is outside #app-screen; keep its search and
    // destinations synchronized when the library swaps only the content.
    const searchForm = document.querySelector(".shell .search form");
    const incomingForm = incoming.querySelector(".shell .search form");
    if (searchForm && incomingForm) {
      const input = searchForm.querySelector("input[type=search]");
      const nextInput = incomingForm.querySelector("input[type=search]");
      if (input && nextInput) input.value = nextInput.value;
      searchForm.querySelectorAll('input[type="hidden"]').forEach((field) => field.remove());
      incomingForm.querySelectorAll('input[type="hidden"]').forEach((field) => searchForm.prepend(field.cloneNode(true)));
      const clear = searchForm.querySelector("[data-clear-search]");
      const nextClear = incomingForm.querySelector("[data-clear-search]");
      if (clear && nextClear) {
        clear.href = nextClear.href;
        clear.hidden = !input?.value;
      }
    }
    const destinations = document.querySelector(".destinations nav");
    const nextDestinations = incoming.querySelector(".destinations nav");
    if (destinations && nextDestinations) destinations.replaceChildren(...nextDestinations.childNodes);
    const filters = document.querySelector(".filter-menu ul");
    const nextFilters = incoming.querySelector(".filter-menu ul");
    if (filters && nextFilters) filters.replaceChildren(...nextFilters.childNodes);
    const settings = document.querySelector('.tabs a[href^="/settings"]');
    const nextSettings = incoming.querySelector('.tabs a[href^="/settings"]');
    if (settings && nextSettings) settings.href = nextSettings.href;
    const currentTimer = screen.querySelector(".timer");
    const updatedTimer = updated.querySelector(".timer");
    if (currentTimer && updatedTimer) updatedTimer.replaceWith(currentTimer);
    keepListFocus = keepListFocus && document.activeElement?.matches(".recipe-list a");
    screen.replaceWith(updated);
    for (const name of ["data-offline", "data-recipe-title"]) {
      if (incoming.body.hasAttribute(name)) document.body.setAttribute(name, incoming.body.getAttribute(name));
      else document.body.removeAttribute(name);
    }
    document.title = incoming.title;
    if (installPrompt) document.querySelectorAll("[data-install]").forEach((button) => button.hidden = false);
    activateOfflineControls();
    document.dispatchEvent(new Event("appview"));
    document.dispatchEvent(new Event("recipesupdated"));
    const heading = updated.querySelector("h1") || updated.querySelector(".collection-settings > summary");
    const restoredListFocus = restoreCollection(updated, keepListFocus);
    if (heading && !restoredListFocus) {
      heading.tabIndex = -1;
      heading.focus({preventScroll: true});
    }
    rememberRecipe();
    if (!historyMode) document.dispatchEvent(new Event("ui:view-ready"));
  }

  let folderImport;
  function watchFolderImport() {
    folderImport?.abort();
    const progress = document.querySelector("[data-folder-import]");
    if (!progress) return;

    folderImport = new AbortController();
    const {signal} = folderImport;
    const recipes = document.querySelector("[data-recipe-screen]");
    const renderedRevision = Number(progress.dataset.folderImport);
    const collectionURL = new URL(progress.dataset.collectionUrl, location.origin);

    async function check() {
      try {
        const status = await fetch("/import/status", {cache: "no-store", signal});
        if (status.ok && !status.redirected) {
          const {revision, active} = await status.json();
          if (signal.aborted) return;
          if (active || revision !== renderedRevision) {
            if (recipes) recipes.hidden = true;
            progress.hidden = false;
          }
          if (!active && !progress.hidden) {
            // Fetch the collection directly. A navigation request can return the
            // service worker's offline page if the connection drops.
            const response = await fetch(collectionURL, {cache: "no-store", signal});
            if (response.ok && !response.redirected) {
              const incoming = new DOMParser().parseFromString(await response.text(), "text/html");
              const refreshed = incoming.querySelector("[data-folder-import]");
              if (signal.aborted) return;
              if (refreshed?.hidden && incoming.querySelector("[data-recipe-screen] .collection")) {
                replaceView(incoming, collectionURL, "replace");
                return;
              }
            }
          }
        }
      } catch {
        // Keep showing the current view until the live collection is available.
      }
      if (!signal.aborted) setTimeout(check, 1000);
    }
    check();
  }

  document.addEventListener("appview", watchFolderImport);
  watchFolderImport();

  async function navigate(url, historyMode, keepListFocus = false) {
    document.dispatchEvent(new Event("appnavigation"));
    navigation?.abort();
    const request = new AbortController();
    navigation = request;
    try {
      const response = await fetch(url, {signal: request.signal, headers: {"X-Recipes-Navigation": "1"}});
      const incoming = new DOMParser().parseFromString(await response.text(), "text/html");
      if (!request.signal.aborted) replaceView(incoming, response.redirected ? new URL(response.url) : url, historyMode, keepListFocus);
    } catch (error) {
      if (error.name !== "AbortError") location.assign(url);
    }
  }

  document.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button || event.metaKey || event.shiftKey || event.altKey || event.ctrlKey) return;
    const link = event.target.closest("a[href]");
    if (!link || link.matches("[download], [target], [data-full-navigation]")) return;
    const url = new URL(link.href);
    if (url.origin !== location.origin || url.hash || !appPath.test(url.pathname)) return;
    event.preventDefault();
    if (!submitting) navigate(url, "push", event.detail === 0 && link.matches(".recipe-list a"));
  });

  document.addEventListener("change", (event) => {
    const url = event.target.matches("#grouping-choice")
      ? event.target.closest("[data-grouping-url]")?.dataset.groupingUrl
      : event.target.dataset?.groupingUrl;
    if (url) navigate(new URL(url, location.origin), "push");
  });

  window.addEventListener("popstate", () => {
    if (submitting || !appPath.test(location.pathname)) location.reload();
    else navigate(new URL(location.href), "");
  });

  document.addEventListener("submit", async (event) => {
    const form = event.target;
    const url = new URL(form.action);
    if (event.defaultPrevented || url.origin !== location.origin) return;
    // Cooking uses the shared shell, not the library's partial-update region.
    // Let its GET form navigate once instead of fetching and then navigating again.
    if (form.matches(".cook-form, [data-full-navigation]")) return;
    if (form.matches(".adapt-form")) {
      event.preventDefault();
      url.search = new URLSearchParams(new FormData(form, event.submitter));
      navigate(url, "push");
      return;
    }
    if (form.method !== "post") return;
    event.preventDefault();
    if (submitting) return;
    submitting = true;
    document.dispatchEvent(new Event("appnavigation"));
    navigation?.abort();
    const fields = new FormData(form, event.submitter);
    const body = form.enctype === "multipart/form-data" ? fields : new URLSearchParams(fields);
    const button = event.submitter;
    if (button) button.disabled = true;
    form.querySelector("[data-submit-error]")?.remove();
    try {
      const response = await fetch(url, {method: "POST", body});
      const incoming = new DOMParser().parseFromString(await response.text(), "text/html");
      if (!incoming.querySelector("#app-screen")) throw new Error("Unexpected response");
      if (response.ok && response.redirected && url.pathname.endsWith("/delete")) {
        const key = url.pathname.split("/")[2];
        worker.then((registration) => registration?.active?.postMessage({type: "forget", key}));
      }
      replaceView(incoming, response.redirected ? new URL(response.url) : new URL(location.href), "push");
    } catch {
      const notice = document.createElement("p");
      notice.dataset.submitError = "";
      notice.className = "notice error";
      notice.setAttribute("role", "alert");
      notice.textContent = root.lang === "de" ? "Die Anfrage konnte nicht bestätigt werden. Prüfe die Verbindung." :
        "The request could not be confirmed. Check your connection.";
      form.append(notice);
    } finally {
      if (button) button.disabled = false;
      submitting = false;
    }
  });

  rememberRecipe();
  showCopies();
})();
