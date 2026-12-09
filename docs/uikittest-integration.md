# uikittest integration

CookIndex uses the latest local `uikittest/ui` snapshot. The exact upstream
revision, local upstream changes and synchronized file hashes are recorded in
`uikittest-version.json`. Current base revision: `b7decb4`.

Run `python3 scripts/sync-uikittest.py [path-to-uikittest]` after reviewing an
upstream update. The sync copies all assets and component templates, preserving
CookIndex's extra sprite symbols. It does not discard unknown files.

`internal/ui/ui.go` and `internal/ui/templates/page.html` are compatibility
adapters: they retain application toolbar contents, recipe cards, file-field
attributes, explicit appearance/language and offline metadata. New upstream APIs
must be integrated there deliberately rather than overwritten blindly. Current
adapters include upstream dialogs, sheets, navigation groups and tab badges.
CookIndex's appearance palette and collection selector styles live in application
CSS, not in the synchronized framework stylesheet.

Header placement itself is not adapted: both shells render the synchronized
`templates/toolbar.html` component, including `header-tabs`. It owns leading/search/trailing lanes and
the shared header rail independently of narrow content views.
Desktop/iPad headers retain their masked glass gradient at rest. Search expansion
is anchored to the closed button's original edge; action overflow cannot shift it.
The framework combines tabs and toolbar when they fit and automatically underlaps
wide master/detail panes behind its soft scroll edge. CookIndex supplies no
tab-bar coordinates or hard-coded header-height subtraction.
Recipe details omit category/collection destination data, retaining the framework
Back control; the collection view keeps its category menu.

The current local upstream patch makes initial sheet focus prefer error summaries
and explicit autofocus fields before Cancel. Empty file inputs have a stable
dirty-state signature, so a pristine New Recipe sheet does not incorrectly ask
to discard changes because an empty `File` acquired a fresh timestamp.

New Cookbook and New Recipe use the same upstream `dialog.js` sheet controller.
Normal app entry points open pre-rendered sheets over the existing view. Direct
form routes use `.sheet-fallback`, which is progressively upgraded to a sheet.
Without JavaScript/native dialog support, the original form routes still work.
Creation submits natively, preserving multipart uploads, server errors and
redirects instead of routing form responses through the recipe fragment loader.

Verification: desktop Chromium opened both sheets without changing the underlying
URL. Name/Recipe title received focus; pristine Cancel closed immediately.
Cancelling a changed cookbook showed the localized discard sheet, retained its
input when cancellation was declined, and reset it after explicit discard.
No browser smoke-test data was saved to the user's recipe collection.
Physical iPhone/Safari/VoiceOver verification is still outstanding.
