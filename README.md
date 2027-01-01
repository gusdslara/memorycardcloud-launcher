# MemoryCard.cloud Launcher

[![Tauri 2](https://img.shields.io/badge/Tauri-2-24C8DB?logo=tauri&logoColor=white)](https://v2.tauri.app/)
[![SvelteKit](https://img.shields.io/badge/SvelteKit-Svelte%205-FF3E00?logo=svelte&logoColor=white)](https://svelte.dev/)
[![Rust](https://img.shields.io/badge/Rust-2021-000000?logo=rust&logoColor=white)](https://www.rust-lang.org/)
[![Go](https://img.shields.io/badge/Go-Fiber-00ADD8?logo=go&logoColor=white)](https://gofiber.io/)
[![Platforms](https://img.shields.io/badge/platforms-Windows%20%7C%20Linux%20%7C%20macOS%20%7C%20Android%20%7C%20iOS-informational)](#platforms)
[![CI](https://github.com/gusdslara/memorycardcloud-launcher/actions/workflows/ci.yml/badge.svg)](https://github.com/gusdslara/memorycardcloud-launcher/actions/workflows/ci.yml)
[![Release](https://github.com/gusdslara/memorycardcloud-launcher/actions/workflows/release.yml/badge.svg)](https://github.com/gusdslara/memorycardcloud-launcher/actions/workflows/release.yml)
[![Latest release](https://img.shields.io/github/v/release/gusdslara/memorycardcloud-launcher?sort=semver)](https://github.com/gusdslara/memorycardcloud-launcher/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Website](https://img.shields.io/badge/site-memorycard.cloud-6b7280)](https://memorycard.cloud)

**MemoryCard.cloud** is a cross-platform game launcher for **PC ports, recompilations and decompilations** of classic console games, plus the **emulators** to run everything else, with **automatic save backups and cloud sync** across your devices.

One app on Windows, Linux, macOS and Android: browse a de-duplicated catalog of community ports, install the right build for your device with one click (including Android APK ports), keep your saves backed up, and pick up on another device where you left off.

- Website and downloads: <https://memorycard.cloud>
- Landing page and backend repository: <https://github.com/gusdslara/memorycardcloud-fe-be>

> **Bring your own ROM.** MemoryCard.cloud lists and installs the ports and emulators, never the games. Every port that needs the original game asks for your own legally obtained copy.
>
> The app UI ships in Brazilian Portuguese and English (`src/lib/i18n/locales`). Code comments are mostly in Portuguese.

<p align="center">
  <img src="docs/screenshots/games.webp" alt="Games catalog: one card per game with the best port for this device" width="49%">
  <img src="docs/screenshots/port.webp" alt="Port page: one-click install, project details and what the game file must be" width="49%">
  <img src="docs/screenshots/emulators.webp" alt="Recommended emulator per console, with alternatives and save folders" width="49%">
  <img src="docs/screenshots/webports.webp" alt="Web ports that run in the browser or inside the app" width="49%">
</p>

---

## Download

Grab the latest build from **[GitHub Releases](https://github.com/gusdslara/memorycardcloud-launcher/releases/latest)** (or from <https://memorycard.cloud/baixar>). Every release ships a `SHA256SUMS` file; check your download with `sha256sum -c SHA256SUMS --ignore-missing`.

| Platform | File | Notes |
|---|---|---|
| Windows 10/11 x64 | `memorycard-<version>-windows-x64-setup.exe` (or `.msi`) | Not code-signed yet: SmartScreen shows "unknown publisher", choose *More info → Run anyway*. |
| Linux x86_64 | `memorycard-<version>-linux-x86_64.AppImage` / `memorycard-<version>-linux-amd64.deb` | AppImage: `chmod +x` and run. Debian/Ubuntu: `sudo apt install ./memorycard-*.deb`. |
| macOS 11+ (Apple Silicon and Intel) | `memorycard-<version>-macos-universal.dmg` | Not notarized: right-click the app → *Open* the first time, or run `xattr -dr com.apple.quarantine "/Applications/MemoryCard.cloud.app"`. |
| Android 7.0+ | `memorycard-<version>-android.apk` | Universal APK (arm64-v8a, armeabi-v7a, x86_64), signed with the project's release key, installs over previous versions. Allow "install unknown apps" for your browser or file manager. |
| iOS / iPadOS | `memorycard-<version>-ios-unsigned.ipa` | **Unsigned**, for sideloading only: sign and install it with [AltStore](https://altstore.io/), [SideStore](https://sidestore.io/), [Sideloadly](https://sideloadly.io/) or TrollStore. With a free Apple ID the app must be re-signed every 7 days. |

---

## Features

### Ports, recomps and decomps hub
- **One entry per game, best port per platform.** `npm run catalog:build` merges the curated catalog (`src/lib/data/curatedPorts.ts`) with RecompLauncher, Ports Launcher (PC and Android forks), Quiver, Recompendium, awesome-unofficial-pc-ports and GitHub search, then writes `src/lib/data/ports.generated.ts` and the report [`docs/CATALOGO_PORTS.md`](docs/CATALOGO_PORTS.md). The current report lists **1,764 games** (about 1,680 with a Windows build, 949 Linux, 632 macOS, **368 Android** and 54 iOS).
- **Duplicate resolution:** for each platform the port with the most GitHub stars wins, with small bonuses for curated picks, launcher quality flags and player reports. Old ids keep working through `PORT_ID_ALIASES` (deep links, mods, scanner).
- **Always the latest release:** catalog items store a filename pattern per platform instead of fixed URLs; the app resolves the newest GitHub release at install time. `npm run verify:catalog` checks the patterns against live releases and `npm test` checks them offline against a snapshot (`tests/fixtures`).
- **Every version, not only the newest:** the port page (site and app) lists all releases (`GET /api/catalog/items/:id/versions`), with pre-releases flagged, so players can roll back or try a test build.
- **APK/EXE inside a .zip:** the server lists what a release archive holds with two small HTTP Range reads (`go-backend/internal/assetkind`), and the Android app downloads the archive and installs the APK inside it.
- **Game requests:** players ask for a port at `/pedidos` and vote; the port hunter bot searches GitHub for the most voted ones when idle, and the superadmin follows it live on the admin page.
- **Each device only sees what runs on it:** Windows shows Windows builds, Android shows Android builds, and so on.
- **Custom ports:** add your own port through a form, or import/export catalogs as JSON (Quiver-compatible).
- **Reviews:** per-port ratings and "runs well" reports, aggregated from MemoryCard users and RecompLauncher, with the reviewer's hardware (CPU, GPU, RAM, OS) attached.

### One-click installs on every platform
| Platform | How it installs |
|---|---|
| Windows / Linux / macOS | Downloads, extracts (zip, tar.gz, tar.xz, 7z, dmg, AppImage), flattens folders, marks executables and sets up portable mode. Projects that only ship `.msi`/`.exe` use their official installer. |
| Android | Play Store when available; otherwise the **official APK is downloaded inside the app** and handed to the system installer (`tauri-plugin-apk-installer`), then registered so the card shows "Play". |
| iOS | App Store when available; otherwise IPA via AltStore/SideStore. |

- Real download progress (size, speed, ETA, cancel) and SHA-256 verification before installing; the file comes from our server first (stored copy, or streamed straight from the official release without being stored, `?ponte=1`) and falls back to the official source.
- Updates merge into the install folder, so saves and ROMs are preserved.
- **Existing installs:** a scan of the usual folders (Downloads, Desktop, Program Files, `/Applications`, `/opt`...) finds ports and emulators installed before MemoryCard and links them after you confirm. Nothing is moved.
- **Deep links:** `memorycard://install/<port|emulator|native>/<id>` lets the website start an install in the app.

### Emulators
- Recommended emulator per console and platform (`src/lib/data/emulatorPicks.ts`), with alternatives listed next to it: PCSX2, DuckStation, RPCS3, shadPS4, xemu, PPSSPP, Vita3K, Dolphin, Cemu, Azahar, Eden, melonDS, mGBA, Flycast and more, including Android builds (ARMSX2, NetherSX2, Lemuroid).
- Emulator save folders are detected and added to the backup list automatically.

### Saves, backups and cloud sync
- **Automatic backups** on desktop and Android: every save folder is watched; on change it becomes a local zip (only when the content changed). With a cloud plan, the same zip is uploaded.
- **Newest save wins:** on launch, when returning to the app, every 3 minutes and before starting a game, the local save is compared with the latest cloud backup; if the cloud is ahead, the local copy is kept aside and the cloud one is restored.
- Portable zips with the same content hash on every OS; restore is protected against `..` path traversal.
- Save history with per-version restore, game scanner to find save folders, and plan-based storage quotas.
- Server side, backups can be stored on Google Drive with resumable uploads, deduplication and per-plan quotas (see [`docs/BACKUPS_GOOGLE_DRIVE.md`](docs/BACKUPS_GOOGLE_DRIVE.md)).

### More
- **Organize games:** finds game files in Downloads, Desktop, removable drives and Android shared storage, identifies platform, region and serial from file headers (`src-tauri/src/rom_identify.rs`), and moves them into a tidy library with an undo log.
- **Tools page** (sidebar → Ferramentas): pick a console and see the formats worth keeping, the step-by-step to prepare a game, the converters and the tools for it. The port page opens it already on the right console.
- **Keys, BIOS and firmware vault** (`src-tauri/src/keys_vault.rs`): import (or find on the computer) prod.keys/title.keys, aes_keys.txt/seeddb, Wii U keys.txt, PS1/PS2/Dreamcast/Saturn/Sega CD/GBA/DS BIOS, Xbox MCPX/BIOS and PS3/Vita/Switch firmware. Each file is validated, kept in `<app data>/keys` (never uploaded) and copied to the emulators installed by the app and to `~/.switch` / `~/.3ds` for the tools; new emulator installs receive them automatically.
- **What each port needs, before installing** (`src/lib/services/gameNeeds.ts`): game file kind (ROM, disc image, folder, ExeFS+RomFS, PKG folder, PC files), accepted and rejected formats, region (or region-free), version/serial, keys/BIOS and whether the original ISO/ROM can be deleted after setup or must be kept. Shown on the port page, on every card of the catalog and on the website.
- **Port folders**: the port page lists the install folder, the game file and the save folders it actually writes (portable folder, AppData, ~/.local/share, Documents), and links the right one to the automatic backup.
- **Conversion toolbox** (`src-tauri/src/rom_tools.rs`): open-source tools downloaded on demand from their official releases, grouped by console. Xbox/360 ISO → GOD, ISO → XEX/XBE folder, XISO rebuild and **GOD → ISO** (native); CHD for PS1/PS2/PSP/Dreamcast/Saturn/Sega CD; GameCube/Wii RVZ, ISO and file extraction; PSP CSO; Switch NSZ and **exefs/romfs** (NSTool); 3DS **exefs/romfs** (ctrtool) and CIA ↔ CCI (makerom); PS1 EBOOT .pbp ↔ CUE/BIN (PSXPackager); PS3 folder ↔ ISO (ps3iso-utils); PSN PKG for Vita/PSP/PS1 (pkg2zip); Wii U folder ↔ .wua (ZArchive); SNES header removal and N64 byte order (native).
- **Web ports:** WebAssembly/WebGL ports playable in the browser or in an app window; on Android they open in a Custom Tab (`tauri-plugin-web-tab`) for cross-origin isolation.
- **VR ports:** VR rebuilds of classic games for Meta Quest and Steam Frame, installed on the headset directly or over ADB from a desktop.
- **Mods** catalog for supported games, and native game packages the server owner chooses to publish. The backend can also keep a **private** library for the server owner's own accounts; it is closed to the public and never part of the catalog.
- **Auto-update:** desktop uses the Tauri updater with minisign signatures; Android checks `/api/app/releases` and installs the new APK.
- **Original project card** (`ProjectSource.svelte`, shared by the app and the website): author page, source repository, official releases and issues of every port and emulator. On the website, downloads always come from that official release, never from our server.
- **Website ads** (`landing/src/lib/ads.config.json`): one Google AdSense slot per page, non-personalized, off for ad-free accounts. Fill in `client` (`ca-pub-…`) and the slot ids; `ads.txt` is generated by the build. While `client` is empty, `"test": true` shows Google's public sample ad unit, labelled as a test; filling `client` turns it off. With neither, the site shows the house banner.
- **Ads in the app:** AdMob banner on Android only (`tauri-plugin-admob`), a dismissible house banner on desktop, and none at all for supporters and cloud subscribers.

---

## Tech stack

| Layer | Technology |
|---|---|
| App shell | [Tauri 2](https://v2.tauri.app/) (Rust): installers, archive extraction, file watching, save sync, ROM identification, ADB |
| UI | Svelte 5, SvelteKit (static adapter), Tailwind CSS, Lucide icons, `svelte-i18n` |
| Android plugins | Local Tauri plugins in `src-tauri/plugins/`: APK installer, AdMob, browser Custom Tab |
| Backend | Go + Fiber, GORM (SQLite/PostgreSQL), JWT auth, Asaas payments, Google Drive storage, catalog scraper and release mirror |
| Website | Separate SvelteKit static site in `landing/`, sharing the same catalog data |
| Deploy | Docker Compose on a VPS behind Caddy; a builder container produces Windows, Linux and Android releases |

---

## Repository layout

```
memorycardcloud-launcher/
├── src/                     # Tauri app frontend (SvelteKit + Svelte 5)
│   ├── lib/components/      # Views: ports, emulators, games, saves, organizer, VR, web ports, mods...
│   ├── lib/data/            # Catalog sources (curated + generated ports, emulators, VR, web ports)
│   ├── lib/services/        # Install planner, save sync, Android APK, reviews, ads, API clients
│   └── lib/i18n/            # pt-BR and en-US strings
├── src-tauri/               # Rust side of the app
│   ├── src/                 # ports/emulators/mods managers, save_sync, rom_identify, vr_devices...
│   ├── plugins/             # tauri-plugin-apk-installer, tauri-plugin-admob, tauri-plugin-web-tab
│   └── tauri.conf*.json     # App config (default, en, pt bundles)
├── landing/                 # Public website (SvelteKit, static)
├── go-backend/              # REST API, catalog service, backups, payments, app releases
├── scripts/                 # Catalog generators, art/metadata fetchers, release scripts
├── tests/                   # Node test runner suites for catalog, installs, deep links, sync...
├── deploy/                  # Dockerfiles and scripts for the VPS deploy and app builder
└── docs/                    # Build, signing, catalog, public API and backup docs
```

---

## Getting started

### Prerequisites
- Node.js 22+ (the test and catalog scripts use `--experimental-strip-types`)
- Rust stable and the [Tauri 2 prerequisites](https://v2.tauri.app/start/prerequisites/) for your OS
- Go 1.24+ for the backend
- Android SDK/NDK for Android builds (or Docker, see `build-android.bat`)

### App
```bash
npm install
npm run tauri dev          # desktop app with hot reload
npm run dev                # frontend only, in the browser (http://localhost:1420)
npm run check              # svelte-check
npm test                   # Node test suites
npm run build              # static frontend build
npm run tauri build        # desktop installers (NSIS/MSI on Windows)
npm run tauri android build
```

### Website
```bash
npm run landing:dev        # landing/ dev server on :5174
npm run landing:build      # exports the catalog and builds landing/
```

### Backend
```bash
cd go-backend
cp .env.example .env       # fill in JWT_SECRET and the optional integrations
go run .
```
The API listens on port 8000 by default. Point the app or the site at it with `VITE_API_URL`, for example `VITE_API_URL=http://127.0.0.1:8000/api npm run dev`.

### Catalog and media
| Command | What it does |
|---|---|
| `npm run catalog:build` | Rebuilds `ports.generated.ts` and `docs/CATALOGO_PORTS.md` from all sources (`catalog:build:offline` uses the cache) |
| `npm run verify:catalog` | Checks every download pattern against the real GitHub releases |
| `npm run export:catalog` | Writes `go-backend/internal/catalog/catalog.json`, embedded in the API binary |
| `npm run media:build` | Rebuilds cover art and game metadata |

### Releases
```bash
npm run release:app -- --bump patch --publish --notes "..."
npm run publish:app -- --platform android --file app.apk
```
Releases are signed with the updater key in `src-tauri/.updater/` (the private key is not in the repo). On the VPS, the deploy builds and publishes Windows, Linux and Android automatically. See [`docs/BUILD_GUIDE.md`](docs/BUILD_GUIDE.md) and [`docs/signing_guide.md`](docs/signing_guide.md).

---

## Platforms

| Platform | Status | Built by |
|---|---|---|
| Windows | Supported (NSIS and MSI installers) | GitHub Actions (`windows-latest`) or Linux with cargo-xwin |
| Linux | Supported (AppImage and .deb) | GitHub Actions (`ubuntu-22.04`) or locally |
| Android | Supported (universal APK) | Locally / VPS with the release key; GitHub Actions builds it too (unsigned unless the signing secrets are set) |
| macOS | Supported (universal .dmg, not notarized) | GitHub Actions (`macos-latest`) |
| iOS | Experimental (unsigned .ipa for sideloading) | GitHub Actions (`macos-latest`, `CODE_SIGNING_ALLOWED=NO`) |

### Continuous integration and releases
- [`ci.yml`](.github/workflows/ci.yml) runs on every push and pull request: Node test suites, `svelte-check`, the frontend build, the website check, `go vet` + `go test` for the backend and `cargo check` + `cargo test` for the Tauri app.
- [`release.yml`](.github/workflows/release.yml) runs on every `v*` tag: builds Windows, Linux, macOS, Android and iOS, attaches everything to the GitHub Release with a `SHA256SUMS` file. Release notes come from [`.github/release-notes/<tag>.md`](.github/release-notes).
- Optional secrets: `TAURI_SIGNING_PRIVATE_KEY` (+ `_PASSWORD`) for updater signatures, and `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD` for a release-signed APK.

---

## Credits

MemoryCard.cloud stands on the work of many open-source projects:

- **Emulators** recommended in the app, among them [PCSX2](https://github.com/PCSX2/pcsx2), [DuckStation](https://github.com/stenzek/duckstation), [RPCS3](https://github.com/RPCS3/rpcs3), [shadPS4](https://github.com/shadps4-emu/shadPS4), [xemu](https://github.com/xemu-project/xemu), [PPSSPP](https://github.com/hrydgard/ppsspp), [Vita3K](https://github.com/Vita3K/Vita3K), [Dolphin](https://github.com/dolphin-emu/dolphin), [Cemu](https://github.com/cemu-project/Cemu), [Azahar](https://github.com/azahar-emu/azahar), [melonDS](https://github.com/melonDS-emu/melonDS), [mGBA](https://github.com/mgba-emu/mgba) and [Flycast](https://github.com/flyinghead/flycast).
- **Every port, recompilation and decompilation** in the catalog belongs to its authors; the app links to and downloads their official releases. See [`docs/CATALOGO_PORTS.md`](docs/CATALOGO_PORTS.md) for the full list with links.
- **Catalog sources**: recomp-launcher, Ports-Launcher, the Quiver community catalog, Recompendium, awesome-unofficial-pc-ports, awesome-decomp-games and awesome-switch-recomp.
- **Conversion tools** (MAME chdman, DolphinTool, NSTool, Project_CTR, maxcso, nsz, 7-Zip, PSXPackager, ps3iso-utils, pkg2zip, ZArchive, extract-xiso, iso2god-rs) are downloaded on demand from their official releases.
- Built with [Tauri](https://tauri.app/), [Svelte](https://svelte.dev/), [Lucide](https://lucide.dev/), [Fiber](https://gofiber.io/) and [GORM](https://gorm.io/).

Licenses of everything bundled or downloaded are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Disclaimer

- **Bring your own game.** MemoryCard.cloud **does not offer, send or distribute commercial games, ROMs, ISOs, BIOS, firmware or console keys** to its users, and none of the release builds contain any. You must provide your own files, dumped from hardware and games you legally own.
- Ports, recompilations, decompilations and emulators are downloaded from the official releases of their own projects. Most of them require your own legally obtained copy of the original game.
- MemoryCard.cloud is an independent project. It is **not affiliated with, sponsored or endorsed by** Nintendo, Sony, Microsoft, Sega, Square Enix or any other rights holder, nor by the authors of the projects it lists. All trademarks and game titles belong to their respective owners.
- Use of the online service (accounts, cloud backups, payments) is governed by the [Terms of Service](https://memorycard.cloud/termos) and the [Privacy Policy](https://memorycard.cloud/privacidade).

## License

[MIT](LICENSE) © 2024-2026 Unrender (MemoryCard.cloud). Third-party components keep their own licenses, see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
