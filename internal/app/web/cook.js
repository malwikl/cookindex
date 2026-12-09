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
    // Saved offline pages may still contain the former navigation and cooking header.
    if (document.body.hasAttribute("data-offline")) {
      document.querySelector(".shell > .tabs")?.remove();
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
    const panes = [...cook.querySelectorAll(".cook-scroll")];
    const indicatorObservers = [];
    for (const pane of panes) {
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
      } else if (event.target === pane && event.key === "Tab") {
        const next = panes[panes.indexOf(pane) + (event.shiftKey ? -1 : 1)];
        if (next) {
          event.preventDefault();
          next.focus({preventScroll: true});
        }
      } else if (event.target === pane && event.key === "Enter") {
        const control = [...pane.querySelectorAll("input[type=checkbox], .duration-action:not([hidden])")]
          .find((item) => item.getClientRects().length);
        if (control) {
          event.preventDefault();
          control.focus();
        }
      }
    }, {signal});

    const steps = [...document.querySelectorAll("#steps li")];
    if (steps.length) {
      const groups = [...document.querySelectorAll("#steps .instruction-group")];
      const controls = document.querySelector("#step-controls");
      const prev = document.querySelector("#prev");
      const next = document.querySelector("#next");
      const progress = document.querySelector("#step-progress");
      const instructions = document.querySelector("#instruction-scroll");
      let current = -1;

      function show(index) {
        const position = Math.max(0, Math.min(index, steps.length - 1));
        if (position === current) return;
        current = position;
        instructions.scrollTop = 0;
        steps.forEach((step, position) => {
          step.hidden = position !== current;
        });
        const activeGroup = steps[current].closest(".instruction-group");
        groups.forEach((group) => {
          group.hidden = group !== activeGroup;
        });
        progress.textContent = progress.dataset.format.replace("{current}", current + 1).replace("{total}", steps.length);
        prev.disabled = current === 0;
        next.disabled = current === steps.length - 1;
      }

      controls.hidden = false;
      const stepContent = document.querySelector("#steps");
      stepContent.classList.add("single-step");
      stepContent.querySelectorAll(".instruction-list").forEach(list => list.classList.add("ui-list-unmarked"));
      show(0);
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
          case "End": show(steps.length - 1); break;
          default: return;
        }
        event.preventDefault();
      }, {signal});
    }
  }
  init();
  document.addEventListener("appview", init);
})();
