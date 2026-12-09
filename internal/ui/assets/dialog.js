// One presentation controller for alerts, choices, and responsive task sheets.
// Native dialog supplies top-layer modality, focus containment and inertness.
(() => {
  if (typeof HTMLDialogElement === "undefined" || !HTMLDialogElement.prototype.showModal) return;
  const states = new WeakMap();
  const signature = form => JSON.stringify([...new FormData(form)].map(([key, value]) =>
    [key, value instanceof File ? value.name ? [value.name, value.size, value.lastModified] : ["", 0] : value]));
  const active = () => [...document.querySelectorAll("dialog[open]")].at(-1);
  let discardPromise;

  function positionActions(dialog) {
    if (!dialog.matches(".ui-action-sheet") || !dialog.open) return;
    const trigger = states.get(dialog)?.trigger;
    const wide = matchMedia("(min-width: 46rem) and (min-height: 34.01rem)").matches;
    dialog.removeAttribute("data-ui-anchored");
    if (!wide || !trigger?.isConnected || !trigger.getClientRects().length) return;
    const anchor = trigger.getBoundingClientRect();
    if (anchor.bottom < 0 || anchor.top > innerHeight) return;
    const box = dialog.getBoundingClientRect(), gap = 12;
    const x = Math.max(gap, Math.min(anchor.left, innerWidth - box.width - gap));
    const y = Math.max(gap, Math.min(anchor.bottom + 8, innerHeight - box.height - gap));
    dialog.style.setProperty("--ui-action-x", `${x}px`);
    dialog.style.setProperty("--ui-action-y", `${y}px`);
    dialog.setAttribute("data-ui-anchored", "");
  }
  function markSaved(form) {
    const state = states.get(form?.closest("dialog"));
    if (state) { state.baseline = signature(form); state.invalid = false; }
    form?.dispatchEvent(new CustomEvent("ui:form-committed", {bubbles: true}));
  }
  function dirty(dialog) {
    const state = states.get(dialog), form = dialog.querySelector("form[data-editable]");
    return form && state && (state.invalid || state.baseline !== signature(form));
  }
  function finish(dialog, result = "") {
    dialog.returnValue = result;
    dialog.close(result);
  }
  async function confirmDiscard() {
    if (discardPromise) return discardPromise;
    discardPromise = new Promise(resolve => {
      const dialog = document.createElement("dialog");
      dialog.className = "ui-action-sheet";
      const title = document.createElement("h2");
      title.id = "ui-discard-title";
      title.textContent = document.documentElement.dataset.uiDiscardTitle || "Discard your changes?";
      dialog.setAttribute("aria-labelledby", title.id);
      const actions = document.createElement("div");
      actions.className = "ui-confirmation-actions";
      const discard = document.createElement("button"), cancel = document.createElement("button");
      discard.type = cancel.type = "button";
      discard.className = "ui-confirmation-destructive";
      discard.textContent = document.documentElement.dataset.uiDiscardAction || "Discard Changes";
      cancel.textContent = document.documentElement.dataset.uiCancel || "Cancel";
      cancel.dataset.uiCancel = "";
      cancel.autofocus = true;
      discard.onclick = () => finish(dialog, "discard");
      cancel.onclick = () => finish(dialog);
      actions.append(discard, cancel);
      dialog.append(title, actions);
      document.body.append(dialog);
      prepare(dialog);
      dialog.addEventListener("close", () => {
        const discarded = dialog.returnValue === "discard";
        dialog.remove();
        resolve(discarded);
      }, {once: true});
      open(dialog, document.activeElement, true);
    }).finally(() => { discardPromise = undefined; });
    return discardPromise;
  }
  async function requestClose(dialog, result = "") {
    if (!dialog) return false;
    const state = states.get(dialog);
    if (!dialog.open || state?.closing || active() !== dialog) return false;
    // Never throw away a form while an application-owned write is pending.
    if (dialog.querySelector("form[data-pending], form[aria-busy=true]")) return false;
    if (state) state.closing = true;
    try {
      if (dialog.matches(".ui-sheet") && dirty(dialog) && !await confirmDiscard()) return false;
      if (!dialog.open) return false;
      finish(dialog, result);
      return true;
    } finally { if (state) state.closing = false; }
  }
  function open(dialog, trigger = document.activeElement, nested = false) {
    if (!dialog || dialog.open || (active() && !nested)) return false;
    prepare(dialog);
    const state = states.get(dialog);
    state.trigger = trigger;
    dialog.returnValue = "";
    dialog.showModal();
    positionActions(dialog);
    const focus = dialog.querySelector("[data-error-summary]") || dialog.querySelector("[autofocus]") ||
      dialog.querySelector("[data-ui-cancel], [data-cancel]");
    (focus || dialog.querySelector("h2") || dialog).focus({preventScroll: true});
    return true;
  }
  function sheetLayout(dialog) {
    dialog.classList.add("ui-sheet");
    dialog.dataset.uiSheet = "";
    const form = dialog.querySelector("form");
    if (!form || form.querySelector(".ui-sheet-header")) return;
    const title = form.querySelector("h2");
    if (title) {
      dialog.setAttribute("aria-labelledby", title.id);
      title.tabIndex = -1;
    }
    const header = document.createElement("div");
    header.className = "ui-sheet-header";
    const cancel = form.querySelector("[data-cancel]");
    const submit = form.querySelector("button[type=submit]");
    if (cancel) header.append(cancel);
    else {
      const close = document.createElement("button");
      close.type = "button";
      close.textContent = "×";
      close.setAttribute("aria-label", document.documentElement.dataset.uiClose || "Close");
      close.dataset.uiDialogClose = "";
      header.append(close);
    }
    if (title) header.append(title);
    if (submit) header.append(submit);
    const oldActions = form.querySelector(".form-actions");
    if (oldActions && !oldActions.children.length) oldActions.remove();
    const body = document.createElement("div");
    body.className = "ui-sheet-body";
    body.append(...form.childNodes);
    form.append(header, body);
  }
  function prepare(dialog) {
    if (states.has(dialog)) return;
    if (dialog.matches(".ui-confirmation")) dialog.setAttribute("role", "alertdialog");
    if (dialog.matches("[data-ui-sheet], .ui-sheet")) sheetLayout(dialog);
    const form = dialog.querySelector("form[data-editable]");
    const state = {trigger: null, form, baseline: form ? signature(form) : "", invalid: !!form?.querySelector("[data-error-summary]")};
    states.set(dialog, state);
    if (dialog.matches(".ui-confirmation") && typeof ResizeObserver !== "undefined") {
      const actions = dialog.querySelector(".ui-confirmation-actions");
      if (actions) new ResizeObserver(() => {
        if (!dialog.open) return;
        const buttons = [...actions.querySelectorAll("button")];
        const tooNarrow = actions.clientWidth < 280 ||
          buttons.some(button => button.scrollWidth > button.clientWidth);
        actions.classList.toggle("ui-actions-stacked", tooNarrow);
      }).observe(actions);
    }
    // Native Escape is cancellation, never acceptance.
    dialog.addEventListener("cancel", event => {
      event.preventDefault();
      requestClose(dialog);
    });
    dialog.addEventListener("click", event => {
      const close = event.target.closest("[data-ui-dialog-close], [data-cancel]");
      if (!close || close.closest("dialog") !== dialog) return;
      event.preventDefault();
      requestClose(dialog, close.dataset.uiResult || "");
    });
    let backdropDown = false;
    const outside = event => {
      const box = dialog.getBoundingClientRect();
      return event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom;
    };
    dialog.addEventListener("pointerdown", event => { backdropDown = event.target === dialog && outside(event); });
    dialog.addEventListener("click", event => {
      if (backdropDown && event.target === dialog && outside(event) && dialog.matches(".ui-sheet, .ui-action-sheet")) requestClose(dialog);
      backdropDown = false;
    });
    // A downward touch gesture starts only on the header, never in form fields.
    let drag;
    dialog.addEventListener("pointerdown", event => {
      if (event.pointerType !== "touch" || !event.isPrimary ||
          !matchMedia("(max-width: 45.99rem), (max-height: 34rem)").matches ||
          !event.target.closest(".ui-sheet-header") || event.target.closest("a, button, input, select, textarea")) return;
      drag = {id: event.pointerId, x: event.clientX, y: event.clientY};
      dialog.setPointerCapture(event.pointerId);
    });
    dialog.addEventListener("pointerup", event => {
      if (drag?.id === event.pointerId && event.clientY - drag.y > 80 &&
          event.clientY - drag.y > Math.abs(event.clientX - drag.x) * 1.5) requestClose(dialog);
      drag = undefined;
    });
    dialog.addEventListener("pointercancel", () => { drag = undefined; });
    dialog.addEventListener("close", () => {
      dialog.dispatchEvent(new CustomEvent("ui:dialog-result", {bubbles: true, detail: {value: dialog.returnValue}}));
      if (dialog.matches(".ui-sheet") && state.form) {
        state.form.reset();
        markSaved(state.form);
      }
      if (state.trigger?.isConnected && state.trigger.getClientRects().length) state.trigger.focus({preventScroll: true});
      else if (!active()) document.querySelector("#main")?.focus({preventScroll: true});
      if (state.cancelURL) location.assign(state.cancelURL);
    });
    // Destruction must be deliberate, even when a browser implicitly submits.
    dialog.addEventListener("submit", event => {
      if (event.submitter?.matches(".ui-confirmation-destructive") && !state.explicitDestruction) event.preventDefault();
      state.explicitDestruction = false;
    });
    dialog.addEventListener("click", event => {
      if (event.target.closest("button.ui-confirmation-destructive[type=submit]")) {
        state.explicitDestruction = true;
        queueMicrotask(() => { state.explicitDestruction = false; });
      }
    }, true);
    dialog.addEventListener("keydown", event => {
      if (event.key === "Enter" && dialog.matches(".ui-confirmation") &&
          !event.target.closest("button")) event.preventDefault();
    });
  }
  function enhance() {
    for (const disclosure of document.querySelectorAll("details[data-ui-dialog]:not([data-ui-enhanced])")) {
      const content = disclosure.querySelector("[data-ui-dialog-content]"), summary = disclosure.querySelector("summary");
      if (!content || !summary) continue;
      disclosure.dataset.uiEnhanced = "";
      const dialog = document.createElement("dialog");
      for (const attribute of content.attributes) {
        if (attribute.name !== "data-ui-dialog-content") dialog.setAttribute(attribute.name, attribute.value);
      }
      dialog.append(...content.childNodes);
      content.remove();
      disclosure.after(dialog);
      prepare(dialog);
      summary.addEventListener("click", event => {
        event.preventDefault();
        disclosure.open = false;
        open(dialog, summary);
      });
      disclosure.addEventListener("ui:dialog-open", event => {
        event.preventDefault();
        disclosure.open = false;
        open(dialog, event.detail?.returnFocus || summary);
      });
    }
    for (const dialog of document.querySelectorAll("dialog[data-ui-sheet]")) {
      const state = states.get(dialog), form = dialog.querySelector("form[data-editable]");
      if (state && form !== state.form) {
        sheetLayout(dialog);
        state.form = form;
        state.baseline = form ? signature(form) : "";
        state.invalid = !!form?.querySelector("[data-error-summary]");
      } else prepare(dialog);
    }
  }
  // Full-page form routes remain usable without enhancement and on direct links.
  const standalone = document.querySelector(".sheet-fallback");
  if (standalone) {
    const dialog = document.createElement("dialog");
    dialog.className = "ui-sheet";
    dialog.append(...standalone.childNodes);
    standalone.replaceWith(dialog);
    prepare(dialog);
    states.get(dialog).cancelURL = dialog.querySelector("[data-cancel]")?.href;
    open(dialog);
  }
  document.addEventListener("click", event => {
    const link = event.target.closest("a[data-sheet]");
    if (!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const dialog = document.getElementById(link.dataset.sheet || "sheet");
    if (!dialog) return; // Real href is the fallback.
    event.preventDefault();
    const popup = link.closest("details.popup");
    const trigger = popup?.querySelector("summary") || link;
    if (popup) popup.open = false;
    open(dialog, trigger);
  });
  window.UIPresentations = Object.freeze({open, requestClose, confirmDiscard, markSaved, enhance});
  function viewport() {
    document.documentElement.style.setProperty("--ui-viewport-height", `${window.visualViewport?.height || innerHeight}px`);
    for (const dialog of document.querySelectorAll("dialog.ui-action-sheet[open]")) positionActions(dialog);
  }
  window.visualViewport?.addEventListener("resize", viewport);
  addEventListener("resize", viewport);
  viewport();
  enhance();
})();
