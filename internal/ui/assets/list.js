// List interaction only: applications own persistence through ui:reorder.
(() => {
  for (const list of document.querySelectorAll(".ui-list")) {
    const rows = () => [...list.children].filter(row => row.hasAttribute("data-row-id"));
    let press, origin, drag, blockedRow, busy = false;
    const clearPress = () => { clearTimeout(press); press = null; origin = null; };
    const motions = new WeakMap();
    function reflow(change, exclude) {
      const before = new Map(rows().filter(row => row !== exclude).map(row => [row, row.getBoundingClientRect().top]));
      change();
      if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
      for (const [row, top] of before) {
        motions.get(row)?.cancel();
        const distance = top - row.getBoundingClientRect().top;
        if (Math.abs(distance) < 1) continue;
        motions.set(row, row.animate([{transform: `translateY(${distance}px)`}, {transform: "translateY(0)"}],
          {duration: 200, easing: "cubic-bezier(.2,.8,.2,1)"}));
      }
    }
    function beginDrag(row, point) {
      const box = row.getBoundingClientRect();
      const placeholder = document.createElement("li");
      placeholder.className = "ui-reorder-placeholder";
      placeholder.setAttribute("aria-hidden", "true");
      placeholder.style.height = `${box.height}px`;
      row.before(placeholder);
      drag = {row, before: rows(), pointerId: point.pointerId, y: point.y ?? point.clientY, placeholder};
      row.style.setProperty("--reorder-left", `${box.left}px`);
      row.style.setProperty("--reorder-top", `${box.top}px`);
      row.style.setProperty("--reorder-width", `${box.width}px`);
      row.classList.add("ui-reorder-dragging");
      list.setPointerCapture(point.pointerId);
    }
    function finishDrag(cancel = false) {
      if (!drag) return;
      const previous = drag, top = previous.row.getBoundingClientRect().top;
      drag = null;
      reflow(() => {
        list.insertBefore(previous.row, previous.placeholder);
        previous.placeholder.remove();
        previous.row.classList.remove("ui-reorder-dragging");
        for (const name of ["left", "top", "width", "offset"]) previous.row.style.removeProperty(`--reorder-${name}`);
        if (cancel) for (const row of previous.before) list.append(row);
      }, previous.row);
      if (!cancel) {
        const distance = top - previous.row.getBoundingClientRect().top;
        if (Math.abs(distance) > 1 && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
          previous.row.animate([{transform: `translateY(${distance}px)`}, {transform: "translateY(0)"}],
            {duration: 200, easing: "cubic-bezier(.2,.8,.2,1)"});
        }
        commit(previous.before);
      }
    }
    const announce = text => {
      const status = document.getElementById(list.dataset.reorderStatus);
      if (status) status.textContent = text || "";
    };
    function edit(on) {
      if (on && !list.hasAttribute("data-reorderable")) return;
      list.toggleAttribute("data-reordering", on);
      document.body.toggleAttribute("data-reorder-mode", !!document.querySelector("[data-reorderable][data-reordering]"));
      for (const handle of list.querySelectorAll("[data-reorder-handle]")) handle.hidden = !on;
      for (const link of list.querySelectorAll("[data-swipeout-fallback]")) {
        if (on) link.setAttribute("aria-disabled", "true");
        else link.removeAttribute("aria-disabled");
      }
      for (const done of document.querySelectorAll("[data-reorder-done]")) {
        if (done.dataset.reorderDone === list.id) done.hidden = !on;
      }
      list.dispatchEvent(new CustomEvent("ui:reorder-mode", {bubbles: true, detail: {editing: on, list}}));
    }
    function actions(row, fromPress = false) {
      const point = origin;
      clearPress();
      blockedRow = row;
      if (list.hasAttribute("data-reordering") && !fromPress) return;
      if (fromPress && list.dataset.longpress === "reorder" && list.hasAttribute("data-reorderable")) {
        row.dispatchEvent(new Event("ui:row-actions"));
        edit(true);
        if (point) beginDrag(row, point);
        return;
      }
      const menu = row.querySelector("[data-row-actions-menu]");
      if (!menu) return;
      row.dispatchEvent(new Event("ui:row-actions"));
      menu.open = true;
    }
    async function commit(before) {
      const after = rows();
      if (before.every((row, i) => row === after[i])) return;
      busy = true;
      list.setAttribute("aria-busy", "true");
      for (const done of document.querySelectorAll("[data-reorder-done]")) {
        if (done.dataset.reorderDone === list.id) done.disabled = true;
      }
      let response;
      const event = new CustomEvent("ui:reorder", {bubbles: true, cancelable: true, detail: {
        ids: after.map(row => row.dataset.rowId), previousIds: before.map(row => row.dataset.rowId),
        respondWith(promise) {
          if (response !== undefined) throw new Error("ui:reorder already has a response");
          response = Promise.resolve(promise);
        }
      }});
      const accepted = list.dispatchEvent(event);
      try {
        if (!accepted && response === undefined) throw new Error("Reorder cancelled");
        await response;
        announce(list.dataset.reorderSaved);
      } catch {
        reflow(() => { for (const row of before) list.append(row); });
        announce(list.dataset.reorderError);
      } finally {
        busy = false;
        list.removeAttribute("aria-busy");
        for (const done of document.querySelectorAll("[data-reorder-done]")) {
          if (done.dataset.reorderDone === list.id) done.disabled = false;
        }
      }
    }
    list.addEventListener("pointerdown", event => {
      clearPress();
      blockedRow = null;
      const row = event.target.closest("[data-row-id]");
      if (!row || event.button !== 0 || !event.isPrimary || busy) return;
      const handle = event.target.closest("[data-reorder-handle]");
      if (handle && list.hasAttribute("data-reordering")) {
        event.preventDefault();
        beginDrag(row, event);
        return;
      }
      if (event.target.closest("button, input, select, textarea, details, dialog")) return;
      origin = {x: event.clientX, y: event.clientY, pointerId: event.pointerId};
      press = setTimeout(() => actions(row, true), 500);
    });
    list.addEventListener("pointermove", event => {
      if (origin && Math.hypot(event.clientX - origin.x, event.clientY - origin.y) > 8) clearPress();
    });
    list.addEventListener("ui:swipe-start", clearPress, true);
    list.addEventListener("pointerup", clearPress);
    list.addEventListener("pointercancel", clearPress);
    list.addEventListener("contextmenu", event => {
      const row = event.target.closest("[data-row-id]");
      if (!row?.querySelector("[data-row-actions-menu]") || event.target.closest("input, textarea")) return;
      event.preventDefault();
      actions(row);
    });
    list.addEventListener("keydown", event => {
      if (event.key === "Escape" && drag) { event.preventDefault(); finishDrag(true); return; }
      const row = event.target.closest("[data-row-id]");
      if (!row) return;
      if (event.key === "ContextMenu" || event.shiftKey && event.key === "F10") {
        event.preventDefault();
        actions(row);
      }
      if (!event.target.matches("[data-reorder-handle]") || busy) return;
      const before = rows(), index = before.indexOf(row);
      const next = event.key === "ArrowUp" ? index - 1 : event.key === "ArrowDown" ? index + 1 :
        event.key === "Home" ? 0 : event.key === "End" ? before.length - 1 : index;
      if (event.key === "Escape") { edit(false); row.querySelector("[data-swipeout-fallback]")?.focus(); }
      if (next === index || next < 0 || next >= before.length) return;
      event.preventDefault();
      reflow(() => list.insertBefore(row, next < index ? before[next] : before[next].nextSibling));
      event.target.focus({preventScroll: true});
      commit(before);
    });
    list.addEventListener("click", event => {
      if (!event.target.closest("[data-reorder-start]")) return;
      edit(true);
      const menu = event.target.closest("details");
      if (menu) menu.open = false;
      event.target.closest("[data-row-id]")?.querySelector("[data-reorder-handle]")?.focus();
    });
    list.addEventListener("click", event => {
      if (list.hasAttribute("data-reordering") && event.target.closest("[data-swipeout-fallback]")) {
        event.preventDefault();
        return;
      }
      if (!blockedRow || !event.isTrusted || !blockedRow.contains(event.target) || !event.target.closest(".ui-swipeout-content")) return;
      blockedRow = null;
      event.preventDefault();
      event.stopPropagation();
    }, true);
    document.addEventListener("pointermove", event => {
      if (!drag || drag.pointerId !== event.pointerId) return;
      event.preventDefault();
      drag.row.style.setProperty("--reorder-offset", `${event.clientY - drag.y}px`);
      const target = document.elementFromPoint(event.clientX, event.clientY)?.closest("[data-row-id]");
      if (target && target.parentElement === list && target !== drag.row) {
        const box = target.getBoundingClientRect();
        reflow(() => list.insertBefore(drag.placeholder, event.clientY < box.top + box.height / 2 ? target : target.nextSibling), drag.row);
      }
      if (event.clientY < 48) scrollBy(0, -12);
      else if (event.clientY > innerHeight - 48) scrollBy(0, 12);
    }, {passive: false});
    document.addEventListener("pointerup", event => {
      if (!drag || drag.pointerId !== event.pointerId) return;
      finishDrag();
    });
    document.addEventListener("pointercancel", () => {
      finishDrag(true);
    });
    document.addEventListener("scroll", clearPress, {passive: true});
    document.addEventListener("click", event => {
      if (event.target.closest("[data-reorder-done]")?.dataset.reorderDone === list.id && !busy) edit(false);
    });
  }
  document.addEventListener("click", event => {
    const button = event.target.closest("[data-list-density]");
    if (!button) return;
    const list = document.getElementById(button.dataset.listDensity);
    if (!list) return;
    const dense = list.dataset.density !== "dense";
    list.dataset.density = dense ? "dense" : "";
    button.setAttribute("aria-pressed", String(dense));
  });
})();
