# Changelog

## Unreleased

- License: relicensed from MIT to AGPL-3.0-or-later. Releases up to and including v2.6.3 remain available under the MIT License.

## 2.7.0

- Admin Operation Logs management: added a "Clear Logs" danger button with popconfirm next to "Reset" in the Admin Logs page (`DELETE /api/logs`), clearing historical records while retaining one audit entry ("清除日志") and recording a structured `admin_logs_clear` audit event.
- Admin Operation Logs retention policy: added `admin_log_retention_days` to System Config → All Configs (default `180` days, range `0~3650`, `0` = keep forever). Expired rows are automatically cleaned on startup, every 24 hours, and immediately upon config update via signal.
- UI layout fix: fixed inconsistent horizontal spacing between filter inputs and action buttons in the Admin Logs filter bar by removing Element Plus's extra `.el-button + .el-button` left margin so all items share uniform `12px` flex gap with responsive wrapping.
- No breaking schema changes, no new runtime dependencies.

## 2.6.9

- Windows desktop client slimming & crash protection (Plan A): the default portable zip drops from ~272 MB to **~7.7 MB** (-97%) by using the system WebView2 Evergreen runtime instead of bundling ~252 MB Fixed Version inside the main archive. Added a startup crash sentinel (`startup-guard.json`) with automatic tiered safe rendering fallback (`safe_gpu` → `safe_full` → Chinese recovery guidance), CLI flags (`--safe-mode` / `--disable-gpu` / `--reset-safe-mode`), one-click standard rendering restore in Profile → Account & Device, and an optional standalone trimmed compatible WebView2 156 pack (`webview2-runtime-156.0.4314.50.tar.xz`, 183.6 MB) that auto-extracts when placed next to the exe.
- Desktop client UX: added manual "Check for Updates" against GitHub Releases (never phones home automatically, never auto-downloads), surfaced local device name / last revalidation / last TOTP verification timestamps in Account & Device (preserving per-login 2FA verification), and polished section & button spacing in the Account & Device settings panel.
- Server & editor fixes: fixed `tableExt.parseCellColWidth` logical column mapping for legacy merged tables with `colspan`/`rowspan`, added `ServeUpload` regression tests for Windows lowercase drive paths and access control, fixed a `RestorationGate` `TryEnterRequest` high-concurrency polling livelock, and refreshed Go `govulncheck` vulnerability baselines ahead of 2026-12-31 expiry (server 231→1, desktop 1→1, renewed to 2027-06-30).
- No breaking schema changes, no new runtime dependencies.

## 2.6.8

- Security & data consistency: bootstrap snapshots now build a fresh allowlisted SQLite database (eliminating non-first-user FK failures and freelist/sensitive-table residue; download strictly scoped to owner); folder access locks enforced across all mutation/trash/public-share exits; `sync/push` enforces HTML sanitization, note/content quotas, and encrypted-column updates; TOTP/password `bcrypt` moved out of write-lock transactions; `RestorationGate` atomic TOCTOU fix and graceful background-worker draining.
- Frontend security & UX: eliminated `v-html` XSS risk in note list previews, tightened `DOMPurify` style/input allowlists, unified single-flight session refresh, hid unimplemented desktop-only 501 menu entries, fixed Workbox `/api/` and `/uploads/` `NetworkOnly` rules, dark-mode primary button hover, and poster syntax highlight CSS.
- Desktop client reliability: fixed worker re-attachment on bootstrap failure, single-flight token exchange drain, cross-server portable import rebind guard, `SENDING`/`CONFLICT` outbox head-of-line blocking, folder ID remapping on generation carry-over, and WebView2 runtime trimming with atomic upgrade refresh.
- Performance & fnOS lifecycle: narrowed `notes_fts_au` trigger to `OF title, content_text`, added 4 idempotent composite indexes, paginated history snapshots, excluded `/api/sync/snapshot/` from gzip, allowed clearing `cors_origins`, and hardened fnOS `cmd/main` two-stage orphan sweep, `app.sock` self-heal, and `$TRIM_TEMP_LOGFILE` diagnostics.

## 2.6.7

- All-notes view: selecting a note (preview/edit) now shows a small blue dot next to the folder that owns it in the left folder list, so the note's folder is identifiable at a glance.
- The dot uses the same style as the selected-note dot in the note list; it follows selection changes and disappears when no note is selected. Applies to the default "My Notes" folder and custom folders, and only in the All Notes view.
- Pure front-end change: no schema, API, backend or dependency changes.

## 2.6.6

