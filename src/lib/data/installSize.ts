/**
 * Estimated space a port takes once installed: the port itself (download unpacked) plus the
 * game data the player brings (ROM, ISO or game folder). Always an estimate: the real numbers
 * depend on the region/edition of the game and on what the port extracts on first launch.
 *
 * Used by the port page (PortInstallModal), the "Novidades" modal and the landing.
 */
import type { ConsoleCategory, PortItem, SupportedPlatform } from "../types/ports";

const MB = 1e6;
const GB = 1e9;

/** Typical size of the game data per console of origin (most common format the ports ask for). */
export const TYPICAL_GAME_BYTES: Record<Exclude<ConsoleCategory, "All">, number> = {
  "Nintendo 64": 32 * MB, // 8–64 MB cartridges
  NES: 0.5 * MB,
  "Super Nintendo": 3 * MB,
  "Game Boy / GBA": 16 * MB,
  "Nintendo DS / 3DS": 512 * MB, // DS 64–256 MB, 3DS 1–4 GB
  "GameCube / Wii": 1.4 * GB, // GameCube disc; Wii is 4.4 GB
  "Wii U": 12 * GB,
  "Nintendo Switch": 8 * GB,
  "PlayStation 1": 650 * MB,
  "PlayStation 2": 4 * GB,
  "PlayStation 3": 14 * GB,
  "PlayStation 4": 40 * GB,
  "PlayStation 5": 60 * GB,
  "PlayStation Portable": 1.2 * GB,
  Xbox: 4 * GB,
  "Xbox 360": 7 * GB,
  "Sega Genesis / CD": 4 * MB, // Sega CD discs are ~500 MB (see the regex below)
  "Dreamcast / Saturn": 1 * GB,
  Arcade: 60 * MB,
  "PC / Retro": 1 * GB,
  Outros: 500 * MB,
};

/** Typical installed size of the port itself when the release size is unknown. */
const TYPICAL_PORT_BYTES: Record<SupportedPlatform, number> = {
  windows: 90 * MB,
  linux: 90 * MB,
  macos: 110 * MB,
  android: 80 * MB,
  ios: 80 * MB,
};

export type SizeConfidence = "known" | "estimate" | "rough";

export interface InstallSizeEstimate {
  portBytes: number;
  gameBytes: number;
  totalBytes: number;
  /** known: the port size came from the release and the game size from the project's own text. */
  confidence: SizeConfidence;
  /** Short note on where the game number came from ("ISO de Xbox 360", "os jogos variam"). */
  gameNote: string;
}

/** "1,2 GB" / "650 MB" mentioned in the port's own instructions ("cerca de 5,5 GB extraídos"). */
const SIZE_RE = /(\d+(?:[.,]\d+)?)\s*(GB|GiB|MB|MiB)\b/gi;
export function sizesMentioned(text: string): number[] {
  const out: number[] = [];
  for (const m of text.matchAll(SIZE_RE)) {
    const n = Number(m[1].replace(",", "."));
    if (!Number.isFinite(n) || n <= 0) continue;
    out.push(n * (/^g/i.test(m[2]) ? GB : MB));
  }
  return out;
}

/** Ports that need no game data at all (engine remakes with free assets, freeware). */
function needsNoGameData(p: PortItem): boolean {
  const r = p.romRequirements;
  if (!r) return true;
  return r.extensions.length === 0 && !r.fileDescription;
}

/** Game data size: what the port's own text says, else the console's typical size. */
export function estimateGameBytes(p: PortItem): { bytes: number; fromText: boolean; note: string } {
  if (needsNoGameData(p)) return { bytes: 0, fromText: true, note: "Não precisa de arquivos do jogo" };
  const r = p.romRequirements;
  const text = `${r.fileDescription ?? ""} ${r.instructions ?? ""} ${p.compatibilityNote ?? ""}`;
  // only sizes of game data: "requer 4 GB de RAM" is not the game
  const mentioned = sizesMentioned(text.replace(/\d+(?:[.,]\d+)?\s*(GB|MB)\s+de\s+(RAM|mem[oó]ria)/gi, ""));
  if (mentioned.length && mentioned.length <= 3) {
    const sum = mentioned.reduce((a, b) => a + b, 0);
    if (sum >= 1 * MB && sum <= 200 * GB) return { bytes: sum, fromText: true, note: "Tamanho informado pelo projeto" };
  }
  const consoleName = p.console === "All" ? "Outros" : p.console;
  let bytes = TYPICAL_GAME_BYTES[consoleName] ?? TYPICAL_GAME_BYTES.Outros;
  const exts = r.extensions.map((e) => e.toLowerCase());
  if (consoleName === "GameCube / Wii" && /\bwii\b/i.test(`${p.projectName} ${p.name} ${text}`) && !/gamecube/i.test(text)) bytes = 4.4 * GB;
  if (consoleName === "Sega Genesis / CD" && (exts.includes(".cue") || exts.includes(".chd") || /sega cd|mega cd/i.test(text))) bytes = 500 * MB;
  if (consoleName === "Nintendo DS / 3DS" && (exts.includes(".3ds") || exts.includes(".cia") || /3ds/i.test(p.console + text))) bytes = 2 * GB;
  if (consoleName === "Dreamcast / Saturn" && /saturn/i.test(text)) bytes = 600 * MB;
  return { bytes, fromText: false, note: `Típico de ${consoleName}` };
}

/** How much bigger a download gets on disk (zip unpacked; APK keeps native libs extracted). */
function unpackFactor(assetName: string | undefined, platform: SupportedPlatform): number {
  const n = (assetName ?? "").toLowerCase();
  if (/\.(zip|7z|tar\.\w+|tgz|rar)$/.test(n)) return 2.2;
  if (/\.(exe|msi|dmg|pkg)$/.test(n)) return 1.8;
  if (platform === "android" || /\.apk$/.test(n)) return 1.3;
  return 1;
}

/**
 * Full estimate for one platform. `downloadBytes` is the release asset size when known
 * (live catalog, hunter or news entry), `assetName` lets it guess the unpacked size.
 */
export function estimateInstallSize(
  p: PortItem,
  platform: SupportedPlatform,
  downloadBytes?: number,
  assetName?: string,
): InstallSizeEstimate {
  const game = estimateGameBytes(p);
  const portBytes = downloadBytes && downloadBytes > 0 ? Math.round(downloadBytes * unpackFactor(assetName, platform)) : TYPICAL_PORT_BYTES[platform];
  const confidence: SizeConfidence = downloadBytes && game.fromText ? "known" : downloadBytes || game.fromText ? "estimate" : "rough";
  return { portBytes, gameBytes: game.bytes, totalBytes: portBytes + game.bytes, confidence, gameNote: game.note };
}

/** "~7,4 GB" / "~85 MB" (pt-BR decimal comma). */
export function formatApproxBytes(bytes: number, approx = true): string {
  const pre = approx ? "~" : "";
  if (bytes >= 10 * GB) return `${pre}${Math.round(bytes / GB)} GB`;
  if (bytes >= GB) return `${pre}${(bytes / GB).toFixed(1).replace(".", ",")} GB`;
  if (bytes >= MB) return `${pre}${Math.max(1, Math.round(bytes / MB))} MB`;
  return `${pre}${Math.max(1, Math.round(bytes / 1e3))} KB`;
}
