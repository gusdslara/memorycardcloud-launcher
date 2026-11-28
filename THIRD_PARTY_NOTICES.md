# Third-party notices

MemoryCard.cloud is released under the [MIT License](LICENSE). It is built on, and talks to, the
open-source projects listed below. Each one keeps its own license and copyright; the names and
trademarks belong to their owners.

## Bundled in the app binaries

### Frameworks and libraries

| Component | License | Link |
|---|---|---|
| Tauri 2 and the official Tauri plugins (dialog, opener, deep-link, notification, updater, process, single-instance) | Apache-2.0 OR MIT | <https://github.com/tauri-apps/tauri> |
| Svelte 5 / SvelteKit | MIT | <https://github.com/sveltejs/svelte> |
| Tailwind CSS | MIT | <https://github.com/tailwindlabs/tailwindcss> |
| Lucide icons (`lucide-svelte`) | ISC | <https://github.com/lucide-icons/lucide> |
| svelte-i18n | MIT | <https://github.com/kaisermann/svelte-i18n> |
| Rust crates (tokio, reqwest, serde, zip, tar, flate2, lzma-rs, sevenz-rust2, notify, sysinfo, regex, sha2, image, ...) | MIT / Apache-2.0 / CC0-1.0 / Unlicense / BSD / MPL-2.0 / Zlib / Unicode-3.0 | Full list with versions: [`docs/third-party/RUST_CRATES.md`](docs/third-party/RUST_CRATES.md) |

### Fonts

| Font | License | Link |
|---|---|---|
| Chakra Petch (via Fontsource) | SIL Open Font License 1.1 | <https://github.com/cadsondemak/chakra-petch> |
| IBM Plex Sans (via Fontsource) | SIL Open Font License 1.1 | <https://github.com/IBM/plex> |

### Android only

| Component | License | Link |
|---|---|---|
| AndroidX (core-ktx, activity-ktx, browser) | Apache-2.0 | <https://developer.android.com/jetpack/androidx> |
| Google Mobile Ads SDK and User Messaging Platform (banner ads and consent dialog) | Proprietary, [Google APIs Terms of Service](https://developers.google.com/terms) | <https://developers.google.com/admob/android> |

## Downloaded on demand (not bundled)

The app does **not** ship any emulator, port, recompilation or conversion tool. When the user
asks for one, it downloads the official release from the upstream project, verifies it and
installs it next to the app data. Those programs are distributed by their authors under their
own licenses; please read them on the project pages.

**Conversion tools** (`src-tauri/src/rom_tools.rs`):

| Tool | License (as published upstream) | Source |
|---|---|---|
| iso2god-rs | MIT | <https://github.com/iliazeus/iso2god-rs> |
| extract-xiso | BSD-style | <https://github.com/XboxDev/extract-xiso> |
| chdman (MAME) | BSD-3-Clause | <https://github.com/mamedev/mame> |
| DolphinTool (Dolphin) | GPL-2.0-or-later | <https://github.com/dolphin-emu/dolphin> |
| maxcso | ISC | <https://github.com/unknownbrackets/maxcso> |
| nsz | MIT | <https://github.com/nicoboss/nsz> |
| 7-Zip | LGPL-2.1 + unRAR restriction | <https://github.com/ip7z/7zip> |
| NSTool | MIT | <https://github.com/jakcron/nstool> |
| ctrtool, makerom (Project_CTR) | MIT | <https://github.com/3DSGuy/Project_CTR> |
| PSXPackager | MIT | <https://github.com/RupertAvery/PSXPackager> |
| ps3iso-utils | GPL-3.0 | <https://github.com/bucanero/ps3iso-utils> |
| pkg2zip | Unlicense | <https://github.com/lusid1/pkg2zip> |
| ZArchive | MIT-0 | <https://github.com/Exzap/ZArchive> |

**Emulators, ports and recompilations** listed in the catalog (PCSX2, DuckStation, RPCS3, shadPS4,
xemu, PPSSPP, Vita3K, Dolphin, Cemu, Azahar, Eden, melonDS, mGBA, Flycast, ARMSX2, NetherSX2,
Lemuroid, and the community ports in [`docs/CATALOGO_PORTS.md`](docs/CATALOGO_PORTS.md)) are
downloaded from the official releases of each project. MemoryCard.cloud is not affiliated with
any of them.

## Catalog data sources

The port catalog (`npm run catalog:build`) is assembled from public metadata published by:

- [recomp-launcher](https://github.com/sp00nznet/recomp-launcher) (RecompLauncher)
- [Ports-Launcher](https://github.com/Nyaldee/Ports-Launcher)
- [quiver-community-app-catalog](https://github.com/tgeorgiadis/quiver-community-app-catalog) (Quiver Launcher)
- [Recompendium](https://recompendium.com)
- [awesome-unofficial-pc-ports](https://github.com/Sebastrion/awesome-unofficial-pc-ports)
- [awesome-decomp-games](https://github.com/SubmitGame/awesome-decomp-games)
- [awesome-switch-recomp](https://github.com/AIshihzong/awesome-switch-recomp)
- GitHub search results for repositories that publish binary releases

Only names, descriptions, links and release file patterns are stored. Cover art is fetched from
[SteamGridDB](https://www.steamgriddb.com/) when an API key is configured.

## Backend (`go-backend/`, not part of the app installers)

Go modules listed in [`go-backend/go.mod`](go-backend/go.mod), among them
[Fiber](https://github.com/gofiber/fiber) (MIT), [GORM](https://github.com/go-gorm/gorm) (MIT),
[glebarez/sqlite](https://github.com/glebarez/sqlite) (MIT),
[golang-jwt](https://github.com/golang-jwt/jwt) (MIT) and
[golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) (BSD-3-Clause).
