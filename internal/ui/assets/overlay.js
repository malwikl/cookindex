// Corner-anchored overlays retain native disclosure/navigation semantics.
(() => {
  const overlays = [];
  let nextID = 0, frame;
  const viewport = () => ({
    left: window.visualViewport?.offsetLeft || 0, top: window.visualViewport?.offsetTop || 0,
    width: window.visualViewport?.width || innerWidth, height: window.visualViewport?.height || innerHeight
  });
  function position({trigger, panel, disclosure}) {
    const anchor = disclosure.hasAttribute("data-row-actions-menu") ? disclosure.closest("[data-row-id]")?.querySelector(".ui-swipeout-content") : trigger;
    const view = viewport(), rect = (anchor || trigger).getBoundingClientRect();
    const right = rect.left + rect.width / 2 > view.left + view.width / 2;
    const bottom = rect.top + rect.height / 2 > view.top + view.height / 2;
    const gap = 8;
    panel.style.maxWidth = `${Math.max(0, view.width - gap * 2)}px`;
    panel.style.maxHeight = `${Math.max(0, view.height - gap * 2)}px`;
    const box = {width: panel.offsetWidth, height: panel.offsetHeight};
    const left = Math.max(view.left + gap, Math.min(right ? rect.right - box.width : rect.left, view.left + view.width - box.width - gap));
    const top = Math.max(view.top + gap, Math.min(bottom ? rect.bottom - box.height : rect.top, view.top + view.height - box.height - gap));
    panel.style.left = `${left}px`;
    panel.style.top = `${top}px`;
    panel.style.right = "auto";
    panel.style.bottom = "auto";
    panel.style.transformOrigin = `${right ? "right" : "left"} ${bottom ? "bottom" : "top"}`;
    panel.dataset.overlayAnchor = `${bottom ? "bottom" : "top"}-${right ? "right" : "left"}`;
  }
  function schedule() {
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = undefined;
      for (const overlay of overlays) if (overlay.disclosure.open) position(overlay);
    });
  }
  function hide(panel) {
    if (panel.hidePopover && panel.matches(":popover-open")) panel.hidePopover();
  }
  for (const disclosure of document.querySelectorAll("details.popup, details[data-ui-popover]")) {
    const trigger = disclosure.querySelector(":scope > summary");
    const panel = disclosure.querySelector(":scope > [data-ui-popover-panel], :scope > ul, :scope > nav > ul");
    if (!trigger || !panel) continue;
    panel.classList.add("ui-overlay");
    if (panel.showPopover) panel.setAttribute("popover", "manual");
    if (!panel.id) {
      do { panel.id = `ui-overlay-${++nextID}`; } while (document.getElementById(panel.id) !== panel);
    }
    panel.tabIndex = -1;
    trigger.setAttribute("aria-controls", panel.id);
    trigger.setAttribute("aria-expanded", String(disclosure.open));
    const overlay = {disclosure, trigger, panel};
    overlays.push(overlay);
    function sync() {
      trigger.setAttribute("aria-expanded", String(disclosure.open));
      if (!disclosure.open) {
        hide(panel);
        return;
      }
      for (const other of overlays) {
        if (other !== overlay && other.disclosure.open && !other.disclosure.contains(disclosure)) {
          other.disclosure.open = false;
          hide(other.panel);
        }
      }
      if (panel.showPopover && !panel.matches(":popover-open")) panel.showPopover();
      position(overlay);
      // Move keyboard focus out of the now-covered trigger into its panel.
      (panel.querySelector("[autofocus], a[href], button:not(:disabled):not([hidden]), input:not(:disabled):not([type=hidden]), select:not(:disabled), summary") || panel).focus({preventScroll: true});
      if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
        panel.animate([{opacity: .4, transform: "scale(.94)"}, {opacity: 1, transform: "scale(1)"}],
          {duration: 180, easing: "cubic-bezier(.2,.8,.2,1)"});
      }
    }
    disclosure.addEventListener("toggle", sync);
    if (typeof ResizeObserver !== "undefined") new ResizeObserver(schedule).observe(panel);
    if (disclosure.open) sync();
  }
  document.addEventListener("pointerdown", (event) => {
    for (const {disclosure, panel} of overlays) {
      if (disclosure.open && !disclosure.contains(event.target)) {
        disclosure.open = false;
        hide(panel);
      }
    }
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || event.defaultPrevented) return;
    const overlay = overlays.find(({disclosure}) => disclosure.open && disclosure.contains(event.target));
    if (!overlay) return;
    event.preventDefault();
    overlay.disclosure.open = false;
    hide(overlay.panel);
    overlay.trigger.focus({preventScroll: true});
  });
  addEventListener("resize", schedule, {passive: true});
  addEventListener("scroll", schedule, {passive: true, capture: true});
  window.visualViewport?.addEventListener("resize", schedule);
  window.visualViewport?.addEventListener("scroll", schedule);
  document.fonts?.ready.then(schedule);
})();
