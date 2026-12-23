<div align="center">

# Sticky note

**Your notes, kept in your own home.**

A multi-user rich-text note-taking app built for fnOS NAS. Writing, search, encryption, version history, share links and backups all stay on your own disk.

[![Release](https://img.shields.io/github/v/release/yangzhenwei777/fnos-stickynote?display_name=tag&sort=semver&label=release)](https://github.com/yangzhenwei777/fnos-stickynote/releases)
[![CI](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml/badge.svg)](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/davyang/sticky-note)](https://hub.docker.com/r/davyang/sticky-note)
[![License](https://img.shields.io/github/license/yangzhenwei777/fnos-stickynote)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-fnOS%20%7C%20Linux%20%7C%20Windows-1d5ec4)](#quick-start)

English · [简体中文](README.md)

[Features](#features) · [Screenshots](#screenshots) · [Quick Start](#quick-start) · [Security](#security-and-privacy) · [Architecture](#architecture)

<img src="docs/images/pc-main.jpg" alt="Sticky note desktop UI" width="100%">

</div>

---

## Why Sticky note

- **Own your data**: notes, attachments and accounts live on your NAS. No telemetry, no third-party cloud relay, and backup targets are up to you.
- **One deployment for the whole family**: per-user data isolation, with the first registered user becoming admin.
- **Complete without the bloat**: rich text, full-text search, note encryption, folder access lock, version history, share links, WebDAV backup and a Windows offline client in one binary.
- **Simple to deploy**: install the fpk from the fnOS App Center, run Docker, or start a single binary. No Redis, no message queue, no external database.
- **Built for long-running NAS use**: Go + pure-Go SQLite, `CGO_ENABLED=0`, low idle footprint.

> Maintained up to **2.7.6** (current baseline 2.7.6 established 2026-12-23; previous baseline 2.7.4 read-only); see [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) for published builds verified on fnOS hardware, the slim portable Windows client, and full regression suites.

## Features

| Area | Capabilities |
|---|---|
| **Writing** | Rich-text formatting (4-tier line height, edit/preview typography parity, color reset/clear, `Ctrl` multi-selection batch ops), static & animated images, 8×10 table grid picker & cell merge/split / hover `+` insert, editor context menu, slash commands, global `Ctrl+F`/`Ctrl+H` find & replace, shortcuts panel, 3-second autosave |
| **Reading** | Reading/edit modes, pinned header, outline sidebar, independently scrolling content and outline, pointer-based wheel routing, All-Notes folder ownership dot |
| **Search** | SQLite FTS5 full-text index, LIKE fallback for short queries, `tag:` / `folder:` / `sort:` / `since:` / `until:` syntax |
| **Organization** | 3-level nested folders (quota 100) & PC drag-to-folder move, note pinning (>5 collapse), full-stack tags (create/custom sort/mobile filter & manage/cross-device sync), folder access lock, trash with restore, attachment lifecycle |
| **Security** | Per-note encryption, TOTP two-factor auth, security-question recovery, three-layer anti-brute-force, CAS conflict protection, XSS sanitization, CSP, global session revocation, default IPv4-only listener (`listen_ipv6` hot-toggle with risk confirmation), image pixel-bomb guards |
| **History** | Snapshot before each save, 10-minute auto snapshots, read-only preview and one-click restore, count/days/size retention limits |
| **Sharing** | Read-only public links, 1/7/30-day expiry, revocable, hashed tokens, global switch |
| **Backup** | Scheduled WebDAV backup, encrypted `.snbak` archives, integrity checks, master-key export/import |
| **Admin** | Disable/delete users, reset passwords, registration switch (closed by default after first admin), per-user quotas, audit logs with manual clear & configurable retention |
| **Clients** | Browser, PWA, responsive mobile, fnOS App / FN Connect, Windows offline client |
| **Interop** | Markdown / HTML / TXT import (auto-extracts embedded Base64 static & animated images), Markdown export (base64-embedded images), batch ZIP export, long-image PNG export |
| **Experience** | Adaptive dark mode (AAA dark-text contrast), uniform linear SVG lock icons, global blank-area native context-menu guard, 3-second auto-hiding desktop scrollbars, dedicated mobile layout, ~7.9 MB slim portable desktop build (system WebView2 + crash guard + optional external runtime) |

## Highlights

### Writing

- Rich-text formatting: headings, bold, italic, underline, strikethrough, quotes, code blocks (locked monospace), ordered/unordered lists, task lists, text & background color (with one-click Default / Clear buttons), fonts (8) and sizes (12–32px), 4-tier line height (with edit/preview/share/history typography parity), format painter, clear formatting, alignment, 0–5 indentation, `Ctrl` discontinuous multi-selection batch ops, custom editor context menu, links, dividers, undo/redo; tables support a visual 8×10 grid picker, hover `+` row/column insertion, cell merge/split, localized context menu, and persisted column widths.
- Slash commands: type `/` at the start of a paragraph to insert blocks, filter by keyword, navigate with arrow keys, confirm with Enter, close with Esc; the menu shows every item without a scrollbar, flips above the caret near the page bottom and follows the caret while scrolling.
- Animated & embedded images: click-insert, clipboard paste and drag-drop keep GIF / animated WebP / APNG frames intact; Markdown / HTML import extracts embedded Base64 images (including animated ones) into local attachments with resolution and rollback guards.
- Find & shortcuts: `Ctrl+F` / `Ctrl+H` open in-page find in both reading and editing views (replace in edit mode); toolbar buttons show their shortcuts on hover, plus a draggable shortcut reference panel.
- Autosave after 3 seconds of inactivity (serial queue with edit revision protection), or `Ctrl+S`. Reading and editing modes are separate; switching without edits does not bump timestamps.
- Markdown/HTML/TXT import with tables and task lists preserved; single-note Markdown export (with images embedded as base64), batch ZIP export, and windowed long-image PNG export.

### Reading

The reading view uses a pinned header and two independently scrolling columns:

- The title, edit/view toggle and more menu stay fixed while the body scrolls.
- The body and outline scroll independently; the outline remains visible when the body reaches the end.
- The wheel follows the pointer: over the body it scrolls the body, over the outline it scrolls the outline. A short outline or an outline at its boundary does not drag the body.
- Desktop note list, body and outline scrollbars appear while scrolling and hide after 3 seconds with a stable gutter; mobile hides scrollbars while keeping touch scrolling.
- The outline is built from h1–h3, appears with at least 2 headings, and is hidden on narrow screens and mobile. Task list checkboxes can be toggled directly in reading mode.

### Organization

- 3-level nested folders (quota 100), per-level ordering, PC long-press drag-and-drop move, and copy between folders; note pinning (with >5 collapse toggle); selecting a note in the All Notes view lights up a blue ownership dot next to its folder in the sidebar.
- Full-stack tags: edit tags via modal below the note title; collapsible sidebar tag section with `+` standalone tag creation, exact filtering, and 4-direction custom ordering; mobile tag filter/management synced across Web and Windows desktop.
- Folder access lock: password-gated hiding from all notes, search, trash, folder counts and exports; unlock lasts for the current session (HMAC-bound to user and session version) and re-locks on logout, password change or session expiry. This is an access lock, not a second layer of content encryption.
- Trash with restore; permanent deletion cascades to attachments, version history and share links.
- Attachments are validated by magic number, renamed with UUIDs, and managed through a staged → attached → orphan → delete_pending lifecycle with a 24-hour recovery window.

### Security

- **Per-note encryption**: AES-256-GCM with PBKDF2 (600,000 iterations) and bcrypt; each note has its own salt/nonce. Ciphertext is stored; the server never stores plaintext or your note password.
- **TOTP two-factor auth** with recovery codes, plus self-service password recovery via security questions.
- **Anti-brute-force**: IP, username and account layers, persisted in memory and SQLite; self-registration automatically defaults to closed once the first admin is created.
- **CAS optimistic locking**: stale saves return 409 instead of silently overwriting another device's changes.
- **Defense in depth**: bluemonday + DOMPurify sanitization, CSP, external images stripped, plain-text list previews (eliminating `v-html` XSS), dual JWT with `token_version` global revocation.
- **Default IPv4-only listener**: public IPv6 port listening is disabled by default (`tcp4 0.0.0.0:<port>` + fnOS gateway `app.sock`) to prevent accidental exposure on IPv6-enabled NAS devices; admins can hot-toggle `listen_ipv6` (`IPV6_V6ONLY=1`, no restart) under System Config → All Configs after acknowledging an explicit security risk warning.
- **Backup security**: encrypted `.snbak` archives, per-file hashes, integrity verification before restore, encrypted WebDAV credentials, exportable master key.

> Encrypted-note passwords cannot be recovered or reset by an admin. The folder access lock is a visibility lock, not content encryption; a forgotten folder password requires server-side intervention.

### History and sharing

- A snapshot of the previous state is stored in the same transaction before each save; changed notes get automatic snapshots every 10 minutes with hash deduplication.
- History supports read-only preview and one-click restore; the current state is snapshotted before restoring, so the restore itself can be undone.
- Default retention: 50 versions per note / 180 days / 2GB total, configurable in System Settings. Setting the per-note count to 0 stops new history while keeping existing history.
- Share links (`/share?t=...`) are read-only, valid for 1/7/30 days (default 7), and revocable. Tokens are returned once at creation and stored only as SHA-256 hashes. Public pages use `noindex` / `no-store` and display only the title, content and updated time.
- Encrypted notes cannot use history or share links.

### Backup and administration

- Scheduled WebDAV backups to any WebDAV provider, with configurable retention.
- Encrypted backup archives with integrity checks; corrupt backups are rejected before restore.
- Admin features: user disable/delete/password reset, registration switch, per-user note/storage/note-size quotas, searchable audit logs with manual clear and configurable retention (default 180 days).

### Clients

- **Browser / PWA**: responsive desktop and mobile layouts, installable, adaptive dark mode (AAA dark-text contrast), global blank-area native context-menu guard.
- **fnOS**: fpk installation (x86/amd64 and ARM64), fnOS App / FN Connect / browser access, default IPv4-only TCP + unix socket (`app.sock`) dual listening (opt-in hot-toggle IPv6) with two-stage orphan cleanup and self-healing across upgrades.
- **Windows desktop**: slim portable Wails client (~7.9 MB archive) with local SQLite, atomic transactional outbox writes, incremental sync and generational store swapping, a four-way conflict center, DPAPI-encrypted credentials, self-signed HTTPS certificate trust & manager, native file dialogs, native multi-modal clipboard paste (text/bitmap/local animated files), portable `.snbak` backup, manual update checks, 2FA device metadata, and system WebView2 with a startup crash sentinel & tiered safe rendering (plus optional external WebView2 `156.0.4314.50` runtime pack).
- **Docker**: `davyang/sticky-note` for `linux/amd64` and `linux/arm64`.

## Screenshots

| Desktop · Reading & outline | Desktop · Dark mode |
|---|---|
| ![Desktop reading view](docs/images/pc-main.jpg) | ![Dark mode](docs/images/pc-dark.jpg) |
| **Desktop · Editor & `/` slash menu** | **Desktop · Version history preview** |
| ![Rich-text editor](docs/images/pc-editor.jpg) | ![Version history](docs/images/pc-history.jpg) |

**Login-free read-only share page**

<img src="docs/images/pc-share.jpg" alt="Sticky note public share page" width="100%">

**Mobile views (Note list · Reading view · Dark mode)**

| Mobile · Note list | Mobile · Reading view | Mobile · Dark mode |
|---|---|---|
| ![Mobile note list](docs/images/m-list.jpg) | ![Mobile reading view](docs/images/m-note.jpg) | ![Mobile dark mode](docs/images/m-dark.jpg) |

> Historical note: screenshots captured from **2.6.8**.

## Quick Start

### fnOS (recommended)

1. Download the latest `StickyNote-<date>-<version>.fpk` from [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) (x86/amd64 and ARM64 builds supported).
2. fnOS App Center → Manual install → upload the fpk.
3. Set the LAN port in the wizard (default `13389`; fnOS App / FN Connect use the local `app.sock` gateway); the JWT secret is generated and persisted automatically.
4. Open the app and register the first account; it becomes admin automatically. Public self-registration is disabled by default afterward — add family accounts from Admin → Users or temporarily toggle registration in Settings.
5. Enable TOTP in settings and set a separate password for sensitive notes.

### Docker

```bash
docker run -d --name sticky-note \
  -p 13389:13389 \
  -v sticky-note-data:/app/data \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  davyang/sticky-note:2.7.6
```

For production, pin a specific release tag (such as `2.7.6`); `latest` is available for quick evaluation. Data lives in `/app/data` (SQLite, attachments and `.jwt_secret`); back up that directory. The container uses plain TCP mode; the fnOS unix-socket gateway is only used by the fpk deployment.

### Standalone binary / Build from source

Requires Go 1.26.12+ and Node.js 22+; the desktop build also needs Wails CLI v2.16.0 and a Windows build environment.

```bash
make build          # builds release/<version>/sticky-note for current platform
./release/2.7.6/sticky-note
# http://localhost:13389 (the first registered user becomes admin)
```

Other targets:

```bash
make cross-compile  # Linux amd64/arm64, macOS amd64/arm64
make build-fpk      # fnOS fpk package
```

The Windows portable build uses `desktop/scripts/build-desktop.ps1`.

### Windows desktop

1. Download `sticky-note-desktop-<version>-windows-amd64.zip` and its `SHA256SUMS` from [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases).
2. Extract and run `sticky-note-desktop.exe` (no installer or registry writes).
3. Portable data lives in `sticky-note-data/` next to the exe (`portable.mode`); launches directly on system WebView2 (~7.9 MB archive, zero first-run unpacking). For extreme compatibility environments, optionally drop the standalone `webview2-runtime-156.0.4314.50.tar.xz` pack from Releases next to the exe for automatic takeover.
4. Connect to a remote NAS or use the local offline workspace; changes sync incrementally when online.

### Environment variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `13389` | Service port |
| `DATA_DIR` | `./data` | Data directory; SQLite database and master key derive from it |
| `UPLOAD_DIR` | `$DATA_DIR/upload` | Attachment storage directory |
| `JWT_SECRET` | random | JWT signing secret; generated and persisted to `$DATA_DIR/.jwt_secret` when unset |
| `COOKIE_SECURE` | auto | Force the Cookie Secure flag; defaults to HTTPS detection |

> For production, enable HTTPS through the fnOS reverse proxy and set `COOKIE_SECURE=true`.

## Security and Privacy

| Layer | Measures |
|---|---|
| Transport | HTTPS recommended; `COOKIE_SECURE` follows HTTPS; tokens never placed in URLs |
| Authentication | bcrypt password hashing; dual JWT; TOTP; recovery codes; security-question recovery |
| Sessions | `token_version` global revocation on password change, logout or user disable |
| Content | Per-note AES-256-GCM; ciphertext at rest; server never stores note passwords |
| Input | Server and client XSS sanitization; CSP; external images stripped; tiered request-body limits (100MB note / 120MB HTTP body cap) |
| Access | Per-user isolation; folder access lock enforced across all exits; expiring and revocable share links; `noindex` public pages |
| Brute force | IP / username / account rate limits, persisted in memory and SQLite |
| Attachments | Magic-number validation; UUID names; lifecycle state machine; grace-period recovery |
| Backup | Encrypted `.snbak`; per-file hashes; integrity check before restore; encrypted credentials |
| Dependencies | Pinned builds and CI; govulncheck / npm audit baseline diff (`npm audit` 0 vulnerabilities in 2.7.6; Go server & desktop `govulncheck` baselines each carry 2 unreachable advisories); SBOM delivery |

The project has completed four rounds of independent third-party security auditing and maintains a vulnerability baseline for known findings. Security-sensitive paths are fail-closed: invalid states, corrupt backups and untrusted attachments are rejected rather than allowed.

## Architecture

```mermaid
flowchart LR
  B[Browser / PWA] -->|HTTP :13389| S[Go server]
  F[fnOS App / FN Connect] -->|fnOS gateway / app.sock| S
  D[Windows desktop] -->|local SQLite + incremental sync| S
  S --> DB[(SQLite WAL + FTS5)]
  S --> U[Attachment storage]
  S --> W[WebDAV encrypted backup]
```

| Layer | Technology |
|---|---|
| Backend | Go 1.26.12, Gin 1.10.1, SQLite (modernc.org/sqlite, pure Go, no CGO), single binary |
| Frontend | Vue 3.5, Vite 8.4.4 (rolldown), Element Plus 2.8, Tiptap 3.31, Pinia |
| Desktop | Wails v2.16.0, local SQLite, system WebView2 + startup crash guard (optional external WebView2 156.0.4314.50 pack) |
| Packaging | fnpack 1.2.3, multi-arch Docker (amd64 / arm64) |
| Testing | Go test (race), Vitest, Playwright E2E, smoke / migration / edge scripts, VM regression |

## Quality

Latest release verification (2.7.6, 2026-12-22):

| Gate | Result |
|---|---|
| Go tests | server 18 / 18 test packages (22 built) + desktop 7 / 7 packages green (CI runs `-race` and coverage gates); gofmt / vet clean |
| Frontend unit tests | Vitest 604 / 604 (77 files); ESLint 0 · Stylelint 0 |
| Integration & E2E suites | Smoke 514 / 514, migration 35 / 35, edge 36 / 36, Playwright E2E 207 / 207 (§1–§55) |
| Real-device fnOS check | Data-preserving upgrade, IPv4-only default + `app.sock` gateway (opt-in hot-toggle IPv6 listener), and slim Windows desktop client verified |
| Desktop release gate | Slim portable zip ~7.9 MB (`exe -version=2.7.6`), system WebView2 + startup crash guard + optional external 156 runtime pack, brand icons and zero-TCP-listener checks GREEN |
| Dependencies | Go 74 modules / npm 44 direct dependencies; live `npm audit` 0 vulnerabilities, Go server & desktop `govulncheck` baselines each hold 2 unreachable entries (`GO-2026-5932` / `GO-2026-7038`) |

CI also runs `go test -race` (server + desktop), 21-package coverage gates (15 server + 6 desktop), hotspot-lines & coverage-matrix gates (103 APIs + 13 routes, 0 gaps), zero-warning ESLint & Stylelint, govulncheck / npm audit baseline diff, SBOM gate, Playwright E2E, secret scanning, VERSION/manifest consistency checks, and fpk structure/version assertions.

## Design boundaries

The following are intentionally out of scope:

- Real-time collaborative editing.
- Real-time sync; the desktop client uses incremental sync with user-resolved conflicts.
- Multi-tenant SaaS.
- Encrypted notes do not enter version history and cannot be shared.
- The folder access lock is not content encryption; there is no in-app password reset.
- Desktop two-factor authentication requires a code on every login; trusted-device bypass is not supported.

These are deliberate boundaries to keep personal and family note-taking secure, simple and maintainable.

## Documentation

| Document | Contents |
|---|---|
| [App introduction](docs/app-introduction.md) | Feature overview, deployment and first use |
| [Changelog](CHANGELOG.md) | Per-release changes and fixes |
| [Security policy](SECURITY.md) | Vulnerability reporting and policy |
| [Desktop build](desktop/README.md) | Windows client build notes |
| [Docker image](https://hub.docker.com/r/davyang/sticky-note) | Tags, architectures and pull instructions |

## Contributing

Issues and pull requests are welcome. Before submitting:

1. Search for an existing issue first.
2. Include tests for code changes and make sure `go test ./...`, `npm run test` and `npm run lint` pass.
3. Report security vulnerabilities privately through GitHub Security Advisories, not in a public issue.

## License

This project is licensed under the **GNU Affero General Public License v3.0 or later (AGPL-3.0-or-later)**. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

> Historical note: releases up to and including v2.6.3 remain available under the MIT License. The `main` branch from the relicense commit onward, and future releases, are licensed under AGPL-3.0-or-later. Previously distributed copies, images, and packages are unaffected.

---

<div align="center">

**Sticky note** · Keep your notes at home.

If this project helps you, a star is appreciated.

</div>
