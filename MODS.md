# revlis3m mods

Branch `mods` = the SiYuan release in `docker/Dockerfile.mods` (BASE_IMAGE) + our changes.
Every push builds `ghcr.io/revlis3m/siyuan:<release>-mods.<n>` (GitHub Actions, workflow "Mods image").

What changed in each image: [CHANGELOG-mods.md](CHANGELOG-mods.md). Every change that produces an image adds its entry there.

Every push that changes app/ or kernel/ also builds the Windows installer `siyuan-<release>-mods-win.exe` (workflow
"Mods Windows installer", SiYuan's own desktop packaging, not code-signed) and publishes it as release `mods-windows`.

Updating to a new SiYuan release: merge the new release tag into `mods` (3.8.12 was merged this way: one conflict pass
instead of replaying every commit), bump BASE_IMAGE, push. After a merge, look for new places that list database
layouts (`LayoutTypeCalendar` without `LayoutTypeTimeline`) and add timeline, chart and form there; regenerate the API
files with branch `mods-apigen-<name>`.

Changes on top of the release:
- Status property type (Notion-like): options in To-do / In progress / Complete groups, "is complete"
  filters, sort and grouping by group, "Percent / Count complete" calculations and rollups,
  select <-> status conversion, `.<Field>_complete` in templates. Kernel: av/status.go and the
  places handling select; frontend: protyle/render/av/status.ts and the select/col/filter/calc UI.
- Timeline database layout (Notion-like): start/end date fields (or the start date's own end date), day/week/month/quarter
  zoom, colour by a select/status field or conditional colours, unscheduled list, drag to move/resize/create, today line.
  Kernel: av/layout_timeline.go, model/attribute_view_timeline.go, apicontract/av_timeline.go; frontend:
  protyle/render/av/timeline/ and assets/scss/business/_av-timeline.scss. Grouping (lanes) is not applied.
- Chart database layout (Notion-like): vertical/horizontal bar, line, donut and number charts of the view's filtered
  entries, grouped by an option, checkbox, date (day/ISO week/month/quarter/year), relation, text or number field,
  measured by count or sum/average/min/max of a number, rollup or template field, optional stacking by a
  select/status/checkbox field, the page name (one part per page) or a relation (one part per related page; an entry
  linked to several pages counts in each part, and once in the group total). The kernel aggregates in one pass and returns only the summary (plus up to 10 sample
  entries per data point for the click menu); ECharts draws it. Kernel: av/layout_chart.go, model/attribute_view_chart.go,
  apicontract/av_chart.go; frontend: protyle/render/av/chart/ and assets/scss/business/_av-chart.scss.
  Sorting, grouping, conditional colours and paging do not apply to charts.
  Running total (`cumulative`): bar, horizontal bar and line charts of a count or sum show each group's value as the
  total up to that group (per series when stacked; the empty group keeps its own value), e.g. a balance-over-time line.
- Mask amounts: notebook menu → "Mask amounts in this notebook". Editors of a marked notebook paint numbers over
  (CSS custom highlight; documents are not modified), dates and times excepted, and charts show "•••" for values.
  Every marked notebook starts masked when the app loads; the eye button in the editor toolbar reveals it until the
  next load. The block being edited stays visible. Marked notebooks are kept in local storage `local-mask-notebooks`.
  Code: app/src/protyle/util/maskAmounts.ts, maskAmountsText.ts.
- Notebook PIN lock: notebook menu → "Lock with PIN…". A locked notebook is a closed notebook that the kernel only
  opens after `/api/notebook/unlockNotebookPIN` (model.Mount refuses it otherwise), so it is out of the tree, search,
  backlinks and embeds. Privacy lock only, files are not encrypted.
  - Relock: each notebook locks again after N minutes (default 15) without activity in that notebook: the editor
    reports pointer/key activity inside its pages or its part of the tree with `/api/notebook/touchNotebookPIN`.
    Also "Lock now", and on restart. Changing N (`setNotebookPINMinutes`) needs the PIN of a PIN notebook.
  - Guessing: PINs are checked one at a time; after 5 wrong PINs in a row every PIN is refused for 5 minutes,
    doubling at each new lockout up to a day. The counters are saved, so a restart does not reset them.
    PINs: PBKDF2-SHA256 in `conf/mods-notebook-lock.json` (not synced).
  - Side doors: `api.NotebookPINGuard` (registered before every route) refuses any request naming a locked notebook
    or a database placed in one of its pages (file API, history, database rendering, mirrors…), and the routes that
    read the whole workspace (full export, data snapshots) while any PIN notebook is locked. History search leaves
    out locked notebooks.
  Code: kernel/model/mods_notebook_lock.go, kernel/api/mods_notebook_lock.go, kernel/api/mods_notebook_lock_guard.go,
  app/src/util/notebookPIN.ts.
- Workflow "Mods API generate": push a commit to branch `mods-apigen` to get the generated schema/declarations as a
  gzip+base64 patch in the job log (for environments that cannot run the Go generator).
- Form view (layout `form`): the view's visible fields, in order, are the questions; Submit adds an item through
  `/api/av/appendAttributeViewDetachedBlocksWithValues`. Per-field settings (`setAttrViewForm`): required, default
  (fixed value, today, last used = value of the newest item matching the view filters) and "show only when" a
  select/status/checkbox field has given values. Rows are not returned (`formLast` carries the last values). Unsent
  answers survive re-renders. The editor ignores events from inside a form (`getAVTemplateInteractiveElement`), so
  typing, selecting and pasting in its inputs stay in the inputs. Code: kernel/av/layout_form.go, kernel/model/attribute_view_form.go,
  app/src/protyle/render/av/form/.
- Checks on a real instance: `mods-tests/` (API and browser checks run against the "mods-preview" build; see its README).
- Computer sound for the meeting recorder (Windows desktop app): `getDisplayMedia` from SiYuan's own local page gets
  the system "loopback" audio (what the PC plays: the other people in a Teams, Zoom or Meet call), with no picker.
  The my-siyuan-mods plugin records it with the microphone (stereo: mic left, call right) and drops the screen track.
  Refused for web content shown inside SiYuan, for screen-only requests and on other systems.
  Code: app/electron/startup/systemAudioCapture.ts (installed on the default session in bootstrap.ts).
- Bundled plugins (Windows installer): `app/bundled-plugins/<name>/` ships in the installer's resources. On the
  first plugin read after start, the kernel copies each one into the workspace when it is missing or older there, and
  adds it enabled to petals.json once (a user's later disabling stays). Bundled plugins load even before plugins are
  trusted (not when plugins are turned off). The only one is `meeting-connect`: on a PC without the meeting tools, it
  pairs with the meeting PC (the worker in the private meeting-test project), downloads the my-siyuan-mods plugin
  from it, turns plugins on and reloads; my-siyuan-mods then keeps itself up to date from the meeting PC.
  Code: kernel/model/mods_bundled_plugins.go, loadPetals in kernel/model/plugin.go, app/electron-builder.yml.
- draw.io editor included (Windows installer and Docker image): the build puts draw.io (jgraph/drawio, Apache-2.0,
  pinned release checked by SHA-256, without the Java server and the editor's dev sources) in `app/stage/drawio/`,
  served by the kernel's existing /stage route at /stage/drawio/. The my-siyuan-mods plugin opens its diagrams there,
  with no internet and no separate draw.io server.
  Code: app/scripts/fetch-drawio.mjs, run after the UI build in .github/workflows/desktop-build.yml and
  docker/Dockerfile.mods.
- Self-update without the installer (Windows): each build publishes `mods-build.json` (build time, Electron version,
  size and SHA-256 of every program file, written by app/scripts/mods-build-manifest.js from afterPack) and
  `mods-update.zip` (the program files without Pandoc) in release mods-windows. The app checks 2 minutes after start,
  then every hour, GitHub and the meeting PC set as WebDAV sync storage (its worker serves its own installed
  SiYuan read-only at /mods-update/), takes the newest build with the same Electron version, hard-links the unchanged
  files and downloads the others into `resources.next` next to `resources`, and checks every hash. When SiYuan quits,
  `mods-update.cmd` (cmd built-ins only) waits until `resources` is free and swaps the folders, or leaves everything
  as it was. A new Electron version still needs the installer: the app says so once. The kernel never downloads
  official installers in mods builds (they would replace the mods build).
  Code: app/electron/shared/modsUpdate.ts, kernel/model/mods_no_official_update.go, the Pack mods update steps of
  .github/workflows/desktop-build.yml, the publish job of .github/workflows/mods-windows.yml.
- Every output device for meeting recordings (Windows): `/ws/mods/system-audio` streams, as binary messages, the
  sound of every active output device (WASAPI loopback, re-listed every 3 s so a headset plugged in mid-call joins),
  mono float32 per device (kernel/modsaudio, encoding in Chunk.Encode). Electron's loopback only hears the default
  output, so a call app on a headset was missed. Local, authenticated admin requests only: never through a proxy
  or from another computer. The meeting plugin mixes the devices and falls back to Electron's capture on older builds.
  Code: kernel/modsaudio, kernel/server/mods_system_audio.go.
- Number charts show the view's description as their label when it has one ("Due today"), instead of the measure
  ("Count"). Code: app/src/protyle/render/av/chart/render.ts.
- Sync to your own storage without an account: WebDAV, S3 and local-folder sync work without signing in to a SiYuan
  account or buying its licence (`canSyncToOwnStorage`, `syncNeedsAccount` in kernel/model/mods_own_sync.go; the
  frontend's `isPaidUser` in app/src/util/needSubscribe.ts). SiYuan's own cloud still needs its subscription. The
  meeting worker serves such a WebDAV storage on the meeting PC, and my-siyuan-mods sets paired PCs up to sync through it.
- Every PC works on its own when the meeting PC is off: before an automatic, startup or exit sync, the kernel tries a
  3-second TCP connection to the WebDAV endpoint and skips the sync when it cannot connect (logged once per change).
  A sync started by hand still runs and shows its error. If an exit sync fails and the storage is then unreachable, the
  kernel exits anyway instead of staying in the background with the workspace lock. When the desktop app gives up
  waiting for a kernel that never answered, it stops that kernel process, so it cannot finish booting later and hold
  the lock (every later start then failed with "workspace is locked").
  Code: kernel/model/mods_sync_offline.go (hooks in syncAdmission and Close in conf.go),
  stopUnansweredKernel in app/electron/kernel/kernelBoot.ts.
