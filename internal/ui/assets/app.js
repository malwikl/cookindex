const toolbar = document.querySelector(".toolbar") || document.createElement("div");
const search = toolbar.querySelector(".search");
document.documentElement.classList.add("js");

// Open the native picker from the whole field, not just its small indicator.
// Older browsers retain their default date/time input behavior.
document.addEventListener("click", event => {
  const input = event.target.closest(".field input[type=date], .field input[type=time]");
  if (!input || input.disabled || input.readOnly || !input.showPicker) return;
  try { input.showPicker(); } catch { /* Native input remains usable. */ }
});

// Keep navigation anchored while the large title hands off to its compact
// counterpart. Only opacity/transform change: never animate backdrop blur.
const shell = toolbar.closest(".shell") || toolbar;
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
let tabSizeAnimation;
function previewTabLabels(show) {
  if (document.body.hasAttribute("data-tab-labels-hidden") === !show) return;
  const bar = document.querySelector(".tabs");
  const before = bar?.getBoundingClientRect();
  tabSizeAnimation?.cancel();
  document.body.toggleAttribute("data-tab-labels-hidden", !show);
  const after = bar?.getBoundingClientRect();
  if (bar && before && after && !reducedMotion.matches) {
    tabSizeAnimation = bar.animate([
      { inlineSize: `${before.width}px`, blockSize: `${before.height}px` },
      { inlineSize: `${after.width}px`, blockSize: `${after.height}px` },
    ], { duration: 220, easing: "cubic-bezier(.2,.8,.2,1)" });
  }
  scheduleHeader();
}
let headerFrame;
let headerLayoutChanged = true;
const clampProgress = value => Math.max(0, Math.min(1, value));
function fitToolbarActions() {
  if (toolbar.hasAttribute("data-ui-toolbar")) return;
  // Measure the full action group first so expanding the viewport can restore it.
  toolbar.removeAttribute("data-actions-overflow");
  const compactTitle = toolbar.querySelector(".toolbar-title");
  const priority = toolbar.querySelector(".priority");
  if (!compactTitle || !priority || !priority.getClientRects().length) return;
  const label = compactTitle.querySelector("span");
  const budget = Math.min(label.scrollWidth, parseFloat(getComputedStyle(compactTitle).fontSize) * 10);
  const needsOverflow = search?.open ?
    search.clientWidth < parseFloat(getComputedStyle(toolbar).fontSize) * 10 :
    compactTitle.clientWidth < budget;
  const focusedAction = priority.contains(document.activeElement);
  toolbar.toggleAttribute("data-actions-overflow", needsOverflow);
  if (needsOverflow && focusedAction) toolbar.querySelector(".more summary")?.focus();
}
function updateHeader() {
  headerFrame = undefined;
  if (headerLayoutChanged) {
    headerLayoutChanged = false;
    fitToolbarActions();
  }
  const title = document.querySelector("main > .page-title");
  if (!title) return;
  const headerBox = shell.getBoundingClientRect();
  document.documentElement.style.setProperty("--header-height", `${headerBox.height}px`);
  // Master/detail is an opt-in framework layout. Its independent scroll panes
  // extend behind compact chrome so the soft scroll edge has content to sample.
  document.body.toggleAttribute("data-ui-header-underlap",
    document.body.dataset.title === "compact" && matchMedia("(min-width: 62.5rem)").matches &&
    !!document.querySelector("main .ui-master-detail"));
  const toolbarBox = toolbar.getBoundingClientRect();
  const tabs = shell.querySelector(".tabs");
  const titleEdge = tabs && getComputedStyle(tabs).position === "static" ?
    Math.max(toolbarBox.bottom, tabs.getBoundingClientRect().bottom) : toolbarBox.bottom;
  const titleBox = title.getBoundingClientRect();
  const compact = document.body.dataset.title === "compact";
  // Measure the actual occluding navigation edge, not the shell's padding or
  // bottom-fixed mobile tabs. In-flow desktop tabs do occlude the large title.
  const progress = compact ? 1 :
    clampProgress((titleEdge - titleBox.top) / Math.max(titleBox.height, 1));
  const titleProgress = reducedMotion.matches ? Number(progress >= .5) : progress;
  // Build the material before the title enters the toolbar, with a range that
  // follows text size instead of a fixed 32px scroll threshold.
  const edgeProgress = clampProgress(Math.max(0, scrollY) /
    Math.max(compact ? toolbarBox.height : titleBox.height, 1));
  const root = document.documentElement;
  root.style.setProperty("--title-progress", titleProgress);
  root.style.setProperty("--title-offset", reducedMotion.matches ? "0px" : `${(1 - progress) * 8}px`);
  root.style.setProperty("--header-progress", reducedMotion.matches ? Number(edgeProgress > 0) : edgeProgress);
  root.style.setProperty("--header-clearance", `${headerBox.height + 32}px`);
  shell.toggleAttribute("data-scrolled", edgeProgress >= 1);
}
function scheduleHeader() {
  if (headerFrame === undefined) headerFrame = requestAnimationFrame(updateHeader);
}
function scheduleHeaderLayout() {
  headerLayoutChanged = true;
  scheduleHeader();
}
addEventListener("scroll", scheduleHeader, { passive: true });
addEventListener("resize", scheduleHeaderLayout, { passive: true });
addEventListener("pageshow", scheduleHeaderLayout);
addEventListener("pagereveal", scheduleHeaderLayout);
document.addEventListener("appview", scheduleHeaderLayout);
search?.addEventListener("toggle", scheduleHeaderLayout);
document.fonts?.ready.then(scheduleHeaderLayout);
document.fonts?.addEventListener("loadingdone", scheduleHeaderLayout);
reducedMotion.addEventListener("change", scheduleHeader);
if (typeof ResizeObserver !== "undefined") {
  const headerObserver = new ResizeObserver(scheduleHeaderLayout);
  headerObserver.observe(shell);
  headerObserver.observe(toolbar);
  const title = document.querySelector("main > .page-title");
  if (title) headerObserver.observe(title);
}
updateHeader();

