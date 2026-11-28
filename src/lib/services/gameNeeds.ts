/**
 * What a port needs from the player, read from its catalog entry BEFORE installing:
 * kind of game file (ROM, disc image, folder, ExeFS+RomFS…), accepted formats, region,
 * version, keys/BIOS and — most asked — whether the original can be deleted after setup.
 *
 * The catalog text comes from each project's README (often in English); anything the project
 * states wins ("source: project"). When it says nothing, the console's usual behaviour is used
 * and the UI says so ("source: console").
 */
import type { ConsoleCategory, PortItem } from "../types/ports";
import type { ConversionOp, ToolId } from "../types/organizer";

export type NeedKind = "none" | "rom" | "disc" | "folder" | "exefs-romfs" | "pkg-folder" | "pc-files" | "arcade";

/**
 * discard-after-setup: the port copies/converts what it needs; the original may be deleted after the game opens
 * keep-file: the port reads the ROM/ISO on every launch
 * keep-folder: the port reads the game folder on every launch
 * keep-extracted: keep the extracted folder; the package it came from (ISO, PKG, NSP) may go
 */
export type KeepPolicy = "discard-after-setup" | "keep-file" | "keep-folder" | "keep-extracted" | "nothing";

export interface PrepStep {
  tool: ToolId | "native";
  op?: ConversionOp;
  label: string;
}

export interface GameNeeds {
  kind: NeedKind;
  kindLabel: string;
  /** "ISO", "CHD", "Pasta"… (accepted) */
  formats: string[];
  /** Formats the project says do NOT work */
  unsupported: string[];
  /** Normalized region names accepted (rom_identify / romPlatforms names) */
  regions: string[];
  /** Regions the project says do NOT work */
  excludedRegions: string[];
  regionFree: boolean;
  anyRegion: boolean;
  /** Human label for the region line */
  regionLabel: string;
  /** Region only guessed from the console default */
  regionGuess: boolean;
  version: string | null;
  serials: string[];
  /** Must be an exact dump (hash checked) */
  exactDump: boolean;
  keep: KeepPolicy;
  keepTitle: string;
  keepDetail: string;
  /** Where the keep policy came from */
  keepSource: "project" | "console";
  /** keys_vault ids */
  keys: string[];
  /** extra notes worth showing (decrypted, BIOS optional…) */
  notes: string[];
  prep: PrepStep[];
  /** rom_identify platform ids of this port's console */
  platforms: string[];
}

export const CATEGORY_PLATFORMS: Record<Exclude<ConsoleCategory, "All">, string[]> = {
  "Nintendo 64": ["n64"],
  "GameCube / Wii": ["gamecube", "wii"],
  "Wii U": ["wiiu"],
  "Nintendo Switch": ["switch"],
  "Super Nintendo": ["snes"],
  NES: ["nes"],
  "Game Boy / GBA": ["gb", "gbc", "gba"],
  "Nintendo DS / 3DS": ["nds", "3ds"],
  "PlayStation 1": ["ps1"],
  "PlayStation 2": ["ps2"],
  "PlayStation 3": ["ps3"],
  "PlayStation 4": ["ps4"],
  "PlayStation 5": ["ps5"],
  "PlayStation Portable": ["psp"],
  Xbox: ["xbox"],
  "Xbox 360": ["xbox360"],
  "Sega Genesis / CD": ["genesis", "segacd"],
  "Dreamcast / Saturn": ["dreamcast", "saturn"],
  Arcade: ["arcade"],
  "PC / Retro": ["pc"],
  Outros: [],
};

const REGION_LABEL: Record<string, string> = {
  USA: "EUA (NTSC-U)",
  Europe: "Europa (PAL)",
  Japan: "Japão (NTSC-J)",
  Korea: "Coreia",
  Asia: "Ásia",
  China: "China",
  World: "Mundial",
};

const CARTRIDGE = ["z64", "n64", "v64", "sfc", "smc", "nes", "gb", "gbc", "gba", "nds", "3ds", "cci", "cxi", "md", "gen", "bin", "sms", "gg", "wad", "rsdk"];
const DISC = ["iso", "cue", "bin", "chd", "gdi", "cdi", "rvz", "wbfs", "gcm", "ciso", "gcz", "wia", "cso", "xex", "xbe", "pbp", "img"];

