/**
 * Que anúncio cada espaço do site mostra (landing/src/lib/ads.config.json):
 *  - "adsense": `client` (ca-pub-…) e o bloco do espaço preenchidos: anúncio real.
 *  - "test": ainda sem `client` e com `test: true`: unidade de exemplo pública do Google (não rende nada).
 *  - "house": o aviso da casa.
 * Preencher o `client` desliga o teste sozinho.
 */
export type AdSlotName = "catalog" | "port";
export interface AdsConfig {
  client: string;
  test?: boolean;
  slots: Record<AdSlotName, string>;
}
export type AdUnit = { kind: "adsense"; client: string; unit: string } | { kind: "test"; path: string } | { kind: "house" };

/** Unidade usada nos exemplos da documentação do Google Publisher Tag. */
export const GPT_TEST_UNIT = "/6355419/Travel/Europe";

export function adUnitFor(config: AdsConfig, slot: AdSlotName): AdUnit {
  if (/^ca-pub-\d{10,}$/.test(config.client)) {
    const unit = config.slots[slot];
    return /^\d+$/.test(unit) ? { kind: "adsense", client: config.client, unit } : { kind: "house" };
  }
  return config.test ? { kind: "test", path: GPT_TEST_UNIT } : { kind: "house" };
}

/** Tamanho que cabe na coluna sem rolagem lateral; null quando nenhum cabe. */
export function testAdSize(width: number): [number, number] | null {
  if (width >= 728) return [728, 90];
  return width >= 300 ? [300, 250] : null;
}
