// Bidirectional swipeouts enhance native links and actions, never submit forms.
(() => {
  let openRow = null;
  const panels = row => [...row.querySelectorAll("[data-swipeout-actions]")];
  const sideOf = panel => panel.dataset.swipeoutSide === "left" ? "left" : "right";
  function setOpen(row, side = null) {
    if (side && openRow && openRow !== row) setOpen(openRow);
    const active = panels(row).find(panel => sideOf(panel) === side);
    row.classList.toggle("ui-swipeout-open", !!active);
    row.classList.remove("ui-swipeout-dragging", "ui-swipeout-overswipe-ready");
    row.style.removeProperty("--swipeout-offset");
    row.style.removeProperty("--swipeout-distance");
    row.style.removeProperty("--swipeout-progress");
    row.style.setProperty("--swipeout-open-offset", `${active ? active.offsetWidth * (side === "left" ? 1 : -1) : 0}px`);
    row.dataset.swipeoutOpen = active ? side : "";
    for (const panel of panels(row)) {
      panel.toggleAttribute("data-swipeout-active", panel === active);
      panel.inert = panel !== active;
      panel.setAttribute("aria-hidden", String(panel !== active));
    }
    if (active) openRow = row;
    else if (openRow === row) openRow = null;
  }
  for (const row of document.querySelectorAll("[data-swipeout]")) {
    const actions = panels(row);
    if (!actions.length) continue;
    const panelFor = side => actions.find(panel => sideOf(panel) === side);
    let start, suppressClick = false;
    function suppress() {
      suppressClick = true;
      setTimeout(() => { suppressClick = false; }, 500);
    }
    row.addEventListener("ui:row-actions", () => { start = null; setOpen(row); suppress(); });
    row.addEventListener("dragstart", event => {
      if (event.target.closest(".ui-swipeout-content")) event.preventDefault();
    });
    row.addEventListener("pointerdown", event => {
      if (row.closest("[data-reordering]")) return;
      if (event.isPrimary === false) { start = null; return; }
      if (event.button !== 0 || event.target.closest("dialog, details, button, input, select, [data-reorder-handle]")) return;
      start = {x: event.clientX, y: event.clientY,
        base: parseFloat(row.style.getPropertyValue("--swipeout-open-offset")) || 0,
        widths: Object.fromEntries(actions.map(panel => [sideOf(panel), panel.offsetWidth])), dragging: false};
    });
    row.addEventListener("pointermove", event => {
      if (!start) return;
      const dx = event.clientX - start.x, dy = event.clientY - start.y;
      if (!start.dragging) {
        if (Math.abs(dy) > 10 && Math.abs(dy) >= Math.abs(dx)) { start = null; return; }
        if (Math.abs(dx) < 10 || Math.abs(dx) <= Math.abs(dy)) return;
        start.dragging = true;
        row.dispatchEvent(new Event("ui:swipe-start"));
        if (openRow && openRow !== row) setOpen(openRow);
        row.setPointerCapture(event.pointerId);
        row.classList.add("ui-swipeout-dragging");
      }
      event.preventDefault();
      const raw = start.base + dx, side = raw > 0 ? "left" : "right", panel = panelFor(side);
      const width = start.widths[side] || 1;
      const distance = panel ? Math.min(Math.abs(raw), Math.max(width * 1.5, row.clientWidth)) : 0;
      row.style.setProperty("--swipeout-offset", `${distance * (side === "left" ? 1 : -1)}px`);
      row.style.setProperty("--swipeout-distance", `${distance}px`);
      row.style.setProperty("--swipeout-progress", String(Math.min(1, distance / width)));
      for (const actionPanel of actions) actionPanel.toggleAttribute("data-swipeout-active", actionPanel === panel);
      row.classList.toggle("ui-swipeout-overswipe-ready",
        !!panel?.querySelector("[data-swipeout-overswipe]") && distance >= Math.max(180, width * 1.2));
    });
    row.addEventListener("pointerup", event => {
      if (!start) return;
      const dx = event.clientX - start.x, offset = start.base + dx;
      const side = offset > 0 ? "left" : "right", panel = panelFor(side);
      const width = start.widths[side] || 1, dragging = start.dragging;
      start = null;
      if (!dragging) return;
      const overswipe = panel?.querySelector("[data-swipeout-overswipe]");
      if (overswipe && Math.sign(dx) === Math.sign(offset) && Math.abs(offset) >= Math.max(180, width * 1.2)) {
        setOpen(row);
        overswipe.click();
      } else setOpen(row, panel && Math.abs(offset) > width / 2 ? side : null);
      suppress();
    });
    row.addEventListener("pointercancel", () => { start = null; setOpen(row, row.dataset.swipeoutOpen || null); });
    row.addEventListener("click", event => {
      if (!suppressClick || !event.isTrusted) return;
      suppressClick = false;
      event.preventDefault();
      event.stopPropagation();
    }, true);
    row.addEventListener("keydown", event => {
      if (row.closest("[data-reordering]")) return;
      if (event.target !== row.querySelector("[data-swipeout-fallback]") || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const side = event.key === "ArrowRight" ? "left" : event.key === "ArrowLeft" ? "right" : null;
      if (!side || !panelFor(side)) return;
      event.preventDefault();
      setOpen(row, side);
      panelFor(side).querySelector("button, a[href]")?.focus();
    });
    for (const panel of actions) panel.addEventListener("click", event => {
      const button = event.target.closest("[data-swipeout-target]");
      setOpen(row);
      if (!button) return;
      const target = row.querySelector(button.dataset.swipeoutTarget);
      if (!target) return;
      if (target.hasAttribute("data-ui-dialog") && !target.dispatchEvent(new CustomEvent("ui:dialog-open", {
        cancelable: true, detail: {returnFocus: row.querySelector("[data-swipeout-fallback]")}
      }))) return;
      for (let parent = target; parent && parent !== row; parent = parent.parentElement) {
        if (parent.tagName === "DETAILS") parent.open = true;
      }
      (target.matches("details") ? target.querySelector("summary") : target)?.focus();
    });
  }
  document.addEventListener("pointerdown", event => {
    if (openRow && !openRow.contains(event.target)) setOpen(openRow);
  });
  document.addEventListener("keydown", event => {
    if (event.defaultPrevented || event.key !== "Escape" || !openRow) return;
    const row = openRow;
    setOpen(row);
    row.querySelector("[data-swipeout-fallback]")?.focus();
  });
})();