- Autosave: saves now run through a serial queue keyed by an edit revision, so a stale save response can no longer overwrite newer input; pending saves are flushed before switching notes.
- Sync integrity: local business writes (note and folder mutations, restore, reorder, batch delete, trash purge) commit together with the desktop Outbox in a single transaction; sync cursor, state parsing and JSON serialization errors now fail closed instead of being ignored.
- Toolchain: Go 1.26.11 across server, desktop, CI and Docker images (GO-2026-6859).
- Large payloads: the default HTTP body limit is raised to 120 MB so 100 MB notes fit with JSON overhead; the business (100 MB) and transport (128 MB) caps are unchanged.
- Engineering: logger Init/Close lifecycle serialized (fixes handle leaks and Windows log-file delete failures); shared cross-boundary error contract fixture; Stylelint added to lint; desktop disables the Service Worker; web PWA precache slimmed; the editor is split into async chunks; `minimatch`/`glob` pinned via overrides.
- No schema changes. Only build-tooling devDependencies (Stylelint/postcss-html) and two transitive security override pins were added; runtime dependencies unchanged.

## 2.6.5

- Mobile System Config → All Configs: long unbroken values such as the CORS allowlist now wrap inside the card instead of causing horizontal scrolling.
- Desktop unchanged. No schema, API or dependency changes.

## 2.6.4

- Scrollbars: the PC note list, viewer and editor show a faint scrollbar while scrolling and hide it 3 seconds after scrolling stops; mobile hides scrollbars entirely while keeping scrolling functional.
- Mobile list page: restored 16px side padding and top spacing; removed the constant 56px false scroll on the profile page; header/sidebar logo now uses the app icon.
- System Config: added cards for history versions per note, retention days and total size cap; the all-config API no longer exposes five internal marker flags.
- No schema changes, no new dependencies.

## 2.6.3

- Reading layout: the title bar stays pinned; content and the right outline scroll independently; the outline remains visible when content reaches the bottom.
- Wheel routing follows the pointer: content scrolls content, outline scrolls outline. When the outline has no overflow or reaches its top/bottom, the wheel is ignored and does not move the content.
- The outline scrollbar appears while scrolling and hides 3 seconds after scrolling stops.
- No schema changes, no new dependencies.

## 2.6.2

- Note menu UX: fixed item order and a 140px minimum width; encrypted notes show only "Decrypt" until the view password is entered, then the full menu (History / Share are disabled with a "decrypt first" hint).
- History retention is configurable in System Config → All Configs: max versions per note (0 = stop creating new history), retention days, and a global size cap. The database is the runtime source; environment variables only seed the first creation. Per-note trimming happens on every save, and config changes trigger an asynchronous cleanup.
- All-config page copy cleanup: removed version/ticket references, renamed the legacy flag key, and removed the obsolete `allow_external_images` key. Existing databases are refreshed on startup.
- No schema changes, no new dependencies.

## 2.6.1

- Upgrade/restart hardening: `stop` now sweeps every leftover process by the app binary path (not just the pidfile PID), waits for exit and removes a stale `app.sock`; `start` clears the socket first and fails closed if the port is already served by an untracked instance.
- VM upgrade harness now asserts exactly one instance, socket presence, Unix/TCP health, gateway API 200 and no "Bad Gateway" response.
- CI: multi-arch Docker builds use `$BUILDPLATFORM` + `TARGETARCH` cross-compilation instead of QEMU rebuilding npm/vite/Go for arm64.
- No schema changes, no new dependencies.

## 2.6.0

- Share links for non-encrypted notes: create a read-only public link from the note menu with a 1 / 7 / 30-day expiry.
- The 32-byte random token is returned only once; only its SHA-256 hash is stored. Links can be revoked at any time and stop working immediately.
- Public page `/share?t=<token>` needs no login, sends `noindex` / `no-store`, and shows only the title, content and updated time.
- Encrypted notes cannot be shared; a global `share_enabled` switch is available in the admin settings.
- Folder-lock and ownership checks apply; create/revoke events are audited; share rows are removed with permanent deletion, trash purge and user deletion.
- No new dependencies.

## 2.5.0

- Version history for non-encrypted notes: the previous state is captured before every save, and a background job adds an automatic snapshot every 10 minutes for changed notes (content-hash deduped).
- Note menu → Version history: list (time / source / size), read-only preview, one-click restore. Restoring first snapshots the current state, so the restore itself can be undone.
- Retention defaults: 50 versions / 180 days / 2 GB (`HISTORY_MAX_PER_NOTE`, `HISTORY_RETENTION_DAYS`, `HISTORY_MAX_TOTAL_MB`). Cleanup runs in a single transaction and rolls back on any failure.
- History is removed with permanent note deletion, garbage collection of the trash, and user deletion.
- Boundary: encrypted notes are excluded in this version; history is server-side only (desktop shows a hint to view it in the web app). No new dependencies.

## 2.4.0

- Search syntax: `q` now accepts `tag:`, `folder:` (quote names containing spaces), `sort:updated|created|title`, `since:YYYY-MM-DD` and `until:YYYY-MM-DD`. Unrecognized or invalid tokens fall back to plain keywords. All values are parameterized.
- Editor: typing `/` at the start of a paragraph opens an insert menu (headings 1–3, bullet/ordered/task lists, quote, code block, table, divider) with keyword filtering, arrow-key navigation, Enter to run and Esc to close.
- Reading view: notes with two or more headings (h1–h3) show a sticky outline on the right; click to jump. Hidden on narrow screens and mobile.
- No schema changes, no new dependencies.

