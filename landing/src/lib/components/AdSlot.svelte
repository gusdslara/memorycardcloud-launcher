<script lang="ts">
  /**
   * Espaço de anúncio do site: um por página, sempre depois do conteúdo principal, identificado, com altura
   * reservada (não empurra a página) e carregado só quando chega perto da tela.
   *  - Com o ID do AdSense em $lib/ads.config.json: anúncio do Google (não personalizado).
   *  - Sem ID e com "test": true: anúncio de teste do Google, identificado como teste.
   *  - Sem o bloco, sem anúncio para mostrar ou com bloqueador: o mesmo aviso da casa que o app mostra no computador.
   *  - Quem tem plano ou comprou "Sem anúncios": nada, e nenhum script do Google é carregado.
   */
  import { computeAdFree } from "$shared/services/adPolicy.ts";
  import InfinityIcon from "lucide-svelte/icons/infinity";
  import config from "$lib/ads.config.json";
  import { adUnitFor, testAdSize, type AdSlotName } from "$lib/ads";
  import { session } from "$lib/session";

  let { slot }: { slot: AdSlotName } = $props();

  const ad = $derived(adUnitFor(config, slot));
  // Só decide depois de saber quem é: conta sem anúncios não pode ver nem um piscar
  const show = $derived(($session.status === "anon" || !!$session.user) && !computeAdFree($session.user));
  let blocked = $state(false);

  type AdsQueue = unknown[] & { requestNonPersonalizedAds?: number };

  function loadScript(id: string, src: string, onfail: () => void) {
    let s = document.getElementById(id) as HTMLScriptElement | null;
    if (!s) {
      s = document.createElement("script");
      s.id = id;
      s.async = true;
      s.crossOrigin = "anonymous";
      s.src = src;
      document.head.appendChild(s);
    }
    s.addEventListener("error", onfail, { once: true });
  }

  /** Roda uma vez, quando o bloco chega perto da tela. */
  function whenNear(node: HTMLElement, start: () => void) {
    const io = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        io.disconnect();
        start();
      },
      { rootMargin: "300px 0px" },
    );
    io.observe(node);
    return () => io.disconnect();
  }

  function adsense(node: HTMLElement, client: string) {
    const stop = whenNear(node, () => {
      loadScript("adsbygoogle-js", `https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=${client}`, () => (blocked = true));
      try {
        const w = window as unknown as { adsbygoogle?: AdsQueue };
        const queue = (w.adsbygoogle ??= [] as AdsQueue);
        queue.requestNonPersonalizedAds = 1;
        queue.push({});
      } catch {
        blocked = true;
      }
    });
    return { destroy: stop };
  }

  interface GptSlot {
    addService(service: unknown): GptSlot;
  }
  interface Gpt {
    cmd: { push(fn: () => void): unknown };
    defineSlot(path: string, size: [number, number], id: string): GptSlot | null;
    pubads(): {
      setPrivacySettings(s: { nonPersonalizedAds: boolean }): unknown;
      addEventListener(type: "slotRenderEnded", fn: (e: { slot: GptSlot; isEmpty: boolean }) => void): unknown;
      removeEventListener(type: "slotRenderEnded", fn: (e: { slot: GptSlot; isEmpty: boolean }) => void): unknown;
    };
    enableServices(): void;
    display(id: string): void;
    destroySlots(slots: GptSlot[]): boolean;
  }

  function testAd(node: HTMLElement, path: string) {
    let gone = false;
    let defined: GptSlot | null = null;
    const w = window as unknown as { googletag?: Gpt };
    const ended = (e: { slot: GptSlot; isEmpty: boolean }) => {
      if (e.slot === defined && e.isEmpty) blocked = true;
    };
    const stop = whenNear(node, () => {
      const size = testAdSize(node.clientWidth);
      if (!size) {
        blocked = true;
        return;
      }
      const gpt = (w.googletag ??= { cmd: [] as (() => void)[] } as unknown as Gpt);
      loadScript("gpt-js", "https://securepubads.g.doubleclick.net/tag/js/gpt.js", () => (blocked = true));
      gpt.cmd.push(() => {
        if (gone) return;
        const g = w.googletag!;
        g.pubads().setPrivacySettings({ nonPersonalizedAds: true });
        g.pubads().addEventListener("slotRenderEnded", ended);
        defined = g.defineSlot(path, size, node.id)?.addService(g.pubads()) ?? null;
        g.enableServices();
        if (defined) g.display(node.id);
        else blocked = true;
      });
    });
    return {
      destroy() {
        gone = true;
        stop();
        if (!defined) return;
        w.googletag?.pubads().removeEventListener("slotRenderEnded", ended);
        w.googletag?.destroySlots([defined]);
      },
    };
  }
</script>

{#if show}
  <aside class="ad" aria-label={ad.kind !== "house" && !blocked ? "Publicidade" : "Apoie o MemoryCard"}>
    {#if ad.kind === "adsense" && !blocked}
      <span class="tag-ad">Publicidade</span>
      <div class="unit" use:adsense={ad.client}>
        <ins class="adsbygoogle" style="display:block" data-ad-client={ad.client} data-ad-slot={ad.unit} data-ad-format="horizontal" data-full-width-responsive="false"></ins>
      </div>
    {:else if ad.kind === "test" && !blocked}
      <span class="tag-ad">Publicidade (teste)</span>
      <div class="unit test" id={`gpt-${slot}`} use:testAd={ad.path}></div>
    {:else}
      <div class="house">
        <InfinityIcon size={22} aria-hidden="true" />
        <p><strong>Apoie o projeto e fique sem anúncios para sempre.</strong> <span>R$ 10, pago uma vez, vale no app e no site.</span></p>
        <a class="btn btn-quiet btn-sm" href="/planos/">Ver como</a>
      </div>
    {/if}
  </aside>
{/if}

<style>
  .ad {
    display: grid;
    gap: var(--s-1);
    min-width: 0;
  }
  .tag-ad {
    font-size: 11px;
    color: var(--muted);
  }
  .unit {
    min-height: 100px;
    overflow: hidden;
  }
  /* Mesma altura do anúncio de teste em cada largura (testAdSize), para a página não pular */
  .ad {
    container-type: inline-size;
  }
  .unit.test {
    min-height: 250px;
  }
  @container (min-width: 728px) {
    .unit.test {
      min-height: 90px;
    }
  }
  .house {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2) var(--s-3);
    padding: var(--s-3) var(--s-4);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    background: var(--panel);
    font-size: var(--fs-sm);
    color: var(--muted);
  }
  .house :global(svg) {
    flex: none;
    color: var(--action-hover);
  }
  .house p {
    flex: 1 1 220px;
    min-width: 0;
  }
  .house strong {
    font-weight: 600;
    color: var(--ink);
  }
</style>
