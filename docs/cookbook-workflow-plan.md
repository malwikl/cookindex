# Cookbook workflow and header interaction plan

Status: design proposal; validate with users and current Apple Human Interface Guidelines. Mockups are schematic, not platform-native controls or an Apple endorsement.

## Current implementation decisions

* Cookbook rows use the shared Framework7-inspired swipeout: click to open,
  mouse/touch drag to reveal Rename and Delete, and an opt-in overswipe to
  open the deletion confirmation. There is no visible ellipsis menu; native
  disclosure actions remain keyboard- and screen-reader-accessible.
* Deletion confirmation is a centered native modal with Cancel focused first,
  not an inline form. Non-JavaScript browsers retain a disclosure fallback.
  The backend still preserves library recipes.
* Swipeout, modal enhancement, pull-to-refresh, and corner-anchored glass
  overlays are authored in `uikittest/ui`, then consumed through the pinned Go module.
  Cookbook-specific forms, labels, routes, and database operations stay here.
* The cookbook list opts into pull-to-refresh. Timer and navigation overlays
  cover the trigger and anchor to its nearest viewport corner.
* Lists now support both swipe directions and icon-only actions. Long press
  starts animated sorting directly, with left-side handles and only Done in
  the action bar. Other actions and pull-to-refresh are suppressed while sorting.
  Custom cookbook order persists transactionally; compact mode is in Settings.
* The header keeps search on one row and measures contextual action overflow.
  Shared Back controls use a navigation stack; external HTTP(S) links use new tabs.
* The broader create/edit form work and final physical-device acceptance remain open.

## Principles

Show cookbooks as concise, single-line rows: title, recipe count and, if space permits, an optional short description. Truncate gracefully and expose the full text accessibly. Opening a row shows its recipes; editing and deleting are contextual actions, not permanent forms cluttering the list. Keep the tab bar consistent.

## Storyline

Mina opens **Cookbooks** and sees “Weeknight favorites · 12 recipes.” She taps **+**, names a new cookbook “Sunday lunch,” optionally adds a short description, and taps **Create**. The new cookbook opens, empty, with a clear way to add recipes. Later she swipes its row to reveal **Rename** and **Delete**; she can also open the row's accessible actions without a gesture. She edits the name and saves. When she deletes an unused cookbook, a confirmation explains that the cookbook and its organization will be removed but recipes remain in the library. Cancel is the safe default; deletion returns her to the list with a brief confirmation.

## Screens and interactions

### 1. List and creation

```text
┌─────────────────────────────────────┐
│ Cookbooks                   [ +  ◷ ]│
│                                     │
│ Weeknight favorites   12 recipes  › │
│ Sunday lunch           3 recipes  › │
│ Baking                 8 recipes  › │
│                                     │
│       Recipes  Cookbooks  Settings  │
└─────────────────────────────────────┘
             tap +
┌─────────────────────────────────────┐
│ Cancel       New Cookbook     Create│
│                                     │
│ Name                                │
│ [ Sunday lunch____________________ ]│
│ Description (optional)              │
│ [ Family meals____________________ ]│
│                                     │
└─────────────────────────────────────┘
```

Use an accessible sheet/dialog when supported, with a navigable page fallback. Focus Name; label all fields. Disable Create only when invalid, explain validation inline, preserve input on errors, and prevent duplicate submission. Cancel discards untouched input; confirm before discarding meaningful unsaved changes. On success, open the new cookbook with an empty state and an **Add recipes** action. The existing section and recipe-management workflows must remain available.

Descriptions require an explicit optional data field and migration; if not implemented, omit them rather than inventing text. Counts reflect actual membership, including unsectioned recipes.

### 2. Context actions and edit

```text
Resting:  │ Sunday lunch     3 recipes  › │
Swipe:    │ Sunday lunch     │ Rename │ Delete │
                              neutral   destructive

Alternative: focused row → Actions menu
             ┌─────────────────────┐
             │ Edit details…       │
             │ Manage recipes…     │
             │ Delete cookbook…    │
             └─────────────────────┘
```

Horizontal swipe reveals actions without navigating or triggering an action automatically. Vertical scrolling remains natural; tapping elsewhere closes the reveal. Provide an obvious, keyboard- and VoiceOver-accessible action control or context menu without requiring swipe; test discoverability on mouse and touch. Edit details uses the same labeled form as creation, prefilled, with **Save** and **Cancel**. Make recipe and section management reachable from the cookbook detail, not solely through a hidden gesture. Handle concurrent deletion and save errors without losing edits.

### 3. Delete confirmation

```text
┌─────────────────────────────────────┐
│ Delete “Sunday lunch”?              │
│ Its sections and organization will  │
│ be removed. Recipes stay in your    │
│ library.                            │
│                                     │
│ [Cancel]        [Delete Cookbook]   │
└─────────────────────────────────────┘
```

Use a destructive confirmation, never delete from a swipe alone. Confirm server-side behavior and cascade rules before promising recipe preservation. On failure, retain the cookbook and show an actionable error. An undo is optional only if the backend can reliably restore membership and section order.

## Header and search interaction

The header order is **Search, Add, Timer** when those actions apply. Search expands in the header itself, not beneath it. As it expands, shrink or hide the visual title while keeping the semantic heading accessible; move lower-priority actions into a contextual **…** overflow only when needed. This replaces the earlier request to remove the always-present More menu: no permanent Help/Licenses/Version menu, but a temporary overflow is allowed for actions that do not fit. Help, Licenses and Version remain in Settings.

```text
Normal:      [≡] All recipes                [⌕] [ + | ◷ ]
Searching:   [≡] All…      [⌕ Search recipes______ ×] [ + | ◷ ]
Tight:       [≡]           [⌕ Search recipes__ ×] [ … ]
                                                   ├─ Add recipe…
                                                   └─ Timer · running
```

The exact fit is measured. Group adjacent buttons in a shared glass-like capsule only if individual controls remain distinct, accessible 44px targets. Keep search focused while resizing; Escape closes it and restores focus. Preserve the query until cleared. Make a running timer apparent even if its action overflows, and ensure the timer remains operable. More must support keyboard, touch and screen readers; preserve action order and submenu semantics for Add imports. Provide reduced-transparency and motion fallbacks.

## Delivery and verification

1. Confirm cookbook data model and deletion semantics; add an optional description migration only if wanted. Define error handling and preservation of existing section and membership workflows.
2. Implement create/edit presentation with progressive fallback and tests for validation, cancellation, failures and duplicate submission.
3. Build single-line rows and contextual actions, then implement swipe enhancement with accessible non-gesture alternatives. Test create, rename, delete, count updates and preserved recipes.
4. Implement the adaptive header through the shared UI framework; coordinate with `uikittest/docs/cookindex-backport-plan.md`, rather than maintaining divergent implementations.
5. Browser-test 320px and smaller, large text, long localized names, search open/closed, timer running, overflow, keyboard and reduced-motion/transparency. Verify real iPhone Safari and VoiceOver when available; do not represent simulator checks as physical-device validation.
6. Run Go tests, race tests and builds; test database migration and Docker build when Docker is available. Perform a final accessibility and workflow review before release.
