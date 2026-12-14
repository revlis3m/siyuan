# Handoff: SiYuan does not open when the meeting PC is off

Branch `mods-fix-offline-sync` (based on `mods` at `d7a6657898`). The same commit was pushed as `mods-check-offline-sync`
to run CI without publishing. Nothing is merged into `mods`. Written 2026-12-14.

## The problem

Design goal: every PC works on its own; the meeting PC (WebDAV `http://192.168.10.107:47831/`, sync directory `main`)
is only a sync point. On the work laptop SiYuan would not open on 2026-12-14.

## What the logs showed

Logs: Electron `~\.config\siyuan\app.log`, kernel `C:\Users\MansourGueye\SiYuan\temp\siyuan.log`.

- **Sync at startup never blocks opening.** On 2026-12-13 the meeting PC was off: SiYuan opened, sync failed after
  ~20 s with "connection attempt failed", the app kept working.
- **2026-12-14 08:16:49:** Electron started kernel pid 39556 and polled `/api/system/version` for ~38 s
  (15 attempts, `VERSION_QUERY_ATTEMPTS` in `app/electron/kernel/kernelBootBudget.ts`). The kernel only finished
  booting at 08:17:43 (54 s; every other start in the logs took 1-2 s). Electron gave up at 08:17:27 and sent an HTTP
  shutdown, which failed because the kernel was not listening yet. **The kernel kept running and held
  `<workspace>\.lock`.**
- Every relaunch after that started a new kernel that exited with code 24 ("workspace is locked") and retried for
  90 s (`LOCK_RETRY_DEADLINE_MS`), ~25 times. Fixed on the spot by ending SiYuan.exe and SiYuan-Kernel.exe.
- **Link with the meeting PC: exit sync.** In `Close()` (`kernel/model/conf.go`), a failed exit sync sets
  `exitCode = 1` and returns without exiting, so the UI can ask what to do. Five exits in the log start
  "sync before exit" and never reach "exited kernel": the kernel stays alive holding the lock, and the next start fails
  the same way.
- Two syncs hung 32 and 37 minutes (`cloud=1954s`, `cloud=2235s`) while the meeting PC was unreachable, even though
  the WebDAV timeout is 60 s.
- The 54 s kernel start happened before the kernel's first log line (no network, no sync there). Most likely
  Windows Defender scanning the 276 MB `SiYuan-Kernel.exe` after wake / after the self-update swapped files. Not
  proven.
- That day the laptop was on 192.168.2.86, the meeting PC on 192.168.10.x: unreachable by design.

## What was changed (commit "mods: every PC works on its own when the meeting PC is off")

1. `kernel/model/mods_sync_offline.go` (new):
   - `syncStorageAddress`: host:port of the WebDAV endpoint (80/443 default); empty for S3, local, SiYuan cloud.
   - `syncStorageUnreachable`: 3 s TCP dial (`dialSyncStorage`, replaceable in tests); logs once per state change.
   - `exitSyncFailedOffline`: true when the exit sync failed, was not canceled, and the storage is unreachable now.
2. `kernel/model/sync.go`, end of `syncAdmission`: when not `byHand` and the storage is unreachable, return false.
   Automatic, startup and exit syncs are skipped; a sync started by hand still runs and shows its error.
3. `kernel/model/conf.go`, exit sync in `Close()`: if the sync fails and `exitSyncFailedOffline`, log and keep
   exiting instead of `exitCode = 1`.
4. `app/electron/kernel/kernelBoot.ts`: `stopUnansweredKernel` kills the kernel process this startup spawned when the
   version wait is exhausted (marked as an expected exit, so no error window). That kernel can no longer finish booting
   later and hold the lock.
5. Tests: `kernel/model/mods_sync_offline_test.go` (address parsing, unreachable, `syncAdmission` per sync kind,
   exit failure cases); `app/electron/kernel/kernelBoot.test.ts`: fake spawn has `exitCode`/`kill`, the hanging-version
   test asserts the kill, new test "a kernel that never answers its version is stopped...".
6. `.github/workflows/mods-image.yml`: CI runs the new Go tests (`SyncStorage|SyncAdmissionSkips|ExitSyncFailedOffline`)
   and `electron/kernel/kernelBoot.test.ts`.
7. `MODS.md`: entry describing the change.

## Verified