/** The generator's generic Portuguese sentences: not information about this project. */
function stripBoilerplate(s: string): string {
  return s
    .replace(/Use a sua própria cópia;?[^.]*\.?/gi, " ")
    .replace(/o port valida os arquivos e extrai o que precisa na primeira execução\.?/gi, " ")
    .replace(/\(versão norte-americana, salvo indicação do projeto\)/gi, " ");
}

const RE = {
  regionFree: /region[- ]?free|livre de região|sem trava de região/i,
  anyRegion: /\b(any|all) (region|regions|version|versions)\b|qualquer região|todas as regiões|any region or edition/i,
  // case-sensitive: "usa" is also a Portuguese verb ("o port usa a pasta")
  usa: /\bUSA\b|\bU\.S\.|\bUS (?:version|release|ROM|rom|copy|disc|dump|tested)|NTSC-?U\b|\bNTSC(?![- ]?J)\b|[Nn]orth[- ][Aa]merica|[Aa]mericana|\bEUA\b|\(US\)/,
  eur: /\b(europe|european|eur|pal|uk|europeia|europeu)\b/i,
  jpn: /\b(japan|japanese|jpn|ntsc-?j|japonesa|japonês)\b/i,
  kor: /\b(korea|korean|kor|coreana)\b/i,
  asia: /\b(asia|asian)\b/i,
};

const NOT_SUPPORTED = /([a-z0-9./ ]{2,40}?)\s+(?:isn't|is not|aren't|are not|not|won't|will not|doesn't|does not)\s+(?:be\s+)?(?:supported|work)/gi;

function detectRegions(text: string) {
  const regions: string[] = [];
  const excluded: string[] = [];
  const check = (name: string, re: RegExp) => {
    if (!re.test(text)) return;
    // "The USA release is not supported" excludes it instead
    const neg = new RegExp(`(?:${re.source})[^.;]{0,40}(?:not supported|won't work|isn't supported|is not supported|não funciona|não é suportad)`, "i");
    if (neg.test(text)) excluded.push(name);
    else regions.push(name);
  };
  check("USA", RE.usa);
  check("Europe", RE.eur);
  check("Japan", RE.jpn);
  check("Korea", RE.kor);
  check("Asia", RE.asia);
  return { regions, excluded, regionFree: RE.regionFree.test(text), anyRegion: RE.anyRegion.test(text) };
}

