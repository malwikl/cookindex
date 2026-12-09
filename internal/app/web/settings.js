(() => {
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
  // The library's existing client handles font size and its shortcuts.
  if (document.querySelector(".library")) return;
  const select = document.querySelector("#font-scale");
  select?.closest("[data-font-setting]")?.removeAttribute("hidden");
  let current = 100;
  function apply(value) {
    const scale = Number(value);
    if (scale < 80 || scale > 160 || scale % 10 !== 0) return;
    document.documentElement.style.fontSize = scale === 100 ? "" : scale + "%";
    current = scale;
    if (select) select.value = String(scale);
    try {
      if (scale === 100) localStorage.removeItem("myrecipes.fontScale");
      else localStorage.setItem("myrecipes.fontScale", String(scale));
    } catch {}
  }
  try { apply(localStorage.getItem("myrecipes.fontScale") || "100"); } catch { apply("100"); }
  select?.addEventListener("change", () => apply(select.value));
  document.addEventListener("keydown", (event) => {
    if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
        event.target.closest("input, textarea, select, [contenteditable]")) return;
    if (!["+", "-", "0"].includes(event.key)) return;
    event.preventDefault();
    apply(event.key === "0" ? 100 : current + (event.key === "+" ? 10 : -10));
  });
})();