## 2.3.3

- Refactor: the six oversized Vue components (note list, editor toolbar, note workspace, profile, sidebar, desktop account card) are now all under the 800-line soft limit. Logic moved into composables; profile tabs became child components; list/profile styles moved to shared prefixed CSS. Zero UI or behavior change (templates/styles byte-compared against the 2.3.2 baseline).
- fpk: full icon set (icon_0/64/128/256/512, 512 root icon) and stricter package assertions (ELF arch, single binary, CRLF, transparent icon corners).
- No schema changes, no new dependencies.

## 2.3.2

- Fix: opening a note, entering edit mode without changing anything, then switching back to preview no longer marks the note as modified or moves it to the top of the list.
- Root cause: the editor's normalization of stored HTML (line breaks, link `target/rel`, `b`→`strong`, `div`→`p`, style order, table width projection) was treated as a user edit.
- Fix A: the editor flush baseline now uses the editor's normalized HTML (captured synchronously on `onMount`).
- Fix B: the save layer keeps a `title/content/tags` baseline and skips no-op writes entirely.
- Shared by desktop and web; no schema changes, no new dependencies.

## 2.3.1

- Desktop/web API contract alignment: the "Export all" summary now reports "N notes in encrypted folders"; the note list re-sorts by updated time after saving on desktop; operations on locked folders return 423 with an "unlock first" message; restored notes expose `folder_locked`; moved notes return `version`; desktop `public-config` carries the default trash retention days.
- No schema changes, no new dependencies.

## 2.3.0

- Folder encryption (access lock): any folder can be encrypted from its context menu. Once locked, its notes disappear from all notes/search/tags/trash/counts/exports; unlock per session with the folder password; relocks on logout, browser tab close, or desktop app exit. Orthogonal to per-note encryption. "Export all" follows the current unlock state. No in-app password reset — recovery is admin-side only.
- Backend adds three columns (`is_encrypted`, `encrypt_password_hash`, `encrypted_at`), lock/unlock endpoints and HMAC unlock grants bound to user/token version/password fingerprint; every read path fails closed; locked-folder writes/deletes return 423 `FOLDER_LOCKED`; the desktop keeps unlock state in process memory; sync payloads carry the lock fields (absent = keep current lock state).
- No new dependencies.

## 2.2.2

- New: export a note as a long image (PNG) from the note view "more" menu — fixed 800px light poster layout with title/date header and footer, task-list checkboxes rendered as static symbols, same-origin images inlined automatically. The menu entry sits above "Download" with a divider; long code lines soft-wrap in the exported image instead of being clipped.
- Very long notes are handled by windowed PNG encoding (no canvas height cap), with adaptive DPR fallback for size/sharpness balance.
- Markdown export now embeds images as base64 data URIs (single-file, renders in Typora/VSCode/Obsidian); failed or non-whitelisted sources gracefully fall back to the original reference.
- Table column widths resized in the editor are now persisted and preserved across read/preview/long-image views (new colgroup/col whitelist on both backend sanitizer and frontend sanitizer, plus visible drag handles).
- Encrypted notes require the note password before export; the plaintext is rendered in-browser only (nothing is stored, quota-free, excluded from backups).
- New dependency: @zumer/snapdom 3.5.0 (MIT, zero runtime dependencies), loaded lazily on first export.

## 2.2.1

- Preview: empty paragraphs now keep the same line height as the editor, so blank lines no longer collapse in read/preview mode.
- TXT import (and plain-text paste) now creates one paragraph per line, so block formatting (e.g. heading) applies to a single line instead of the whole block.
- Markdown paste is handled by the official editor paste hook (single insert) with a tightened trigger regex; plain text like `-2026` lists is no longer misconverted.
- Long unbroken tokens (Base64/URLs) now wrap in preview containers.
- Notes imported via the web UI now land in the currently selected folder.
- New admin endpoint and button to clear finished backup job records (running jobs are always preserved).

## 2.2.0

- Unified fnOS gateway mode: unix socket + TCP dual-track listeners.
- Desktop client improvements for session recovery, bootstrap visibility and local-first sync.
- CORS handling for fnOS App / FN Connect relay forms.
- Security hardening and dependency updates.

## 2.1.x

- Mobile startup fixes, CORS refinements and admin route compatibility.
- Blob payload channel and binding-layer timeout guards.
- Desktop sync and session recovery improvements.

## 2.0.0

- First public-facing stable baseline.
- Rich-text notes, full-text search, encryption, TOTP, multi-user isolation.
- fnOS FPK packaging and Windows desktop client.

Earlier changes are summarized in GitHub Releases.