function detectFormats(port: PortItem, text: string) {
  const r = port.romRequirements;
  const formats: string[] = [];
  const add = (f: string) => {
    const v = f.trim();
    if (v && !formats.includes(v)) formats.push(v);
  };
  for (const e of r.extensions) {
    if (e.startsWith(".")) add(e.slice(1).toUpperCase());
    else if (/exefs|romfs/i.test(e)) add("ExeFS + RomFS");
    else if (/pasta|folder|eboot|pkg/i.test(e)) add("Pasta");
    else if (/arquivos?/i.test(e)) add("Arquivos do jogo");
    else add(e);
  }
  const unsupported: string[] = [];
  for (const m of text.matchAll(NOT_SUPPORTED)) {
    for (const ext of m[1].matchAll(/\.?(iso|bin|cue|chd|cso|rvz|wbfs|gcm|nsz|xcz|nsp|xci|pbp|z64|n64|v64|god|xex)\b/gi)) {
      const up = ext[1].toUpperCase();
      if (!unsupported.includes(up)) unsupported.push(up);
    }
  }
  // formats the text names explicitly (".iso, .xiso", "CHD")
  for (const m of text.matchAll(/(?:^|[\s(,/])\.?(iso|xiso|chd|cue|rvz|wbfs|cso|pbp|gdi|cdi|nsp|xci|nsz|xcz|zar|wua)\b/gi)) {
    const up = m[1].toUpperCase();
    if (!unsupported.includes(up)) add(up === "XISO" ? "XISO" : up);
  }
  return { formats: formats.filter((f) => !unsupported.includes(f)), unsupported };
}

function detectKind(port: PortItem, text: string, formats: string[]): NeedKind {
  const r = port.romRequirements;
  const exts = r.extensions.map((e) => e.toLowerCase());
  if (/nothing from the player|nada do jogador|freeware|já vem com|bundled with the game data|brings the game's content/i.test(text) && !r.extensions.some((e) => e.startsWith("."))) {
    return "none";
  }
  if (exts.some((e) => /exefs|romfs/.test(e)) || /\bexefs\b|\bromfs\b/i.test(text) && port.console === "Nintendo Switch") return "exefs-romfs";
  if (port.console === "PlayStation 4" || port.console === "PlayStation 5" || exts.some((e) => e.includes("pkg"))) return "pkg-folder";
  if (port.console === "Arcade") return "arcade";
  if (port.console === "PC / Retro" || port.console === "Outros") return r.fileType === "folder" || exts.some((e) => !e.startsWith(".")) ? "pc-files" : "rom";
  if (r.fileType === "folder" && !formats.some((f) => DISC.includes(f.toLowerCase()))) return "folder";
  if (formats.some((f) => DISC.includes(f.toLowerCase())) && !formats.every((f) => CARTRIDGE.includes(f.toLowerCase()) && !["ISO", "CUE", "CHD"].includes(f))) {
    return ["Nintendo 64", "Super Nintendo", "NES", "Game Boy / GBA", "Nintendo DS / 3DS"].includes(port.console) ? "rom" : "disc";
  }
  return "rom";
}

const KIND_LABEL: Record<NeedKind, string> = {
  none: "Nada: o port já traz o necessário",
  rom: "ROM (um arquivo)",
  disc: "Imagem do disco",
  folder: "Pasta do jogo",
  "exefs-romfs": "ExeFS + RomFS extraídos do jogo",
  "pkg-folder": "Pasta extraída do PKG",
  "pc-files": "Arquivos do jogo original de PC",
  arcade: "ROM set de arcade (.zip do MAME)",
};

/** Ports whose behaviour is known from the project itself (curated). */
const KNOWN_KEEP: Record<string, KeepPolicy> = {
  "oot-soh": "discard-after-setup",
  "mm-2s2h": "discard-after-setup",
  "mm-recomp": "discard-after-setup",
  "oot-recomp": "discard-after-setup",
  "sf64-starship": "discard-after-setup",
  "sf64-recomp": "discard-after-setup",
  "mk64-spaghettikart": "discard-after-setup",
  "banjo-recomp": "discard-after-setup",
  "goemon64-recomp": "discard-after-setup",
  "unleashed-recomp": "discard-after-setup",
  "opengoal-launcher": "discard-after-setup",
  "zelda3-pc": "discard-after-setup",
  "smw-pc": "discard-after-setup",
  "pt-shadps4": "keep-extracted",
};

function consoleKeep(port: PortItem, kind: NeedKind): KeepPolicy {
  switch (kind) {
    case "none":
      return "nothing";
    case "exefs-romfs":
    case "pkg-folder":
      return "keep-extracted";
    case "folder":
    case "pc-files":
      return "keep-folder";
  }
  if (port.console === "Nintendo 64") return "discard-after-setup";
  if (port.console === "Xbox 360") return "discard-after-setup";
  return "keep-file";
}

function keepCopy(policy: KeepPolicy, kind: NeedKind, source: "project" | "console", console: string): { title: string; detail: string } {
  const what = kind === "disc" ? "a ISO/imagem" : kind === "rom" ? "a ROM" : kind === "arcade" ? "o .zip" : "o arquivo";
  const rule = source === "console" ? ` (comportamento comum dos ports de ${console}; o projeto não detalha)` : "";
  switch (policy) {
    case "nothing":
      return { title: "Nenhum arquivo seu é necessário", detail: "Instale e jogue." };
    case "discard-after-setup":
      return {
        title: `Depois de configurar, pode apagar ${what}`,
        detail: `Na primeira execução o port copia ou converte o que precisa para a pasta dele${rule}. Apague o original só depois que o jogo abrir e salvar; se reinstalar o port, ele vai pedir de novo.`,
      };
    case "keep-file":
      return {
        title: `Guarde ${what}`,
        detail: `O port lê ${what} toda vez que abre${rule}. Não apague: deixe na biblioteca (Organizar jogos) ou na pasta do port. Formatos comprimidos aceitos economizam espaço.`,
      };
    case "keep-folder":
      return {
        title: "Guarde a pasta do jogo",
        detail: `O port lê os arquivos do jogo a cada execução${rule}. Você pode mover a pasta para a biblioteca, mas não apague.`,
      };
    case "keep-extracted":
      return {
        title: "Guarde a pasta extraída; o pacote original pode ir",
        detail:
          kind === "exefs-romfs"
            ? "O port usa as pastas exefs/ e romfs/. Depois de extrair (Ferramentas → NSTool), o NSP/XCI não é mais necessário — guarde-o só se quiser extrair de novo."
            : kind === "pkg-folder"
              ? "O port roda a partir da pasta extraída (eboot.bin + sce_sys). O .pkg só serve para extrair de novo."
              : "O port usa a pasta extraída; o arquivo de onde ela saiu pode ser apagado.",
      };
  }
}

function detectKeys(port: PortItem, text: string, kind: NeedKind, platforms: string[]): { keys: string[]; notes: string[] } {
  const keys: string[] = [];
  const notes: string[] = [];
  const add = (k: string) => !keys.includes(k) && keys.push(k);
  if (kind === "exefs-romfs" || /prod\.keys/i.test(text)) add("switch-prod-keys");
  if (/title\.keys/i.test(text)) add("switch-title-keys");
  if (platforms.includes("3ds")) {
    if (/decrypt/i.test(text)) notes.push("A ROM de 3DS precisa estar descriptografada (ou importe o aes_keys.txt).");
    if (/aes_keys/i.test(text)) add("3ds-aes-keys");
  }
  const biosOptional = /bios (is )?optional|no bios needed|openbios is included|bios opcional|sem bios/i.test(text);
  if (/\bbios\b/i.test(text) || (port.biosRequirements ?? []).length) {
    if (platforms.includes("ps1")) add("ps1-bios");
    if (platforms.includes("ps2")) add("ps2-bios");
    if (platforms.includes("saturn") || /saturn bios/i.test(text)) add("saturn-bios");
    if (platforms.includes("segacd") && /sega cd|mega-cd/i.test(text)) add("segacd-bios");
    if (platforms.includes("dreamcast")) add("dc-boot");
    if (biosOptional) notes.push("BIOS opcional: o port funciona sem ela.");
  }
  if (/firmware/i.test(text) && platforms.includes("ps3")) add("ps3-firmware");
  return { keys, notes };
}

function detectPrep(kind: NeedKind, platforms: string[], formats: string[], unsupported: string[]): PrepStep[] {
  const f = (x: string) => formats.includes(x);
  const steps: PrepStep[] = [];
  const p = (x: string) => platforms.includes(x);
  if (kind === "exefs-romfs") {
    steps.push({ tool: "nsz", op: "nsz-to-nsp", label: "NSZ/XCZ → NSP/XCI (se o seu dump estiver comprimido)" });
    steps.push({ tool: "nstool", op: "switch-extract-romfs", label: "Extrair exefs e romfs do NSP/XCI" });
  }
  if (p("xbox360")) {
    steps.push({ tool: "native", op: "xbox360-god-to-iso", label: "GOD → ISO (se o jogo está instalado no HD do 360)" });
    if (f("Pasta") || f("XEX")) steps.push({ tool: "extract-xiso", op: "xbox-iso-extract", label: "ISO → pasta com default.xex" });
  }
  if (p("xbox")) {
    steps.push({ tool: "extract-xiso", op: "xbox-iso-rebuild", label: "Dump de disco completo → XISO" });
    if (f("Pasta")) steps.push({ tool: "extract-xiso", op: "xbox-iso-extract", label: "ISO → pasta com default.xbe" });
  }
  if (p("ps1")) {
    if (f("CHD")) steps.push({ tool: "chdman", op: "disc-to-chd-cd", label: "CUE/BIN → CHD (aceito e bem menor)" });
    else steps.push({ tool: "chdman", op: "chd-to-cue", label: "CHD → CUE/BIN (o port não lê CHD)" });
    steps.push({ tool: "psxpackager", op: "pbp-to-cue", label: "EBOOT .pbp → CUE/BIN" });
  }
  if (p("ps2")) {
    if (!f("CHD")) steps.push({ tool: "chdman", op: "chd-to-iso", label: "CHD → ISO (o port só lê ISO)" });
    steps.push({ tool: "maxcso", op: "cso-to-iso", label: "CSO → ISO" });
  }
  if (p("psp")) steps.push({ tool: "maxcso", op: "cso-to-iso", label: "CSO ↔ ISO" });
  if (p("gamecube") || p("wii")) {
    if (!f("RVZ") || unsupported.includes("RVZ")) steps.push({ tool: "dolphin-tool", op: "gc-wii-to-iso", label: "RVZ/WBFS → ISO" });
    else steps.push({ tool: "dolphin-tool", op: "gc-wii-to-rvz", label: "ISO → RVZ (aceito e bem menor)" });
  }
  if (p("dreamcast")) steps.push({ tool: "chdman", op: "chd-to-gdi", label: "CHD → GDI" });
  if (p("ps3")) steps.push({ tool: "ps3iso", op: "ps3-iso-extract", label: "ISO → pasta PS3_GAME" });
  if (p("wiiu")) steps.push({ tool: "zarchive", op: "wua-extract", label: ".wua → pasta" });
  if (p("3ds")) {
    steps.push({ tool: "makerom", op: "3ds-cia-to-cci", label: "CIA → .3ds" });
    steps.push({ tool: "ctrtool", op: "3ds-extract-romfs", label: "Extrair exefs/romfs" });
  }
  if (p("n64")) steps.push({ tool: "native", op: "n64-to-z64", label: ".v64/.n64 → .z64" });
  if (p("snes")) steps.push({ tool: "native", op: "snes-remove-header", label: "Remover cabeçalho de 512 bytes" });
  return steps;
}

export function analyzeGameNeeds(port: PortItem): GameNeeds {
  const r = port.romRequirements;
  const raw = [r.fileDescription, r.instructions, r.ptSpecialNote ?? "", r.targetFilename ?? ""].join(" ");
  const text = stripBoilerplate(raw);
  const platforms = CATEGORY_PLATFORMS[port.console as Exclude<ConsoleCategory, "All">] ?? [];
  const { formats, unsupported } = detectFormats(port, text);
  const kind = detectKind(port, text, formats);

  const reg = detectRegions(text + " " + (r.targetFilename ?? "").replace(/baserom\.us/i, " USA ").replace(/baserom\.(eu|pal)/i, " europe ").replace(/baserom\.jp/i, " japan "));
  let regionGuess = false;
  let regions = reg.regions;
  if (!regions.length && !reg.regionFree && !reg.anyRegion && /norte-americana, salvo indicação/i.test(raw)) {
    regions = ["USA"];
    regionGuess = true;
  }
  const regionLabel = reg.regionFree
    ? "Livre de região (region-free)"
    : reg.anyRegion
      ? "Qualquer região"
      : regions.length
        ? (regions.length === 1 ? "Só " : "") + regions.map((x) => REGION_LABEL[x] ?? x).join(" ou ")
        : kind === "none"
          ? "—"
          : "Não informada pelo projeto";

  const version =
    text.match(/\bversion\s+(\d+\.\d+(?:\.\d+)?)/i)?.[1] ??
    text.match(/\bv(\d+\.\d+\.\d+)\b/)?.[1] ??
    text.match(/\bvers[ãa]o\s+(\d+\.\d+(?:\.\d+)?)/i)?.[1] ??
    (text.match(/\brev(?:ision)?\.?\s*(\d+)\b/i) ? `Rev ${text.match(/\brev(?:ision)?\.?\s*(\d+)\b/i)![1]}` : null);
  const serials = [
    ...new Set(
      [
        ...text.matchAll(/\b(SLUS|SCUS|SLES|SCES|SLPS|SLPM|SCPS|SLKA|BLUS|BLES|BCUS|BCES|BLJM|NPUB|NPEB|CUSA|PCSA|PCSE|PCSB|PCSG|ULUS|ULES|UCUS|UCES)[-_ ]?(\d{5})\b/g),
      ].map((m) => `${m[1]}-${m[2]}`),
    ),
    ...[...text.matchAll(/title id:?\s*(?:0x)?([0-9a-f]{8})\b/gi)].map((m) => m[1].toUpperCase()),
  ];
  const exactDump = /sha-?1|md5|crc|hash|redump|no-intro|exact/i.test(text);

  let keep: KeepPolicy;
  let keepSource: "project" | "console" = "project";
  if (KNOWN_KEEP[port.id]) keep = KNOWN_KEEP[port.id];
  else if (kind === "none") keep = "nothing";
  else if (/\.o2r|\.otr|gera o .*\.o2r|generates? .*\.(o2r|otr)|extracts? (the )?assets|extrai os assets|installer (copies|extracts)|copies the game files|copia os arquivos/i.test(text)) keep = "discard-after-setup";
  else if (/extracted into an? .*folder|extracted files|extraíd[oa]s? para a pasta/i.test(text) && kind === "disc") keep = "keep-extracted";
  else {
    keep = consoleKeep(port, kind);
    keepSource = kind === "exefs-romfs" || kind === "pkg-folder" || kind === "folder" || kind === "pc-files" ? "project" : "console";
  }
  const copy = keepCopy(keep, kind, keepSource, port.console);
  const { keys, notes } = detectKeys(port, text, kind, platforms);
  if (exactDump) notes.push("O port confere o dump: use um dump fiel (Redump/No-Intro), sem patches ou traduções.");
  if (/full-disc dumps must be converted/i.test(text)) notes.push("Dump de disco completo precisa virar XISO antes (Ferramentas → Otimizar ISO).");
  if (/keep the \.cue|keep each \.cue|next to its \.bin/i.test(text)) notes.push("Mantenha o .cue junto dos .bin.");
  if (/no update|without (any )?updates?|sem atualiza/i.test(text)) notes.push("Sem atualizações: só o jogo base.");

  return {
    kind,
    kindLabel: KIND_LABEL[kind],
    formats,
    unsupported,
    regions,
    excludedRegions: reg.excluded,
    regionFree: reg.regionFree,
    anyRegion: reg.anyRegion,
    regionLabel,
    regionGuess,
    version,
    serials: serials.slice(0, 4),
    exactDump,
    keep,
    keepTitle: copy.title,
    keepDetail: copy.detail,
    keepSource,
    keys,
    notes,
    prep: kind === "none" ? [] : detectPrep(kind, platforms, formats, unsupported),
    platforms,
  };
}

/** One short line for cards: "ISO · EUA · guarde o arquivo". */
export function needsSummary(n: GameNeeds): string {
  if (n.kind === "none") return "Não precisa de arquivo seu";
  const fmt = n.kind === "exefs-romfs" ? "ExeFS+RomFS" : n.kind === "pkg-folder" ? "Pasta do PKG" : n.kind === "pc-files" ? "Arquivos de PC" : n.formats.slice(0, 3).join("/") || n.kindLabel;
  const region = n.regionFree ? "região livre" : n.anyRegion ? "qualquer região" : n.regions.length && !n.regionGuess ? n.regions.map((r) => (r === "USA" ? "EUA" : r === "Europe" ? "EUR" : r === "Japan" ? "JPN" : r)).join("/") : null;
  const keep =
    n.keep === "discard-after-setup" ? "original descartável" : n.keep === "keep-file" ? "guarde o arquivo" : n.keep === "keep-folder" ? "guarde a pasta" : n.keep === "keep-extracted" ? "guarde a extração" : null;
  return [fmt, region, keep].filter(Boolean).join(" · ");
}
