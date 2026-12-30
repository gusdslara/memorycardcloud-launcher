<script lang="ts">
  /**
   * Espaço de anúncio do site: um por página, sempre depois do conteúdo principal, identificado, com altura
   * reservada (não empurra a página) e carregado só quando chega perto da tela.
   *  - Com o ID do AdSense em $lib/ads.config.json: anúncio do Google (não personalizado).
   *  - Sem ID, sem o bloco ou com bloqueador: o mesmo aviso da casa que o app mostra no computador.
   *  - Quem tem plano ou comprou "Sem anúncios": nada, e nenhum script do Google é carregado.
   */
  import { computeAdFree } from "$shared/services/adPolicy.ts";
  import InfinityIcon from "lucide-svelte/icons/infinity";
  import config from "$lib/ads.config.json";
  import { session } from "$lib/session";

  let { slot }: { slot: keyof typeof config.slots } = $props();

  const client = /^ca-pub-\d{10,}$/.test(config.client) ? config.client : "";
  const unit = $derived(client ? config.slots[slot] : "");
  // Só decide depois de saber quem é: conta sem anúncios não pode ver nem um piscar
  const show = $derived(($session.status === "anon" || !!$session.user) && !computeAdFree($session.user));
  let blocked = $state(false);

  type AdsQueue = unknown[] & { requestNonPersonalizedAds?: number };
  const SCRIPT_ID = "adsbygoogle-js";

  function loadScript(onfail: () => void) {
    let s = document.getElementById(SCRIPT_ID) as HTMLScriptElement | null;
    if (!s) {
      s = document.createElement("script");
      s.id = SCRIPT_ID;
      s.async = true;
      s.crossOrigin = "anonymous";
      s.src = `https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=${client}`;
      document.head.appendChild(s);
    }
    s.addEventListener("error", onfail, { once: true });
  }

  /** Pede o anúncio quando o bloco chega perto da tela (uma vez por bloco). */
  function google(node: HTMLElement) {
    const io = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        io.disconnect();
        loadScript(() => (blocked = true));
        try {
          const w = window as unknown as { adsbygoogle?: AdsQueue };
          const queue = (w.adsbygoogle ??= [] as AdsQueue);
          queue.requestNonPersonalizedAds = 1;
          queue.push({});
        } catch {
          blocked = true;
        }
      },
      { rootMargin: "300px 0px" },
    );
    io.observe(node);
    return { destroy: () => io.disconnect() };
  }
</script>

{#if show}
  <aside class="ad" aria-label={unit && !blocked ? "Publicidade" : "Apoie o MemoryCard"}>
    {#if unit && !blocked}
      <span class="tag-ad">Publicidade</span>
      <div class="unit" use:google>
        <ins class="adsbygoogle" style="display:block" data-ad-client={client} data-ad-slot={unit} data-ad-format="horizontal" data-full-width-responsive="false"></ins>
      </div>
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
