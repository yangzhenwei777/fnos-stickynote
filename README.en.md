<div align="center">

# Sticky note

**Your notes, kept in your own home.**

An open-source, multi-user rich-text note-taking app built for fnOS NAS and private clouds.  
Writing, search, encryption, version history, share links, scheduled backups and Windows offline sync — all running on your own disk.

[![Release](https://img.shields.io/github/v/release/yangzhenwei777/fnos-stickynote?display_name=tag&sort=semver&label=release)](https://github.com/yangzhenwei777/fnos-stickynote/releases)
[![CI](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml/badge.svg)](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/davyang/sticky-note)](https://hub.docker.com/r/davyang/sticky-note)
[![License](https://img.shields.io/github/license/yangzhenwei777/fnos-stickynote)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-fnOS%20%7C%20Linux%20%7C%20Windows-1d5ec4)](#quick-start)

English · [简体中文](README.md)

[Features](#features) · [Screenshots](#screenshots) · [Quick Start](#quick-start) · [Security](#security-and-privacy) · [Architecture](#architecture) · [FAQ](#faq)

<img src="docs/images/pc-main.jpg" alt="Sticky note desktop UI" width="100%">

</div>

---

## Why Sticky note

- **Own your data**: notes, attachments and accounts stay on your local disk. Zero telemetry, zero third-party cloud relays, and backup targets are entirely up to you.
- **One deployment for the whole family**: strict per-user isolation. The first registered user becomes admin, and public self-registration defaults to closed afterward for safer exposure.
- **Complete without the bloat**: rich text, full-text search, note encryption, folder access lock, version history, share links, WebDAV encrypted backup and a Windows offline client packed into one binary.
- **Simple to deploy**: install the fpk from the fnOS App Center (`amd64` / `arm64`), run Docker, or launch a single binary — no Redis, message queue or external database required.
- **Built for 24/7 NAS use**: Go + pure-Go SQLite (`CGO_ENABLED=0`) with a minimal idle footprint.

> Latest published release: **2.8.1** (current baseline 2.8.0 established 2026-12-24; previous baseline 2.7.6 read-only). See [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) for builds verified on fnOS hardware, the slim portable Windows client and full regression suites.

## Features

| Area | Capabilities |
|---|---|
| **Writing** | Rich-text formatting, 4-tier line height with edit/preview parity, `Ctrl` multi-selection batch ops, `/` slash commands, global `Ctrl+F`/`Ctrl+H` find & replace, shortcuts panel, 3-second autosave |
| **Tables & Attachments** | Visual 8×10 table picker, table width resizing & cell background fill, hover `+` row/col insert & merge/split; lossless animated images, 24 attachment formats with client-side read-only preview center (PDF/Office/ZIP/audio/video/code), inline tiled video player |
| **Outline & Mindmap** | Full-mode outline in reading & editing views (collapsible in preview), one-click read-only outline mindmap preview (4 layouts, fullscreen, cloud-synced node width resizing, right-click jump back), note total size badge |
| **Folders & Tags** | 3-level nested folders (quota 100), bold level-1 & default folder, drag-to-folder move, note pinning (>5 collapse); full-stack tags (create, custom sort, cross-device sync) |
| **Search** | SQLite FTS5 full-text index with LIKE fallback for short terms, plus `tag:` / `folder:` / `sort:` / `since:` / `until:` syntax |
| **Security & Devices** | Per-note AES-256-GCM encryption, session folder lock, local-password window lock, Profile Device Management (online/offline status, single-device logout, instant remote kick), TOTP 2FA, default IPv4-only listener |
| **History & Sharing** | Pre-save & 10-minute auto snapshots with preview/restore; public share links (1/7/30-day expiry, 1040/1280px width toggle, outline & mindmap preview, HD image viewer, live attachment download toggle & My Shares management) |
| **Backup & Admin** | Scheduled encrypted WebDAV `.snbak` backups, master-key export & verified restore; 10-card Quotas & Limits panel, hot-reloaded attachment limit, registration switch, searchable audit logs |
| **Multi-platform** | Browser / PWA / dedicated mobile layout (floating `+` button, more menu, scroll restoration), fnOS App / FN Connect; sub-9 MB Windows portable client (offline SQLite + incremental sync) |
| **Import & Export** | Multi-file batch MD / HTML / TXT import (filename used as title by default, auto-extracts embedded static & animated images); Markdown (embedded images), batch ZIP & long-image PNG export |

## Highlights

### Writing & Media

- **Consistent, capable formatting**: headings, bold, italic, underline, strikethrough, quotes, monospace code blocks, ordered/unordered/task lists, 8 fonts / 12–32px sizes, 4-tier line height (unified across edit, preview, share and history views), format painter, text/background colors with one-click reset/clear, 0–5 indentation, links, dividers and a custom editor context menu.
- **Batch ops & speed**: hold `Ctrl` for discontinuous multi-selection formatting, deletion or concatenated copy; type `/` at the start of a paragraph for a full-height slash menu (no scrollbar, auto-flips near the bottom and follows scrolling); toolbar tooltips show shortcuts alongside a draggable shortcut reference panel.
- **Stronger tables**: visual 8×10 grid picker, hover `+` handles to insert rows/columns, cell merge/split, persisted drag column widths, and a localized right-click menu with header-locked row/column reordering.
- **Animated images & find/replace**: click-insert, paste and drag-drop preserve GIF / animated WebP / APNG frames (with pixel-bomb checks). `Ctrl+F` / `Ctrl+H` work globally in reading and edit views (read-only find in view mode; regex & replace in edit mode).
- **Safe autosave**: saves 3 seconds after typing stops (serial queue + revision guard), or `Ctrl+S` anytime. Viewing never bumps timestamps.

### Reading & Organization

- **Independent dual-scroll reading**: pinned title/action bar; body and h1–h3 outline scroll independently with pointer-routed wheel events and zero bleed-through; outline appears with 2+ headings; checkboxes work directly in reading mode. Desktop scrollbars appear only while scrolling and hide after 3 seconds; subtle light-blue gradient dividers separate the three columns.
- **3-level folders & accident-free clicks**: up to 100 nested folders (depth 3) with per-level ordering and PC long-press drag-and-drop move. Level-1 folders and "我的笔记" are bolded. Clicking a collapsed parent selects and expands it; clicking an already-expanded parent selects it without collapsing (only the left arrow collapses).
- **Pinning & ownership indicator**: pinned sections collapse beyond 5 notes; selecting a note in All Notes lights up a blue ownership dot next to its folder (bubbling up to the visible ancestor when collapsed).
- **Full-stack tags**: create standalone empty tags, reorder in 4 directions via context menu, filter/manage on mobile, and sync across Web and Windows desktop.
- **Trash & attachments**: restore or permanently delete (cascading to attachments, history and shares). Attachments use magic-number validation and a 24-hour recovery grace window.

### Security & Network

- **Two independent layers**: per-note AES-256-GCM ciphertext storage (PBKDF2 600,000 iterations, unique salt/nonce, server never stores plaintext or passphrases) and session-level folder visibility locks (HMAC-bound to user and session version; re-locks on logout/password change). Both can be combined.
- **Default IPv4-only listener**: binds `tcp4 0.0.0.0:<port>` + fnOS gateway `app.sock` so IPv6-enabled NAS devices are not exposed publicly by default. Admins can hot-toggle `listen_ipv6` (`IPV6_V6ONLY=1`, no restart) under System Config → All Configs after acknowledging an explicit risk warning.
- **Defense in depth**: TOTP 2FA with recovery codes, security-question recovery, three-layer rate limiting (registration closed by default after first admin), CAS optimistic locking (409 on conflict), bluemonday + DOMPurify sanitization, CSP, stripped external images, plain-text list previews and `token_version` global revocation.

> Encrypted-note passwords cannot be recovered or reset by an admin. The folder access lock is a visibility lock, not content encryption; a forgotten folder password requires server-side intervention.

### History, Sharing, Interop & Backup

- **Version history**: pre-save transactional snapshot plus 10-minute deduplicated auto snapshots; read-only preview and one-click restore (current state snapshotted first). Defaults to 50 versions / 180 days / 2GB total.
- **Read-only shares**: expiring links (`/share?t=...`) valid for 1/7/30 days, revocable anytime, with a global admin toggle. Tokens are returned once and stored as SHA-256 hashes; pages carry `noindex` / `no-store`. Encrypted notes are excluded from history and sharing.
- **Predictable import/export**: `.md` / `.txt` / `.html` / `.htm` imports **always default to the filename (without extension) as the note title** so inner headings never overwrite it. Embedded Base64 static & animated images are automatically extracted into local attachments with rollback on failure. Export as Markdown (base64-embedded images), batch ZIP or windowed long-image PNG.
- **WebDAV encrypted backup**: scheduled `.snbak` AES-encrypted archives with per-file hashes and integrity checks; exportable master key for verified cross-machine restore; per-user quotas and searchable audit logs with manual clear and configurable retention (default 180 days).

### Multi-platform

- **Browser / PWA**: responsive desktop and dedicated mobile layouts, installable as a PWA, adaptive dark mode (AAA dark-text contrast), uniform linear SVG lock icons, and a global blank-area native context-menu guard.
- **fnOS**: native `.fpk` packages for **both x86/amd64 and ARM64**, integrated with fnOS App, FN Connect and browser access, featuring two-stage orphan cleanup and self-healing upgrades.
- **Windows desktop**: slim Wails portable archive (under **8 MB**, zero registry writes) with local SQLite, atomic transactional outbox, incremental sync with generational swapping and a 4-way conflict center, DPAPI credential binding, self-signed HTTPS cert trust & manager, native file dialogs, native multi-modal clipboard paste (text/bitmap/local animated files), portable `.snbak` backup, manual update checks, 2FA device metadata, and system WebView2 with crash-sentinel tiered safe rendering (plus optional external WebView2 `156.0.4314.50` runtime pack).
- **Docker**: multi-arch `davyang/sticky-note` images (`linux/amd64` and `linux/arm64`).

## Screenshots

| Desktop · Reading & outline (nested folders / tags / dot) | Desktop · Outline Mindmap Preview |
|---|---|
| ![Desktop reading view](docs/images/pc-main.jpg) | ![Outline mindmap preview](docs/images/pc-mindmap.jpg) |
| **Desktop · Dark mode** | **Desktop · Editor & `/` slash menu** |
| ![Dark mode](docs/images/pc-dark.jpg) | ![Rich-text editor](docs/images/pc-editor.jpg) |
| **Desktop · Version history preview** | **Login-free read-only share page (1040/1280px + outline)** |
| ![Version history](docs/images/pc-history.jpg) | ![Public share page](docs/images/pc-share.jpg) |

**Mobile views (Note list · Reading view · Dark mode)**

| Mobile · Note list | Mobile · Reading view | Mobile · Dark mode |
|---|---|---|
| ![Mobile note list](docs/images/m-list.jpg) | ![Mobile reading view](docs/images/m-note.jpg) | ![Mobile dark mode](docs/images/m-dark.jpg) |

> Screenshots captured from **2.8.1** and **2.7.7** with synthetic demo data (mindmap preview, public share page and mobile note list updated to 2.8.1).

## Quick Start

### fnOS (recommended)

1. Download the latest `StickyNote-<date>-<version>.fpk` from [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) (x86/amd64 and ARM64 supported).
2. fnOS App Center → Manual install → upload the fpk.
3. Set the LAN port in the wizard (default `13389`; fnOS App / FN Connect use the local `app.sock` gateway); the JWT secret is generated and persisted automatically.
4. Open the app and register the first account; it becomes admin automatically. Self-registration is disabled by default afterward — add family accounts from Admin → Users or temporarily toggle registration in Settings.
5. Enable TOTP in settings and set a separate password for sensitive notes.

### Docker

```bash
docker run -d --name sticky-note \
  -p 13389:13389 \
  -v sticky-note-data:/app/data \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  davyang/sticky-note:2.8.1
```

For production, pin a specific release tag (such as `2.8.1`); `latest` is available for quick evaluation. Data lives in `/app/data` (SQLite, attachments and `.jwt_secret`); back up that directory. The container uses plain TCP mode; the fnOS unix-socket gateway is only used by the fpk deployment.

### Standalone binary / Build from source

Requires Go 1.26.12+ and Node.js 22+; the desktop build also needs Wails CLI v2.16.0 and a Windows build environment.

```bash
make build          # builds release/<version>/sticky-note for current platform
./release/2.8.1/sticky-note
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
3. Portable data lives in `sticky-note-data/` next to the exe (`portable.mode`); launches directly on system WebView2 (sub-8 MB archive, zero first-run unpacking). For extreme compatibility environments, optionally drop the standalone `webview2-runtime-156.0.4314.50.tar.xz` pack from Releases next to the exe for automatic takeover.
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
| Transport & exposure | HTTPS recommended; `COOKIE_SECURE` follows HTTPS; public IPv6 listening disabled by default (opt-in hot toggle with risk confirmation) |
| Authentication | bcrypt password hashing; dual JWT; TOTP; recovery codes; security-question recovery |
| Sessions | `token_version` global revocation on password change, logout or user disable |
| Content | Per-note AES-256-GCM; ciphertext at rest; server never stores note passwords |
| Input | Server and client XSS sanitization; CSP; external images stripped; tiered request-body limits (100MB note / 120MB HTTP body cap) |
| Access | Per-user isolation; folder access lock enforced across all exits; expiring and revocable share links; `noindex` public pages |
| Brute force | IP / username / account rate limits, persisted in memory and SQLite; self-registration closed after first admin |
| Attachments | Magic-number validation; UUID names; resolution pixel-bomb checks; lifecycle state machine & grace-period recovery |
| Backup | Encrypted `.snbak`; per-file hashes; integrity check before restore; encrypted credentials |
| Dependencies | Pinned builds and CI; govulncheck / npm audit baseline diff (`npm audit` 0 vulnerabilities in 2.8.0; Go server & desktop baselines each carry 2 unreachable advisories); SBOM delivery |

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

Latest release verification (2.8.0, 2026-12-24):

| Gate | Result |
|---|---|
| Go tests | server 18 / 18 test packages (22 built) + desktop 7 / 7 packages green (CI runs `-race` and coverage gates); gofmt / vet clean |
| Frontend unit tests | Vitest 653 / 653 (82 files); ESLint 0 · Stylelint 0 |
| Integration & E2E suites | Playwright E2E 236 pass / 0 fail (§1–§58); hotspot-lines PASS (FAIL=0, WARN=0) |
| Real-device fnOS check | Verified on fnOS hardware; dual-arch FPKs (`amd64` + `arm64`) and slim Windows desktop client verified |
| Desktop release gate | Slim portable zip ~8.5 MB (`exe -version=2.8.0`), system WebView2 + startup crash guard + optional external 156 runtime pack, brand icons and zero-TCP-listener checks GREEN |
| Dependencies | Go 74 modules / npm 47 direct dependencies; live `npm audit` 0 vulnerabilities, Go server & desktop `govulncheck` baselines each hold 2 unreachable entries (`GO-2026-5932` / `GO-2026-7038`) |

CI also runs `go test -race` (server + desktop), 21-package coverage gates (15 server + 6 desktop), hotspot-lines & coverage-matrix gates (112 APIs + 13 routes, 0 gaps), zero-warning ESLint & Stylelint, govulncheck / npm audit baseline diff, SBOM gate, Playwright E2E, secret scanning, VERSION/manifest consistency checks, and fpk structure/version assertions.

## Design boundaries

The following are intentionally out of scope:

- Real-time collaborative editing.
- Real-time sync; the desktop client uses incremental sync with user-resolved conflicts.
- Multi-tenant SaaS.
- Encrypted notes do not enter version history and cannot be shared.
- The folder access lock is not content encryption; there is no in-app password reset.
- Desktop two-factor authentication requires a code on every login; trusted-device bypass is not supported.

These are deliberate boundaries to keep personal and family note-taking secure, simple and maintainable.

## FAQ

<details>
<summary><b>What hardware is required?</b></summary>

Any fnOS NAS works with the fpk installer; Docker, standalone Linux binaries and the Windows desktop client are also supported. Default port `13389`, no public server or subscription needed.
</details>

<details>
<summary><b>Where is my data stored? Is anything uploaded?</b></summary>

Everything lives on your NAS disk or local desktop folder. There is no telemetry or third-party cloud relay; only scheduled WebDAV backups you explicitly configure send AES-encrypted archives to your chosen target.
</details>

<details>
<summary><b>How are imported note titles determined?</b></summary>

Imported documents always default to the filename (without extension) as the note title so inner headings never overwrite it. All original headings and body content are preserved intact.
</details>

<details>
<summary><b>Why is public IPv6 listening disabled by default?</b></summary>

To minimize unintended exposure on IPv6-enabled NAS devices, the server defaults to IPv4 (`0.0.0.0`) plus the fnOS `app.sock` gateway. Admins can hot-toggle `listen_ipv6` under System Config → All Configs after acknowledging the security risk warning.
</details>

<details>
<summary><b>Why does registration say closed for a second family member?</b></summary>

Self-registration automatically closes once the first admin account is created to deter strangers on public networks. Admins can add family accounts under Admin → Users or temporarily re-enable registration in Settings.
</details>

<details>
<summary><b>What if I forget an encrypted note password? How does folder lock differ?</b></summary>

Encrypted-note passwords cannot be recovered — the server never stores plaintext or passphrases, and admins cannot decrypt them. The folder access lock is a session-level visibility lock (not content encryption) that re-locks on logout; both can be layered.
</details>

<details>
<summary><b>Can I restore WebDAV backups on a new NAS or export my data?</b></summary>

Yes. Export the backup master key from Admin → Backup and import it on a fresh instance to verify and restore directly from WebDAV. You can also export single notes as Markdown (base64-embedded images), batch ZIPs, long-image PNGs or portable `.snbak` archives.
</details>

<details>
<summary><b>Which Windows versions are supported? How do I trust a self-signed HTTPS cert?</b></summary>

Windows 10/11 amd64 is supported via the sub-8 MB portable archive using system WebView2 with crash-sentinel safe rendering (plus optional external WebView2 156 runtime pack). When connecting to a self-signed NAS certificate, a detail/fingerprint confirmation dialog appears; manage or revoke trusted certificates anytime under Account & Devices → Trusted Certificates.
</details>

## Documentation

| Document | Contents |
|---|---|
| [App introduction](docs/app-introduction.md) | Feature overview, deployment and first use |
| [Changelog](CHANGELOG.md) | Per-release changes and delivery notes |
| [Security policy](SECURITY.md) | Vulnerability reporting and security policy |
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

If this project helps you, consider giving it a Star.

</div>
