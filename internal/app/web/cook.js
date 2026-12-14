(() => {
  let lifecycle;
  function init() {
    lifecycle?.abort();
    lifecycle = new AbortController();
    const {signal} = lifecycle;
    const cook = document.querySelector("#cook");
    const timerTrigger = document.querySelector(".timer summary");
    if (cook) timerTrigger?.setAttribute("aria-keyshortcuts", "T");
    else timerTrigger?.removeAttribute("aria-keyshortcuts");

    document.addEventListener("keydown", (event) => {
      if (event.defaultPrevented || event.repeat || event.isComposing ||
          event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const key = event.key.toLowerCase();
      const editable = event.target.closest("input, textarea, select, [contenteditable]");
      if (editable && !editable.closest(".timer-form")) return;
      if (document.querySelector(".settings[open], .options-menu[open]")) return;

      let action;
      if (!cook && (key === "k" || key === "c")) {
        action = document.querySelector('.toolbar a[aria-keyshortcuts="K C"]');
      } else if (cook && (key === "f" || key === "v")) {
        action = document.querySelector("[data-ui-fullscreen]:not([hidden])");
      } else if (cook && key === "x") {
        action = document.querySelector(".cook-close, .toolbar-leading [data-ui-back]");
      }
      if (!action) return;
      event.preventDefault();
      action.click();
    }, {signal});

    if (!cook) return;
    cook.classList.add("ui-reading-view");
    // Saved offline pages may still contain the former navigation and page title.
    if (document.body.hasAttribute("data-offline")) {
      document.querySelector(".shell > .tabs")?.remove();
      const pageTitle = document.querySelector("main > .page-title");
      if (pageTitle) {
        document.body.dataset.title = "compact";
        pageTitle.classList.add("sr-only");
      }
    }
    const previousButton = cook.querySelector("#fullscreen");
    if (previousButton) {
      previousButton.setAttribute("data-ui-fullscreen", "");
      previousButton.classList.add("control");
      const actions = document.querySelector(".toolbar-actions");
      if (actions) {
        const previousHeader = previousButton.closest(".cook-header");
        actions.prepend(previousButton);
        previousHeader?.remove();
      }
    }
    cook.querySelectorAll(".ingredient:not(.ui-check-row)").forEach(row => row.classList.add("ui-check-row"));

    cook.querySelector("#instruction-scroll")?.classList.add("ui-viewport-reading-pane");
    const indicatorObservers = [];
    for (const pane of cook.querySelectorAll(".cook-scroll")) {
      const frame = pane.closest(".cook-scroll-frame");
      if (!frame) continue;
      const above = frame.querySelector(".more-above");
      const below = frame.querySelector(".more-below");
      const updateIndicators = () => {
        above.hidden = pane.scrollTop <= 1;
        below.hidden = pane.scrollHeight - pane.clientHeight - pane.scrollTop <= 1;
      };
      pane.addEventListener("scroll", updateIndicators, {passive: true, signal});
      const observer = new ResizeObserver(updateIndicators);
      observer.observe(pane);
      observer.observe(pane.querySelector(".cook-scroll-content"));
      indicatorObservers.push(observer);
      updateIndicators();
    }
    signal.addEventListener("abort", () => indicatorObservers.forEach((observer) => observer.disconnect()), {once: true});

    cook.addEventListener("keydown", (event) => {
      if (event.defaultPrevented || document.querySelector(".timer[open]") ||
          event.ctrlKey || event.altKey || event.metaKey || event.isComposing) return;
      const pane = event.target.closest(".cook-scroll");
      if (!pane) return;
      if (event.key === "ArrowUp" || event.key === "ArrowDown") {
        event.preventDefault();
        const step = Math.max(32, Math.round(pane.clientHeight * .15));
        pane.scrollBy(0, event.key === "ArrowUp" ? -step : step);
      } else if (event.target === pane && event.key === "Enter") {
        const control = [...pane.querySelectorAll("input[type=checkbox], .duration-action:not([hidden])")]
          .find((item) => item.getClientRects().length);
        if (control) {
          event.preventDefault();
          control.focus();
        }
      }
    }, {signal});

    const groups = [...cook.querySelectorAll("#steps .instruction-group")];
    const hasSections = groups.some(group => group.querySelector(":scope > h3"));
    const pages = [];
    for (const group of groups) {
      const list = group.querySelector(":scope > .instruction-list");
      if (!list) continue;

      const steps = [...list.querySelectorAll(":scope > li")];
      let number = list.start;
      for (const step of steps) {
        // Keep the original marker even when earlier list items are hidden.
        if (step.hasAttribute("value")) number = step.value;
        else step.value = number;
        number++;
      }
      const pageSize = hasSections ? steps.length : 3;
      for (let start = 0; start < steps.length; start += pageSize) {
        pages.push({group, steps: steps.slice(start, start + pageSize)});
      }
    }
    if (!pages.length) return;

    const controls = cook.querySelector("#step-controls");
    const prev = cook.querySelector("#prev");
    const next = cook.querySelector("#next");
    const progress = cook.querySelector("#step-progress");
    const instructions = cook.querySelector("#instruction-scroll");
    const format = (hasSections ? progress.dataset.sectionFormat : progress.dataset.pageFormat) ?? "{current} / {total}";
    // Older offline copies stored the controls after the scroll frame.
    const frame = instructions.closest(".cook-scroll-frame");
    if (frame?.nextElementSibling === controls) frame.before(controls);
    const allSteps = pages.flatMap(page => page.steps);
    let current = -1;

    function show(index) {
      const position = Math.max(0, Math.min(index, pages.length - 1));
      if (position === current) return;
      current = position;
      const page = pages[current];
      const visibleSteps = new Set(page.steps);
      for (const group of groups) group.hidden = group !== page.group;
      for (const step of allSteps) step.hidden = !visibleSteps.has(step);
      instructions.scrollTop = 0;
      progress.textContent = format.replace("{current}", current + 1).replace("{total}", pages.length);
      prev.disabled = current === 0;
      next.disabled = current === pages.length - 1;
    }

    controls.hidden = pages.length === 1;
    show(0);
    if (controls.hidden) return;
    prev.addEventListener("click", () => show(current - 1), {signal});
    next.addEventListener("click", () => show(current + 1), {signal});
    document.addEventListener("keydown", (event) => {
      if (event.defaultPrevented || document.querySelector(".timer[open]")) return;
      if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.target.closest("input, textarea, select, [contenteditable], details")) return;
      switch (event.key) {
        case "ArrowLeft": show(current - 1); break;
        case "ArrowRight": show(current + 1); break;
        case "Home": show(0); break;
        case "End": show(pages.length - 1); break;
        default: return;
      }
      event.preventDefault();
    }, {signal});
  }
  init();
  document.addEventListener("appview", init);
})();
