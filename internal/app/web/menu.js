(() => {
  let lifecycle;
  function init() {
    lifecycle?.abort();
    lifecycle = new AbortController();
    const {signal} = lifecycle;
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