function closePopup(popup, restoreFocus = false) {
  popup.open = false;
  if (restoreFocus) popup.querySelector("summary").focus();
}

document.addEventListener("click", event => {
  const link = event.target.closest("a");
  if (link?.matches("[data-clear-search]")) rememberFocus("search");
  for (const popup of toolbar.querySelectorAll(".popup[open]")) {
    if (!popup.contains(event.target)) closePopup(popup);
  }
  if (search?.open && !search.contains(event.target)) search.open = false;
});

toolbar.addEventListener("keydown", event => {
  const popup = event.target.closest("details[open]");
  if (event.key === "Escape" && popup) {
    event.preventDefault();
    closePopup(popup, true);
  }
});

function rememberFocus(name) {
  try { sessionStorage.setItem("ui-return-focus", name); } catch { /* Storage is optional. */ }
}

function restoreFocus() {
  let name;
  try {
    name = sessionStorage.getItem("ui-return-focus");
    sessionStorage.removeItem("ui-return-focus");
  } catch { return; }
  if (name === "search") search?.querySelector("summary").focus();
  if (name === "sheet-trigger") {
    const action = toolbar.querySelector(".priority [data-sheet]");
    if (action?.getClientRects().length) action.focus();
    else toolbar.querySelector(".more summary")?.focus();
  }
}

restoreFocus();

