(() => {
  const materialKey = "cookindex.material";
  document.addEventListener("DOMContentLoaded", () => {
    const body = document.body;
    try {
      if (body.hasAttribute("data-offline") || body.hasAttribute("data-offline-home")) {
        const saved = localStorage.getItem(materialKey);
        if (saved) window.UI?.setAppearance(saved);
      } else {
        const appearance = body.classList.contains("opaque") ? "opaque"
          : body.classList.contains("more-translucent") ? "translucent" : "balanced";
        localStorage.setItem(materialKey, appearance);
      }
    } catch {}
  });
  document.addEventListener("ui:preference-preview", event => {
    if (event.target.id !== "material" || !navigator.onLine) return;
    const appearance = { "0": "translucent", "1": "balanced", "2": "opaque" };
    window.UI?.setAppearance(appearance[event.detail.value]);
  });

  document.addEventListener("change", event => {
    const form = event.target.closest("form[data-auto-submit]");
    if (form && event.target.matches("select")) form.requestSubmit();
  });
  const compact = document.querySelector("#compact-layout");
  compact?.closest("[data-compact-setting]")?.removeAttribute("hidden");
  function applyCompact(value) {
    if (value) document.body.dataset.density = "compact";
    else delete document.body.dataset.density;
    window.UI?.setCompact(value);
    if (compact) compact.checked = value;
  }
  try { applyCompact(localStorage.getItem("cookindex.compact") === "true"); } catch {}
  compact?.addEventListener("change", () => {
    applyCompact(compact.checked);
    try { localStorage.setItem("cookindex.compact", String(compact.checked)); } catch {}
  });
  addEventListener("storage", event => {
    if (event.key === "cookindex.compact") applyCompact(event.newValue === "true");
  });
  document.addEventListener("DOMContentLoaded", () => {
    window.UI?.configureTextScale({
      storageKey: "myrecipes.fontScale",
      control: "[data-font-scale], #font-scale",
      setting: "[data-font-setting]",
    });
  });
})();
