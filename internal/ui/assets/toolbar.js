// The framework owns action lanes, overflow and anchored search expansion.
(() => {
  for (const toolbar of document.querySelectorAll("[data-ui-toolbar]")) {
    const actions = toolbar.querySelector(":scope > .toolbar-actions");
    const search = toolbar.querySelector(":scope > .search");
    const title = toolbar.querySelector(":scope > .toolbar-title");
    const leading = toolbar.querySelector(":scope > .toolbar-leading");
    const shell = toolbar.closest(".shell");
    const tabs = shell?.querySelector(":scope > .tabs");
    const regular = matchMedia("(min-width: 46rem) and (min-height: 34.01rem)");
    const overflow = actions?.querySelector(":scope > [data-toolbar-overflow]");
    const menu = overflow?.querySelector("[data-toolbar-overflow-items]");
    if (!actions || !overflow || !menu) continue;
    if (search && actions.nextElementSibling === search) {
      const focused = document.activeElement;
      actions.before(search);
      if (search.contains(focused)) focused.focus({preventScroll: true});
    }
    const more = overflow.querySelector("summary"), label = more.getAttribute("aria-label");
    const status = document.createElement("output");
    status.className = "ui-toolbar-status";
    more.append(status);
    const leadingNodes = [...leading?.children || []];
    const items = [...leadingNodes, ...actions.children].filter(node => node !== overflow).map((node, index) => {
      const slot = document.createComment("toolbar action");
      node.after(slot);
      return {node, slot, index, leading: leadingNodes.includes(node), wrapper: document.createElement("li"), width: 44,
        font: parseFloat(getComputedStyle(toolbar).fontSize)};
    });
    let frame, anchor;
    const priority = item => Number(item.node.dataset.toolbarPriority || (item.leading ? 1000 : 0));
    const ordered = values => [...values].sort((a, b) => priority(a) - priority(b) || b.index - a.index);
    function captureAnchor() {
      if (!search || search.open) return;
      const box = toolbar.getBoundingClientRect(), button = search.querySelector("summary").getBoundingClientRect();
      anchor = {left: button.left - box.left, rightInset: box.right - button.right,
        side: button.left + button.width / 2 >= box.left + box.width / 2 ? "right" : "left"};
    }
    function fit() {
      frame = undefined;
      if (toolbar.hasAttribute("data-reorder-mode")) {
        for (const {node} of items) if (node.matches("details[open]")) node.open = false;
        overflow.open = false;
        overflow.hidden = true;
        toolbar.removeAttribute("data-title-hidden");
        return;
      }
      const focused = document.activeElement, style = getComputedStyle(toolbar);
      const font = parseFloat(style.fontSize), gap = parseFloat(style.columnGap) || 8;
      const padLeft = parseFloat(style.paddingLeft), padRight = parseFloat(style.paddingRight);
      const available = toolbar.clientWidth - padLeft - padRight;
      for (const item of items) {
        if (item.node.hidden) item.width = 0;
        else if (item.node.parentElement !== item.wrapper) item.width = item.node.getBoundingClientRect().width;
        else if (item.font !== font) item.width *= font / item.font;
        item.font = font;
      }
      let shown = items.filter(item => item.width > 0);
      const hidden = [];
      const hide = item => { shown = shown.filter(other => other !== item); hidden.push(item); };
      const cost = values => values.reduce((sum, item) => sum + item.width, 0) + Math.max(0, values.length - 1) * gap;
      const movable = values => ordered(values.filter(item => !item.node.hasAttribute("data-toolbar-never-overflow")));
      const tabWidth = tabs?.getBoundingClientRect().width || 0;
      if (tabs) shell.style.setProperty("--ui-tabbar-height", `${tabs.getBoundingClientRect().height}px`);
      const wing = (toolbar.clientWidth - tabWidth) / 2;
      const searchReserve = search ? 8 * font : 0;
      const trailing = shown.filter(item => !item.leading);
      const pinned = trailing.filter(item => item.node.hasAttribute("data-toolbar-never-overflow"));
      const minimumActions = cost(pinned) + (pinned.length < trailing.length ? 44 + (pinned.length ? gap : 0) : 0);
      // Share a row only when both wings fit. Never truncate or overflow tabs.
      const inlineTabs = !!tabWidth && regular.matches &&
        wing >= padLeft + cost(shown.filter(item => item.leading)) + gap * 2 &&
        wing >= padRight + minimumActions + searchReserve + gap * 2;
      shell?.toggleAttribute("data-tabs-inline", inlineTabs);
      const tabLeft = (toolbar.clientWidth - tabWidth) / 2;
      const tabRight = tabLeft + tabWidth;
      let titleSpace = inlineTabs ?
        Math.max(0, tabLeft - padLeft - cost(shown.filter(item => item.leading)) - gap * 2) : Infinity;
      if (search?.open && anchor) {
        // Anchor to the original button edge, not to the actions' new width.
        const edge = anchor.side === "right" ? toolbar.clientWidth - anchor.rightInset : anchor.left;
        let width = Math.min(12 * font, anchor.side === "right" ? edge - padLeft : toolbar.clientWidth - padRight - edge);
        let left = anchor.side === "right" ? edge - width : edge;
        if (inlineTabs && anchor.side === "right") {
          left = Math.max(left, tabRight + gap);
          width = Math.max(44, edge - left);
        }
        const leftBudget = () => Math.max(0, left - padLeft - gap);
        const rightBudget = () => toolbar.clientWidth - padRight - left - width - gap;
        for (const item of movable(shown.filter(item => item.leading))) {
          if (cost(shown.filter(item => item.leading)) <= leftBudget()) break;
          hide(item);
        }
        const trailingCost = () => {
          const trailing = shown.filter(item => !item.leading);
          return cost(trailing) + (hidden.length ? 44 + (trailing.length ? gap : 0) : 0);
        };
        for (const item of movable(shown.filter(item => !item.leading))) {
          if (trailingCost() <= rightBudget()) break;
          hide(item);
        }
        if (anchor.side === "left" && trailingCost() > rightBudget()) {
          width = Math.max(44, width - (trailingCost() - rightBudget()));
        }
        // Explicit never-overflow leading controls may limit inward expansion.
        if (anchor.side === "right") {
          const minimumLeft = padLeft + cost(shown.filter(item => item.leading)) +
            (shown.some(item => item.leading) ? gap : 0);
          left = Math.max(left, minimumLeft);
          width = Math.max(44, edge - left);
        }
        search.style.left = `${left}px`;
        search.style.width = `${width}px`;
        search.dataset.searchAnchor = anchor.side;
        search.toggleAttribute("data-search-compact", width < 140);
        titleSpace = Math.min(titleSpace, Math.max(0, left - padLeft - cost(shown.filter(item => item.leading)) - gap * 2));
      } else {
        if (search) {
          search.style.removeProperty("left");
          search.style.removeProperty("width");
          delete search.dataset.searchAnchor;
          search.removeAttribute("data-search-compact");
        }
        const fixed = shown.filter(item => item.leading && !item.node.hasAttribute("data-toolbar-overflowable"));
        const candidates = movable(shown.filter(item => !fixed.includes(item)));
        const budget = inlineTabs ? wing - padRight - searchReserve - gap * 2 :
          available - cost(fixed) - (search ? 44 : 0) - gap * 3;
        const used = () => cost(shown.filter(item => !fixed.includes(item))) +
          (hidden.length ? 44 + (shown.some(item => !fixed.includes(item)) ? gap : 0) : 0);
        while (used() > budget - 4 && candidates.length) hide(candidates.shift());
      }
      for (const item of hidden.sort((a, b) => a.index - b.index)) {
        if (item.node.parentElement !== item.wrapper) {
          if (item.node.matches("details[open]")) item.node.open = false;
          item.wrapper.append(item.node);
        }
      }
      for (const item of items.filter(item => !hidden.includes(item))) {
        if (item.node.parentElement === item.wrapper) {
          if (item.node.matches("details[open]")) item.node.open = false;
          item.slot.before(item.node);
        }
        item.wrapper.remove();
      }
      // Reconcile menu order without reparenting controls inside open submenus.
      hidden.forEach((item, index) => { if (menu.children[index] !== item.wrapper) menu.insertBefore(item.wrapper, menu.children[index] || null); });
      overflow.hidden = hidden.length === 0;
      if (overflow.hidden) overflow.open = false;
      const running = hidden.map(item => item.node.dataset.toolbarStatus).filter(Boolean).join(" · ");
      status.textContent = running;
      more.setAttribute("aria-label", running ? `${label} · ${running}` : label);
      toolbar.toggleAttribute("data-title-hidden", titleSpace < 48);
      if (title) title.style.maxWidth = Number.isFinite(titleSpace) ? `${titleSpace}px` : "";
      if (focused && document.activeElement !== focused && focused.isConnected) {
        const hiddenItem = hidden.find(item => item.node.contains(focused));
        if (hiddenItem && !overflow.open) more.focus({preventScroll: true});
        else {
          const moved = shown.find(item => item.node.contains(focused));
          (moved?.node.matches("details:not([open])") ? moved.node.querySelector("summary") : focused)?.focus({preventScroll: true});
        }
      }
      if (!search?.open) captureAnchor();
    }
    function schedule() { if (!frame) frame = requestAnimationFrame(fit); }
    search?.querySelector("summary").addEventListener("click", event => {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      captureAnchor();
      event.preventDefault();
      search.open = !search.open;
      fit();
      (search.open ? search.querySelector("input[type=search]") : search.querySelector("summary")).focus({preventScroll: true});
    });
    new ResizeObserver(schedule).observe(toolbar);
    if (tabs) new ResizeObserver(schedule).observe(tabs);
    new MutationObserver(records => { if (records.some(record => record.target !== overflow)) schedule(); })
      .observe(actions, {subtree: true, attributes: true, attributeFilter: ["data-toolbar-status", "data-toolbar-priority", "hidden"]});
    search?.addEventListener("toggle", schedule);
    document.addEventListener("ui:reorder-mode", () => {
      toolbar.toggleAttribute("data-reorder-mode", !!document.querySelector("[data-reorderable][data-reordering]"));
      schedule();
    });
    addEventListener("resize", schedule, {passive: true});
    document.fonts?.ready.then(schedule);
    document.fonts?.addEventListener("loadingdone", schedule);
    // Measure the closed button once even for a server-rendered active query.
    const initiallyOpen = search?.open, focused = document.activeElement;
    if (initiallyOpen) search.open = false;
    fit();
    if (initiallyOpen) {
      search.open = true;
      fit();
      if (search.contains(focused)) focused.focus({preventScroll: true});
    }
  }
})();
