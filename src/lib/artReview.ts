/**
 * Revisão por IA do servidor (go-backend/internal/catalog/ai_review.go), vinda em live.images:
 * capas conferidas e URLs rejeitadas (não são capa/gameplay deste jogo).
 * Alimentado por quem carrega o catálogo ao vivo (app: catalogApi.ts; site: landing/src/lib/live.ts)
 * e lido por coverArt (art.ts) e pelas galerias. Sem dependências: roda no Vite e nos testes do Node.
 */
const rejectedArt = new Set<string>();
const verifiedCovers = new Set<string>();

/** Registra o resultado da revisão do servidor para um item. */
export function noteArtReview(images: { cover?: string; coverVerified?: boolean; rejected?: string[] } | undefined) {
  if (!images) return;
  for (const u of images.rejected ?? []) rejectedArt.add(u);
  if (images.cover && images.coverVerified) verifiedCovers.add(images.cover);
}

/** A URL foi rejeitada pela revisão (não é deste jogo, ou não é capa/gameplay). */
export function isRejectedArt(url: string | undefined): boolean {
  return !!url && rejectedArt.has(url);
}

/** A capa servida pelo servidor foi conferida (pela IA ou pelo superadmin). */
export function isVerifiedCover(url: string | undefined): boolean {
  return !!url && verifiedCovers.has(url);
}
