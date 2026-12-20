# revlis3m mods: changelog

One entry per published image `ghcr.io/revlis3m/siyuan:<release>-mods.<n>`. Newest first.
Numbers that are missing (2, 3, 8, 10, 17, 20, 23, 24, 25, 26, 35 to 44) were builds that failed or were cancelled, or runs of a mods-check-* branch (checks only): no image exists for them.
What each mod does in detail is in [MODS.md](MODS.md).

## 3.8.12

### mods.45 — 2026-12-20
- Sync: when the same database changed on two devices before they synced, rows from both are kept instead of one
  device's whole file winning. Deleted rows stay deleted unless the other device edited them since; each cell keeps
  its newest edit. The other version still goes to the sync history.

### mods.34 — 2026-12-10
- Windows: meeting recordings hear every output device, not just the default one, so a call playing on a headset
  is recorded.

### mods.33 — 2026-12-10
- Windows app: updates itself, from GitHub or from the meeting PC (whichever has the newer build), without the
  installer: the changed files download in the background and replace the old ones when SiYuan quits. It never
  installs the official SiYuan over the mods build.

### mods.32 — 2026-12-10
- Windows installer: updating or uninstalling no longer stops with "workspace data detected" because of a folder
  inside the included draw.io.

### mods.31 — 2026-12-10
- draw.io comes with SiYuan: diagrams open on every PC (and in the Docker image) without internet or a separate
  draw.io server.

### mods.30 — 2026-12-10
- Sync to your own storage (WebDAV, S3 or a folder) works without a SiYuan account or licence. SiYuan's own cloud
  still needs its subscription.

### mods.29 — 2026-12-09
- Windows app: comes with the "Meeting PC connector" plugin. On a work PC, it connects SiYuan to the meeting PC
  with the pairing code and installs the meeting tools from it, so the installer is all that PC needs.

### mods.28 — 2026-12-09
- Windows app: the meeting recorder (my-siyuan-mods plugin) can record the computer's sound, so the other
  people in a Teams, Zoom or Meet call are transcribed too. Only SiYuan's own page can ask for it.

### mods.27 — 2026-12-09
- Based on SiYuan 3.8.12 (was 3.8.9). Every mod is kept.
- Import data works again for notebooks without encryption (fixed in SiYuan 3.8.12).
- Creating a page through the API in encrypted notebooks: SiYuan 3.8.12 has the same fix, the mods one is dropped.
- Database recovery (new in 3.8.12) accepts timeline, chart and form views.
- Build: Windows installer siyuan-<release>-mods-win.exe, release `mods-windows`.

## 3.8.9

### mods.22 — 2026-11-12
- PIN lock, guessing: PINs are checked one at a time. After 5 wrong PINs in a row the notebook refuses every PIN
  for 5 minutes, then 10, 20… up to a day. A restart does not reset this. (Before, guesses sent together skipped the delay.)
- PIN lock, relock: each notebook locks again after the idle delay without activity in that notebook. Activity in
  other notebooks no longer keeps it open.
- PIN lock, side doors: while a notebook is locked, its files, its history and the databases placed in its pages
  are refused by every route (file API, history, database rendering, mirrors in other notebooks). Full workspace
  export and data-snapshot browsing are refused while any notebook is locked.
- PIN lock: changing the idle delay needs a PIN.
- Automations: "Is complete" and "Is not complete" work in conditions on Status fields.

### mods.21 — 2026-11-12
- Build: the editor's database and mods tests now run before an image is built.
- Build: the image is started and checked (API and browser checks in `mods-tests/`) before it is published.
- Form: the list of field types a form can ask is written the way the editor's own rules require. No change in behaviour.

### mods.19 — 2026-11-07
- Form: typing in a form field no longer loses focus after each character.

### mods.18 — 2026-11-07
- Form: a new form view shows every field that can be answered.
- Form: the "Added" message stays visible when the form redraws.

### mods.16 — 2026-11-07
- New: Form view for databases. The visible fields are the questions; Submit adds an item. Per field: required, default value, "show only when".

### mods.15 — 2026-11-07
- New: notebook PIN lock (notebook menu → "Lock with PIN…"), with auto-lock after idle minutes, "Lock now", and lock on restart.

### mods.14 — 2026-11-07
- Fix: creating a page through the API works in encrypted notebooks.

### mods.13 — 2026-11-07
- Mask amounts: database toolbars stay visible while amounts are masked.

### mods.12 — 2026-11-07
- New: mask amounts in the notebooks you mark (notebook menu → "Mask amounts in this notebook"), with the eye button to reveal.

### mods.11 — 2026-11-07
- Chart: running total option (for example a balance over time).

### mods.9 — 2026-11-07
- Chart: stack by the page name or by a relation.

### mods.7 — 2026-11-02
- Chart: group by the page name (one bar per page).

### mods.6 — 2026-11-02
- New: Chart view for databases (bar, horizontal bar, line, donut, number).

### mods.5 — 2026-11-02
- New: Timeline view for databases.

### mods.4 — 2026-11-01
- New: Status property type (To-do / In progress / Complete groups, "is complete" filters, percent complete).

### mods.1 — 2026-11-01
- Build pipeline only: same as the official SiYuan 3.8.9.