if (search) {
  const summary = search.querySelector("summary");
  const form = search.querySelector("form");
  const input = form.querySelector("input[type=search]");
  const clear = form.querySelector(".search-clear");
  const status = form.querySelector("[data-search-status]");
  let timer;
  let request;
  // Pointer focus changes happen before click. Collapsing the search at that
  // point moves the intended target and can swallow the first click. Let the
  // document click handler dismiss it after the target receives the click.
  let pointerDown = false;
  document.addEventListener("pointerdown", () => { pointerDown = true; }, true);
  for (const type of ["pointerup", "pointercancel"]) {
    document.addEventListener(type, () => { pointerDown = false; }, true);
  }
  window.addEventListener("blur", () => { pointerDown = false; });
  summary.addEventListener("click", () => {
    if (!search.open) requestAnimationFrame(() => { if (search.open) input.focus(); });
  });
  search.addEventListener("focusout", () => {
    if (pointerDown) return;
    requestAnimationFrame(() => {
      if (!search.contains(document.activeElement)) {
        search.open = false;
        clearTimeout(timer);
        request?.abort();
      }
    });
  });

  async function update(url) {
    request?.abort();
    const controller = new AbortController();
    request = controller;
    try {
      const response = await fetch(url, { signal: controller.signal, cache: "no-store" });
      if (!response.ok) return;
      const page = new DOMParser().parseFromString(await response.text(), "text/html");
      if (controller.signal.aborted || document.activeElement !== input || !page.querySelector(".search")) return;
      for (const selector of search.dataset.targets.split(";").filter(Boolean)) {
        const replacement = page.querySelector(selector);
        const current = document.querySelector(selector);
        if (replacement && current && !current.contains(document.activeElement)) current.replaceWith(replacement);
      }
      registerForms();
      window.UIPresentations?.enhance();
      scheduleHeader();
      history.replaceState(null, "", url);
      if (search.dataset.countSelector) {
        const count = document.querySelectorAll(search.dataset.countSelector).length;
        search.dispatchEvent(new CustomEvent("ui:search-results", { bubbles: true, detail: { count, status } }));
      }
      form.querySelector("[data-submit-status]")?.remove();
    } catch (error) {
      if (!controller.signal.aborted) showStatus(form, "Live search is unavailable. Use Search to try again.");
    }
  }

  input.addEventListener("input", () => {
    clear.hidden = !input.value;
    if (!search.dataset.targets) return;
    clearTimeout(timer);
    request?.abort();
    const url = new URL(form.action);
    url.search = new URLSearchParams(new FormData(form));
    timer = setTimeout(() => update(url), 230);
  });
  search.addEventListener("click", event => {
    if (!search.dataset.targets) return;
    if (event.target.closest("a") !== clear || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    clearTimeout(timer);
    request?.abort();
    input.value = "";
    clear.hidden = true;
    input.focus();
    update(clear.href);
  });
}

function showStatus(form, message) {
  let status = form.querySelector("[data-submit-status]");
  if (!status) {
    status = document.createElement("span");
    status.dataset.submitStatus = "";
    status.className = "message";
    status.setAttribute("role", "status");
    form.append(status);
  }
  status.textContent = message;
}

document.addEventListener("submit", event => {
  const form = event.target;
  if (event.defaultPrevented) return;
  if (form.method !== "post") return;
  if (!navigator.onLine || form.dataset.pending) {
    event.preventDefault();
    if (!navigator.onLine) showStatus(form, "You’re offline. Reconnect and try again.");
    return;
  }
  form.dataset.pending = "yes";
  showStatus(form, "Working…");
});

// Preference controls save independently. The server remains authoritative.
for (const form of document.querySelectorAll(".preference")) {
  const control = form.querySelector("input, select");
  const isSwitch = control.matches("[role=switch]");
  const valueOf = input => isSwitch ? input.checked : input.value;
  let committed = valueOf(control);
  function preview(value) {
    if (control.matches("[type=range]")) {
      control.setAttribute("aria-valuetext", value);
      for (const stop of form.querySelectorAll(".slider-stops [data-value]")) {
        stop.toggleAttribute("data-active", stop.dataset.value === value);
        if (stop.dataset.value === value) control.setAttribute("aria-valuetext", stop.textContent);
      }
    }
    control.dispatchEvent(new CustomEvent("ui:preference-preview", { bubbles: true, detail: { value } }));
  }
  preview(committed);
  control.addEventListener("input", () => preview(valueOf(control)));
  control.addEventListener("change", async () => {
    const status = form.querySelector("[role=status]");
    const data = new FormData(form);
    let confirmation;
    form.dispatchEvent(new CustomEvent("ui:preference-save", {
      bubbles: true,
      detail: { data, control, respondWith(promise) { confirmation = Promise.resolve(promise); } },
    }));
    if (!confirmation) { form.requestSubmit(); return; }
    control.disabled = true;
    form.setAttribute("aria-busy", "true");
    form.dataset.state = "saving";
    status.textContent = "Saving…";
    try {
      await confirmation;
      committed = valueOf(control);
      preview(committed);
      control.removeAttribute("data-failed");
      form.dataset.state = "saved";
      status.textContent = "Saved.";
    } catch {
      if (isSwitch) control.checked = committed;
      else control.value = committed;
      preview(committed);
      control.dataset.failed = "";
      form.dataset.state = "error";
      status.textContent = "Could not save. Your previous setting was restored. Try again.";
    } finally {
      control.disabled = false;
      form.removeAttribute("aria-busy");
    }
  });
}

for (const field of document.querySelectorAll(".field-range")) {
  const input = field.querySelector("input");
  const output = field.querySelector("output");
  output.textContent = input.value;
  input.after(output);
  input.addEventListener("input", () => { output.textContent = input.value; });
}

const initialValues = new WeakMap();
function signature(form) {
  return JSON.stringify([...new FormData(form)]);
}
function registerForms() {
  for (const form of document.querySelectorAll("form[data-editable]")) {
    if (!initialValues.has(form)) initialValues.set(form, signature(form));
  }
}
registerForms();
function isDirty(form) {
  return form && initialValues.has(form) && signature(form) !== initialValues.get(form) && !form.dataset.pending;
}
function confirmDiscard(form) {
  return !isDirty(form) || window.confirm("Discard your unsaved changes?");
}
document.addEventListener("click", async event => {
  const link = event.target.closest("a[href]");
  if (!link || link.matches("[data-sheet], [data-cancel]") && link.closest("dialog") ||
      link.matches("[data-sheet]") && document.querySelector("dialog[data-ui-sheet]") ||
      link.hash && link.pathname === location.pathname || event.defaultPrevented ||
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || link.target || link.hasAttribute("download")) return;
  const form = [...document.querySelectorAll("form[data-editable]")].find(isDirty);
  if (form) {
    if (!window.UIPresentations) {
      if (!confirmDiscard(form)) event.preventDefault();
      else initialValues.set(form, signature(form));
      return;
    }
    event.preventDefault();
    if (await window.UIPresentations.confirmDiscard()) {
      initialValues.set(form, signature(form));
      location.assign(link.href);
    }
  }
});
document.addEventListener("ui:form-committed", event => {
  initialValues.set(event.target, signature(event.target));
});
window.addEventListener("beforeunload", event => {
  if ([...document.querySelectorAll("form[data-editable]")].some(isDirty)) {
    event.preventDefault();
    event.returnValue = "";
  }
});
document.querySelector("main form[data-editable] [data-error-summary]")?.focus();

// Applications choose values and persistence; the framework owns appearance.
window.UI = Object.freeze({
  configureTextScale,
  openDialog(id) { return window.UIPresentations?.open(document.getElementById(id)) || false; },
  closeDialog(id, result) { return window.UIPresentations?.requestClose(document.getElementById(id), result); },
  markFormSaved(form) { window.UIPresentations?.markSaved(form); },
  setTabBadge(id, badge) {
    if (badge && (badge.attention !== true && (!Number.isSafeInteger(badge.count) || badge.count < 0))) return false;
    let updated = false;
    for (const tab of document.querySelectorAll("[data-ui-tab]")) {
      if (tab.dataset.uiTab !== id) continue;
      updated = true;
      const icon = tab.querySelector(".ui-tab-icon");
      icon.querySelector(".ui-tab-badge")?.remove();
      const label = tab.querySelector("[data-ui-badge-label]");
      label.textContent = "";
      if (!badge || (!badge.attention && !badge.count)) continue;
      const marker = document.createElement("span");
      marker.className = "ui-tab-badge";
      marker.setAttribute("aria-hidden", "true");
      marker.textContent = badge.attention ? "!" : badge.count > 99 ? "99+" : String(badge.count);
      icon.append(marker);
      label.textContent = `, ${badge.label || (badge.attention ? "Needs attention" : `${badge.count} unread items`)}`;
    }
    return updated;
  },
  setTabLabels: previewTabLabels,
  setCompact(enabled) {
    document.body.toggleAttribute("data-density", Boolean(enabled));
    if (enabled) document.body.dataset.density = "compact";
    window.dispatchEvent(new Event("resize"));
  },
  setAccent(value) {
    if (!["blue", "green", "purple", "orange", "pink"].includes(value)) return false;
    document.body.dataset.accent = value;
    return true;
  },
  setAppearance(value) {
    document.body.classList.toggle("more-translucent", value === "translucent");
    document.body.classList.toggle("opaque", value === "opaque");
  },
});

window.addEventListener("pageshow", () => {
  for (const form of document.querySelectorAll("form[data-pending]")) {
    delete form.dataset.pending;
    form.querySelector("[data-submit-status]")?.remove();
  }
});

function configureTextScale({ storageKey, control, setting, min = 80, max = 160, step = 10 }) {
  const root = document.documentElement;
  let scale = 100;
  const valid = value => value >= min && value <= max && (value - min) % step === 0;
  function refresh() {
    root.style.setProperty("--ui-text-scale", scale / 100);
    document.querySelectorAll(control).forEach(select => {
      select.value = String(scale);
      select.closest(setting)?.removeAttribute("hidden");
    });
  }
  function change(value) {
    if (!valid(value)) return;
    scale = value;
    try {
      if (value === 100) localStorage.removeItem(storageKey);
      else localStorage.setItem(storageKey, String(value));
    } catch {}
    refresh();
  }
  try {
    const saved = Number(localStorage.getItem(storageKey));
    if (valid(saved)) scale = saved;
  } catch {}
  document.addEventListener("change", event => {
    if (event.target.matches(control)) change(Number(event.target.value));
  });
  document.addEventListener("keydown", event => {
    if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
        event.target.closest("input, textarea, select, [contenteditable]")) return;
    const offsets = { "+": step, "-": -step, "0": 100 - scale };
    if (!Object.hasOwn(offsets, event.key)) return;
    event.preventDefault();
    change(Math.min(max, Math.max(min, scale + offsets[event.key])));
  });
  addEventListener("storage", event => {
    if (event.key !== storageKey) return;
    const saved = Number(event.newValue ?? 100);
    if (valid(saved)) {
      scale = saved;
      refresh();
    }
  });
  document.addEventListener("appview", refresh);
  refresh();
}

const fullscreenRoot = document.documentElement;
const fullscreenControls = "[data-ui-fullscreen]";
function updateFullscreenControls() {
  const supported = document.fullscreenEnabled && fullscreenRoot.requestFullscreen;
  const active = document.fullscreenElement === fullscreenRoot;
  for (const button of document.querySelectorAll(fullscreenControls)) {
    button.hidden = !supported;
    button.toggleAttribute("data-active", active);
    const label = active ? button.dataset.exit : button.dataset.enter;
    button.setAttribute("aria-label", label);
    button.title = label;
  }
}
document.addEventListener("click", async event => {
  const button = event.target.closest(fullscreenControls);
  if (!button || button.hidden) return;
  try {
    if (document.fullscreenElement === fullscreenRoot) await document.exitFullscreen();
    else await fullscreenRoot.requestFullscreen();
  } catch {
    const label = button.dataset.unavailable;
    if (label) {
      button.setAttribute("aria-label", label);
      button.title = label;
    }
  }
});
document.addEventListener("fullscreenchange", updateFullscreenControls);
document.addEventListener("appview", updateFullscreenControls);
updateFullscreenControls();
