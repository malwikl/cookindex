// Opt-in document pull-to-refresh. Applications may replace reload via ui:refresh.
(() => {
  for (const root of document.querySelectorAll("[data-pull-to-refresh]")) {
    const indicator = root.querySelector("[data-refresh-status]");
    const button = root.querySelector("[data-refresh-button]");
    if (!indicator || !button) continue;
    const label = (name) => root.getAttribute(`data-refresh-${name}`) || "";
    let start = null, distance = 0, busy = false;
    const threshold = 64;
    function reset() {
      start = null;
      distance = 0;
      root.classList.remove("ui-refresh-pulling", "ui-refresh-ready", "ui-refresh-busy");
      root.style.removeProperty("--refresh-distance");
    }
    async function refresh() {
      if (busy || document.body.hasAttribute("data-reorder-mode")) return;
      busy = true;
      start = null;
      root.classList.remove("ui-refresh-pulling", "ui-refresh-ready");
      root.classList.add("ui-refresh-busy");
      root.style.setProperty("--refresh-distance", `${threshold}px`);
      indicator.textContent = label("busy");
      root.setAttribute("aria-busy", "true");
      button.disabled = true;
      let response;
      const event = new CustomEvent("ui:refresh", {
        bubbles: true, cancelable: true,
        detail: {respondWith(promise) {
          if (response !== undefined) throw new Error("ui:refresh already has a response");
          response = Promise.resolve(promise);
        }}
      });
      const reload = root.dispatchEvent(event);
      if (response === undefined && reload) {
        location.reload();
        return;
      }
      try {
        await response;
        indicator.textContent = "";
      } catch {
        indicator.textContent = label("error");
        root.classList.add("ui-refresh-error");
      } finally {
        busy = false;
        root.removeAttribute("aria-busy");
        button.disabled = false;
        reset();
      }
    }
    button.addEventListener("click", refresh);
    root.addEventListener("touchstart", (event) => {
      if (busy || document.body.hasAttribute("data-reorder-mode")) return;
      reset();
      if (event.touches.length !== 1 || window.scrollY > 0 ||
          event.target.closest("dialog, input, textarea, select, [contenteditable], [data-refresh-ignore]")) return;
      root.classList.remove("ui-refresh-error");
      const touch = event.touches[0];
      start = {x: touch.clientX, y: touch.clientY};
      distance = 0;
    }, {passive: true});
    root.addEventListener("touchmove", (event) => {
      if (!start) return;
      if (event.touches.length !== 1) { reset(); indicator.textContent = ""; return; }
      const touch = event.touches[0];
      const dx = touch.clientX - start.x, dy = touch.clientY - start.y;
      if (!root.classList.contains("ui-refresh-pulling")) {
        if (dy < -8 || Math.abs(dx) > 10 && Math.abs(dx) >= Math.abs(dy)) { reset(); return; }
        if (dy < 10 || dy < Math.abs(dx) * 1.25) return;
        if (window.scrollY > 0 || !event.cancelable) { reset(); return; }
      }
      if (event.cancelable) event.preventDefault();
      distance = Math.min(96, Math.max(0, dy * .5));
      root.classList.add("ui-refresh-pulling");
      root.classList.toggle("ui-refresh-ready", distance >= threshold);
      root.style.setProperty("--refresh-distance", `${distance}px`);
      const message = distance >= threshold ? label("release") : label("pull");
      if (indicator.textContent !== message) indicator.textContent = message;
    }, {passive: false});
    root.addEventListener("touchend", () => {
      if (!start) return;
      if (distance >= threshold) refresh();
      else { reset(); indicator.textContent = ""; }
    }, {passive: true});
    root.addEventListener("touchcancel", () => {
      if (!busy) { reset(); indicator.textContent = ""; }
    }, {passive: true});
  }
})();
