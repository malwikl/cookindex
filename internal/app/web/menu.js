(() => {
  let lifecycle;
  function init() {
    lifecycle?.abort();
    lifecycle = new AbortController();
    const {signal} = lifecycle;
    const folderProgress = document.querySelector("[data-folder-import]");
    if (folderProgress) {
      const recipes = document.querySelector("[data-recipe-screen]");
      const renderedRevision = Number(folderProgress.dataset.folderImport);
      async function checkFolderImport() {
        try {
          const response = await fetch("/import/status", {cache: "no-store", signal});
          if (response.ok && !response.redirected) {
            const {revision, active} = await response.json();
            if (signal.aborted) return;
            if (active) {
              if (recipes) recipes.hidden = true;
              folderProgress.hidden = false;
            } else if (revision !== renderedRevision || !folderProgress.hidden) {
              location.replace(folderProgress.dataset.collectionUrl);
              return;
            }
          }
        } catch {
          // Keep the last known view and retry if the connection drops.
        }
        if (!signal.aborted) setTimeout(checkFolderImport, 1000);
      }
      checkFolderImport();
    }
    for (const form of document.querySelectorAll("[data-import-form]")) {
      const progressBox = form.querySelector("[data-import-progress]");
      const progress = progressBox.querySelector("progress");
      const status = progressBox.querySelector("[data-import-status]");
      const button = form.querySelector("button");
      window.addEventListener("pageshow", (event) => {
        if (!event.persisted) return;
        button.disabled = false;
        progressBox.hidden = true;
        status.textContent = "";
      }, {signal});

      form.addEventListener("submit", (event) => {
        if (event.defaultPrevented || button.disabled) {
          event.preventDefault();
          return;
        }
        progress.removeAttribute("value");
        progress.hidden = false;
        progressBox.hidden = false;
        status.textContent = form.dataset.uploading || form.dataset.importing;
        button.disabled = true;

        // Link extraction renders its review or error page as the POST response.
        if (!form.dataset.uploading) return;
        event.preventDefault();
        const request = new XMLHttpRequest();
        const showFailure = () => {
          button.disabled = false;
          progress.hidden = true;
          status.textContent = form.dataset.failed;
        };
        request.open("POST", form.action);
        request.upload.addEventListener("progress", (upload) => {
          if (!upload.lengthComputable) return;
          progress.value = Math.round(upload.loaded / upload.total * 100);
          if (upload.loaded < upload.total) status.textContent = form.dataset.uploading;
        });
        request.upload.addEventListener("load", () => {
          progress.removeAttribute("value");
          status.textContent = form.dataset.importing;
        });
        request.addEventListener("load", () => {
          if (request.status >= 200 && request.status < 400 && request.responseURL) {
            location.assign(request.responseURL);
            return;
          }
          if (request.responseText.startsWith("<!doctype html>")) {
            document.open();
            document.write(request.responseText);
            document.close();
            return;
          }
          showFailure();
        });
        request.addEventListener("error", showFailure);
        request.send(new FormData(form));
      }, {signal});
    }
    const navigation = document.querySelector(".settings");
    const options = document.querySelector(".options-menu");
    const menus = [navigation, options, ...document.querySelectorAll(".recipe-actions .adapt")].filter(Boolean);
    if (!menus.length) return;

    function closeMenu(menu, restoreFocus = false) {
      menu.open = false;
      if (restoreFocus) menu.querySelector("summary").focus();
    }

    function preferenceURL(name, value) {
      const url = new URL(location.href);
      url.searchParams.set(name, value);
      return url;
    }

    const themeToggle = (options || navigation)?.querySelector(".theme-toggle");
    if (themeToggle) {
      const systemDark = matchMedia("(prefers-color-scheme: dark)");
      const themeRoot = document.documentElement;
      const state = themeToggle.getAttribute("role") === "switch" ? "aria-checked" : "aria-pressed";
      function updateThemeToggle() {
        const theme = themeRoot.dataset.theme;
        themeToggle.setAttribute(state, theme === "dark" || (theme === "auto" && systemDark.matches));
      }

      updateThemeToggle();
      themeToggle.hidden = false;
      systemDark.addEventListener("change", updateThemeToggle, {signal});
      themeToggle.addEventListener("click", async () => {
        const theme = themeToggle.getAttribute(state) === "true" ? "light" : "dark";
        const url = preferenceURL("theme", theme);
        themeRoot.dataset.theme = theme;
        updateThemeToggle();
        themeToggle.disabled = true;
        try {
          const response = await fetch(url, {redirect: "manual"});
          if (response.type !== "opaqueredirect") throw new Error("Theme preference was not saved");
        } catch {
          location.assign(url);
        } finally {
          themeToggle.disabled = false;
        }
      }, {signal});
    }

    options?.querySelector("[data-language-select]").addEventListener("change", (event) => {
      location.assign(preferenceURL("lang", event.target.value));
    }, {signal});

    document.addEventListener("click", (event) => {
      for (const menu of menus) {
        if (!menu.open) continue;
        if (event.target.closest(".hierarchy a") && menu === navigation) closeMenu(menu, true);
        else if (!menu.contains(event.target)) closeMenu(menu);
      }
    }, {signal});

    document.addEventListener("keydown", (event) => {
      if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const direction = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
      if (!direction || event.target.closest("input, textarea, select, [contenteditable]")) return;
      const menu = menus.find((menu) => menu.open && menu.contains(event.target));
      if (!menu) return;

      const trigger = menu.querySelector("summary");
      const entries = [...menu.querySelectorAll("summary, a[href], button, select, input, textarea")].filter((entry) => {
        if (entry === trigger || entry.matches(":disabled") || entry.tabIndex < 0 || !entry.getClientRects().length) return false;
        const closed = entry.closest("details:not([open])");
        return !closed || entry === closed.querySelector("summary");
      });
      if (!entries.length) return;

      const index = entries.indexOf(event.target);
      const next = index < 0 ? (direction > 0 ? 0 : entries.length - 1) :
        (index + direction + entries.length) % entries.length;
      event.preventDefault();
      entries[next].focus();
    }, {signal});

    document.addEventListener("keydown", (event) => {
      if (event.defaultPrevented || event.key !== "Escape" || document.querySelector(".timer[data-finished]")) return;
      const openMenu = menus.find((menu) => menu.open);
      if (!openMenu) return;
      event.preventDefault();
      closeMenu(openMenu, true);
    }, {signal});
  }
  init();
  document.addEventListener("appview", init);
})();
