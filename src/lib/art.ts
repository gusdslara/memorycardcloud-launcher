/**
 * Artwork resolution shared by the app and the landing page.
 * Order: curated bundled box art → image scraped by our server → covers resolved at build time
 * (artSources.generated.ts: RecompLauncher, libretro-thumbnails, Steam, Wikipedia…) → bundled icon → generated cover.
 * The generated cover (ItemArt) means a card is never empty.
 */
import { COVER_SOURCES, LOGO_SOURCES, artKey } from "./data/artSources";
import { GENERATED_ART, type GeneratedArt } from "./data/artSources.generated";
import { gameKey } from "./data/gameKey";
import { isRejectedArt, isVerifiedCover, serverCoverFit } from "./artReview";
export { noteArtReview, isRejectedArt } from "./artReview";

export interface ArtRef {
  url: string;
  fit: "cover" | "contain";
}

const files = import.meta.glob("./assets/art/**/*.webp", {
  eager: true,
  query: "?url",
  import: "default",
}) as Record<string, string>;

export function bundledCover(projectName: string): string | undefined {
  return files[`./assets/art/covers/${artKey(projectName)}.webp`];
}

export function bundledLogo(emulatorId: string): string | undefined {
  return files[`./assets/art/logos/${emulatorId}.webp`];
}

let byGameKey: Map<string, GeneratedArt> | undefined;
/** Build-time art for a game: exact projectName first, then the same game under another name (gameKey). */
export function generatedArt(projectName: string): GeneratedArt | undefined {
  const exact = GENERATED_ART[projectName];
  if (exact) return exact;
  if (!byGameKey) {
    byGameKey = new Map();
    for (const [title, art] of Object.entries(GENERATED_ART)) {
      const k = gameKey(title);
      if (art.covers.length && !byGameKey.has(k)) byGameKey.set(k, art);
    }
  }
  return byGameKey.get(gameKey(projectName));
}

/** Candidate images for a game cover, best first. */
export function coverArt(projectName: string, scraped?: string): ArtRef[] {
  const bundled = bundledCover(projectName);
  const isBoxArt = (COVER_SOURCES[projectName]?.fit ?? "cover") === "cover";
  const out: ArtRef[] = [];
  // Capa conferida pela revisão do servidor vem antes de tudo; a do pacote fica só como reserva.
  const verified = isVerifiedCover(scraped);
  if (verified) out.push({ url: scraped!, fit: serverCoverFit(scraped!) });
  // A capa do pacote é a mesma da fonte curada: se a revisão rejeitou essa fonte, ela sai também.
  const curated = COVER_SOURCES[projectName];
  const bundledOk = !!bundled && !isRejectedArt(curated?.url);
  if (bundledOk && isBoxArt) out.push({ url: bundled!, fit: "cover" });
  if (scraped && !verified) out.push({ url: scraped, fit: serverCoverFit(scraped) });
  // Curada mas ainda não baixada para o pacote (npm run art:fetch): usa a URL de origem direto
  if (!bundled && curated?.url) out.push({ url: curated.url, fit: curated.fit ?? "cover" });
  for (const c of generatedArt(projectName)?.covers ?? []) out.push({ url: c.url, fit: c.fit });
  if (bundledOk && !isBoxArt) out.push({ url: bundled!, fit: "contain" });
  const seen = new Set<string>();
  return out.filter((a) => !isRejectedArt(a.url) && !seen.has(a.url) && !!seen.add(a.url));
}

/** Candidate images for an emulator logo, best first. */
export function logoArt(emulatorId: string, scraped?: string): ArtRef[] {
  const bundled = bundledLogo(emulatorId);
  const out: ArtRef[] = [];
  if (bundled && LOGO_SOURCES[emulatorId]) out.push({ url: bundled, fit: "contain" });
  if (scraped) out.push({ url: scraped, fit: "contain" });
  return out;
}