- Kernel builds on Windows: `CGO_ENABLED=1 go build -tags "fts5 sqlcipher"` in `kernel/` (Go 1.27.4 and WinLibs
  MinGW gcc 16.2 installed with winget on the work laptop; first build ~12 min).
- `gofmt` and `go vet ./model` clean for the changed files.
- `go test -tags "fts5 sqlcipher" ./model -run "SyncStorage|SyncAdmission|ExitSyncFailedOffline|S3SyncIgnores|ExitSync|BootSync|Close"`
  passes.
- Full `./model` + `./api` on Windows: 3 failures that fail identically on unmodified `mods`
  (`TestChatGPTBindingInterruptedSaveRecovery`, `TestJunctionWorkspaceTemplatesAndAppearanceExport`,
  `TestIsPathInTemplatesDirJunctionWorkspace`), 2 flaky Defender "Access is denied" rename failures, and the `model`
  package hitting the 40 min timeout. Not caused by this change.

## Not verified / left to do

1. **CI result** of the `mods-check-offline-sync` runs ("Mods image" run 49275953302, "Mods Windows installer" run
   49275953364): not checked. The Electron change and its test were never run (no Node on the work laptop); the
   "Editor tests" step of Mods image runs them. Check with `gh run list -R revlis3m/siyuan --branch mods-check-offline-sync`.
   If you push this handoff commit to `mods-check-offline-sync`, CI runs again.
2. **Manual test on Windows** with the CI installer artifact (`siyuan-win.exe` from the Mods Windows installer run):
   - Meeting PC off / other network: SiYuan opens, no sync error popup at startup, kernel log has
     "sync storage [...] is unreachable" once; quitting closes SiYuan-Kernel.exe within seconds.
   - Meeting PC on: sync works as before.
   - Sync button by hand with the meeting PC off: shows the network error.
3. **Merge into `mods`** after that: `git switch mods && git merge --ff-only mods-fix-offline-sync`, add the
   `CHANGELOG-mods.md` entry (`### mods.<n>`; n = run number of the Mods image run on `mods`), push. Pushing `mods`
   publishes the Docker image and the `mods-windows` release, and every PC self-updates from it. Remove this
   HANDOFF file before merging, or keep it out of `mods`.
4. **Optional follow-ups:**
   - Hung syncs (32-37 min) despite the 60 s WebDAV timeout: find which request ignores the timeout (dejavu / gowebdav
     `ReadStream`, or retries). Matters when the meeting PC goes away in the middle of a sync.
   - Slow kernel start: give the version wait more time while the spawned kernel process is still alive (it only
     answered after 54 s), instead of giving up at ~38 s.
   - Windows Defender: exclusions for `C:\Users\MansourGueye\Documents\Siyuan` (app), `%LOCALAPPDATA%\go-build` and
     `%USERPROFILE%\go` would speed up starts and builds and stop the flaky test failures. Your decision / IT's.
   - The Electron startup never connects to a kernel already running for the same workspace (pid in
     `~\.config\siyuan\port.json`); it only waits 90 s and shows "workspace is locked". Reusing or stopping that kernel
     would recover from any leftover kernel, not only the case fixed here.

## Prompt for the next session

```
I'm continuing work on my SiYuan fork (github.com/revlis3m/siyuan, custom work on branch `mods`, commits prefixed
"mods:"; my other repo revlis3m/siyuan-perso holds the VM plugin/coaches/backup). Read HANDOFF-offline-sync.md on
branch `mods-fix-offline-sync` first: it explains the bug (SiYuan would not open because a leftover kernel held the
workspace lock; the meeting PC WebDAV sync on exit was one cause), what was changed, what was verified and what is left.

Do this, in order:
1. Check the CI runs of branch mods-check-offline-sync (gh run list -R revlis3m/siyuan --branch mods-check-offline-sync)
   and fix any failure, especially the Electron test in app/electron/kernel/kernelBoot.test.ts, which was never run.
2. Help me test the Windows installer from that CI run with the meeting PC off and on (steps in the handoff).
3. When I confirm it works: merge into `mods` (fast-forward), add the CHANGELOG-mods.md entry, drop
   HANDOFF-offline-sync.md, and push only after I say so (pushing `mods` publishes the image and the Windows update).
Then propose the optional follow-ups from the handoff, starting with the syncs that hang far past the 60 s timeout.
```
