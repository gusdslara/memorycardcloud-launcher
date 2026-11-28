/**
 * Pure helpers of "Novidades" (no app runtime imports, so the tests run them in Node):
 * the entry type, the platform filter, the grouped notification text and the size estimate.
 */
import type { PortItem, SupportedPlatform } from "../types/ports";
import { TYPICAL_GAME_BYTES, estimateInstallSize, type InstallSizeEstimate } from "../data/installSize.ts";

export interface NewsEntry {
  id: number;
  portId: string;
  name: string;
  game: string;
  console: string;
  portType: string;
  repo: string;
  coverUrl: string;
  source: "hunter" | "submission" | "catalog";
  stars: number;
  platforms: SupportedPlatform[];
  portSizes: Partial<Record<SupportedPlatform, number>>;
  createdAt: string;
}

export const PLATFORM_LABEL: Record<SupportedPlatform, string> = {
  windows: "Windows",
  linux: "Linux",
  macos: "macOS",
  android: "Android",
  ios: "iOS",
};

/** Só o que tem build para esta plataforma. Exportado para os testes. */
export function relevantTo(items: NewsEntry[], platform: SupportedPlatform): NewsEntry[] {
  return items.filter((n) => n.platforms.includes(platform));
}

/** Texto da notificação agrupada. Exportado para os testes. */
export function notificationText(items: NewsEntry[], platform: SupportedPlatform, sizeOf: (n: NewsEntry) => string = () => ""): { title: string; body: string } {
  const plat = PLATFORM_LABEL[platform];
  const names = [...new Set(items.map((n) => n.game || n.name))];
  if (items.length === 1) {
    const n = items[0];
    const size = sizeOf(n);
    return {
      title: `Jogo novo para ${plat}: ${n.game || n.name}`,
      body: [n.console && n.console !== "Outros" ? `Port de ${n.console}` : "Port nativo", size && `${size} instalado`].filter(Boolean).join(" · "),
    };
  }
  const shown = names.slice(0, 3);
  const rest = names.length - shown.length;
  const list = rest > 0 ? `${shown.join(", ")} e mais ${rest}` : `${shown.slice(0, -1).join(", ")} e ${shown[shown.length - 1]}`;
  return { title: `${names.length} jogos novos para ${plat}`, body: list };
}

/** Tamanho estimado para a novidade: usa o port do catálogo quando o app já o conhece. */
export function newsSize(n: NewsEntry, platform: SupportedPlatform, port?: PortItem): InstallSizeEstimate {
  const download = n.portSizes[platform];
  if (port) return estimateInstallSize(port, platform, download);
  const consoleKey = (n.console in TYPICAL_GAME_BYTES ? n.console : "Outros") as keyof typeof TYPICAL_GAME_BYTES;
  const gameBytes = TYPICAL_GAME_BYTES[consoleKey];
  const portBytes = download ? Math.round(download * (platform === "android" ? 1.3 : 2)) : platform === "android" ? 80e6 : 90e6;
  return { portBytes, gameBytes, totalBytes: portBytes + gameBytes, confidence: download ? "estimate" : "rough", gameNote: `Típico de ${consoleKey}` };
}
