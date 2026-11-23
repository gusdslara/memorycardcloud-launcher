<script lang="ts">
  /**
   * Compatibilidade por chipset: para cada port de celular, em quais chipsets já há relato e onde falta.
   * Dados de GET /api/reviews/coverage (go-backend/handlers/reviews_chipsets.go), carregados no navegador.
   */
  import { onMount } from "svelte";
  import { fetchCoverage, type Coverage, type CoveragePort } from "$shared/services/communityApi.ts";
  import { API_BASE } from "$lib/site";
  import { portById } from "$lib/catalog";
  import Cpu from "lucide-svelte/icons/cpu";
  import Search from "lucide-svelte/icons/search";

  type Platform = "android" | "ios";
  let platform = $state<Platform>("android");
  let data = $state<Coverage | null>(null);
  let status = $state<"loading" | "ready" | "offline">("loading");
  let query = $state("");
  let show = $state<"missing" | "tested" | "all">("missing");
  let chipset = $state("");
  let limit = $state(60);

  async function load() {
    status = "loading";
    try {
      data = await fetchCoverage(API_BASE, platform);
      status = "ready";
    } catch {
      status = "offline";
    }
  }
  onMount(load);

  function setPlatform(p: Platform) {
    if (p === platform) return;
    platform = p;
    chipset = "";
    limit = 60;
    load();
  }

  const label = (id: string) => data?.chipsets.find((c) => c.id === id)?.label ?? id;
  const keyChipsets = $derived((data?.chipsets ?? []).filter((c) => c.key));
  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    let list: CoveragePort[] = data?.ports ?? [];
    if (q) list = list.filter((p) => `${p.name} ${p.game ?? ""} ${p.console ?? ""}`.toLowerCase().includes(q));
    if (chipset) list = show === "tested" ? list.filter((p) => p.chipsets[chipset]) : list.filter((p) => !p.chipsets[chipset]);
    else if (show === "missing") list = list.filter((p) => p.missing.length > 0);
    else if (show === "tested") list = list.filter((p) => p.total > 0);
    return list;
  });
  const tone = (v: string) => (v === "runs" ? "ok" : v === "issues" ? "warn" : "bad");
  const word = (v: string) => (v === "runs" ? "roda bem" : v === "issues" ? "com problemas" : "não roda");
  const href = (p: CoveragePort) => (portById.has(p.id) ? `/ports/${p.id}/` : "/ports/");
</script>

<svelte:head>
  <title>Compatibilidade por chipset | MemoryCard.cloud</title>
  <meta name="description" content="Em quais chipsets de celular cada port e recomp já foi testado (Snapdragon, Dimensity, Exynos, Tensor, Apple) e onde ainda faltam relatos." />
</svelte:head>

<div class="wrap stack page">
  <header class="stack-sm">
    <p class="eyebrow"><Cpu size={14} aria-hidden="true" /> Relatos dos jogadores</p>
    <h1>Compatibilidade por chipset</h1>
    <p class="lead muted">
      No celular, o que decide se um port roda é o chipset. Aqui está em quais chipsets cada port já foi testado e onde ainda falta alguém contar como rodou.
    </p>
  </header>

  <div class="segmented" role="tablist" aria-label="Sistema">
    <button class="chip" role="tab" aria-selected={platform === "android"} onclick={() => setPlatform("android")}>Android</button>
    <button class="chip" role="tab" aria-selected={platform === "ios"} onclick={() => setPlatform("ios")}>iPhone e iPad</button>
  </div>

  {#if status === "loading"}
    <div class="card skeleton" aria-busy="true" aria-label="Carregando"></div>
  {:else if status === "offline" || !data}
    <div class="card card-lg stack-sm">
      <p>Não deu para carregar os relatos agora.</p>
      <div><button class="btn btn-quiet btn-sm" onclick={load}>Tentar de novo</button></div>
    </div>
  {:else}
    <dl class="totals">
      <div><dt>Ports para {platform === "android" ? "Android" : "iOS"}</dt><dd>{data.totals.ports}</dd></div>
      <div><dt>Com relato</dt><dd>{data.totals.withReports}</dd></div>
      <div><dt>Sem nenhum relato</dt><dd class="warn">{data.totals.withoutReports}</dd></div>
      <div><dt>Relatos</dt><dd>{data.totals.reports}</dd></div>
      <div><dt>Relatos sem chipset</dt><dd>{data.totals.unknownChipset}</dd></div>
    </dl>

    <section class="stack-sm" aria-labelledby="chips-h">
      <h2 id="chips-h" class="section-title">Chipsets</h2>
      <p class="muted small">Toque num chipset para ver os ports que ainda não têm relato nele.</p>
      <ul class="chipsets">
        {#each data.chipsets as c (c.id)}
          <li>
            <button type="button" class="cs" class:on={chipset === c.id} aria-pressed={chipset === c.id} onclick={() => { chipset = chipset === c.id ? "" : c.id; limit = 60; }}>
              <span class="cs-name">{c.label}</span>
              <span class="cs-meta">{c.ports} de {data.totals.ports} ports · {c.reports} {c.reports === 1 ? "relato" : "relatos"}</span>
              <span class="meter" aria-hidden="true"><span style:width="{data.totals.ports ? (c.ports / data.totals.ports) * 100 : 0}%"></span></span>
            </button>
          </li>
        {/each}
      </ul>
    </section>

    <section class="stack-sm" aria-labelledby="ports-h">
      <h2 id="ports-h" class="section-title">{chipset ? `Ports ${show === "tested" ? "testados" : "sem relato"} em ${label(chipset)}` : "Ports"}</h2>
      <div class="filters">
        <div class="segmented" role="tablist" aria-label="Mostrar">
          <button class="chip" role="tab" aria-selected={show === "missing"} onclick={() => { show = "missing"; limit = 60; }}>Falta relato</button>
          <button class="chip" role="tab" aria-selected={show === "tested"} onclick={() => { show = "tested"; limit = 60; }}>Já testados</button>
          {#if !chipset}<button class="chip" role="tab" aria-selected={show === "all"} onclick={() => { show = "all"; limit = 60; }}>Todos</button>{/if}
        </div>
        <label class="search">
          <Search size={16} aria-hidden="true" />
          <span class="sr-only">Buscar port</span>
          <input type="search" placeholder="Buscar jogo ou console" bind:value={query} oninput={() => (limit = 60)} />
        </label>
      </div>
      <p class="fine" aria-live="polite">{filtered.length} {filtered.length === 1 ? "port" : "ports"}</p>

      {#if !filtered.length}
        <div class="card card-lg"><p class="muted">Nada com esse filtro.</p></div>
      {:else}
        <ul class="ports">
          {#each filtered.slice(0, limit) as p (p.id)}
            <li class="port">
              <div class="port-head">
                <a class="port-name" href={href(p)}>{p.game || p.name}</a>
                <span class="port-sub">{p.name}{p.console ? ` · ${p.console}` : ""} · {p.total ? `${p.total} ${p.total === 1 ? "relato" : "relatos"}` : "sem relatos"}</span>
              </div>
              {#if Object.keys(p.chipsets).length}
                <ul class="tags" aria-label="Chipsets testados">
                  {#each Object.values(p.chipsets) as s (s.chipset)}
                    <li class="tag2 {tone(s.verdict)}" title={`${s.total} relato(s)${s.avgFps ? `, ~${Math.round(s.avgFps)} FPS` : ""}`}>{label(s.chipset)}: {word(s.verdict)}</li>
                  {/each}
                </ul>
              {/if}
              {#if p.missing.length}
                <p class="miss"><strong>Falta:</strong> {p.missing.length === keyChipsets.length ? "todos os chipsets" : p.missing.map(label).join(" · ")}</p>
              {/if}
            </li>
          {/each}
        </ul>
        {#if filtered.length > limit}
          <div><button class="btn btn-quiet" onclick={() => (limit += 60)}>Mostrar mais ({filtered.length - limit})</button></div>
        {/if}
      {/if}
    </section>

    <p class="fine">
      O chipset vem do texto de hardware de cada relato (nossos e importados do RecompLauncher e do Quiver Launcher). Para contar como rodou no seu aparelho, abra a página do port e
      use os comentários, ou avalie pelo app. Dados abertos em <a href="/dados/">/dados</a>.
    </p>
  {/if}
</div>

<style>
  .page {
    padding-block: var(--s-6, 32px);
  }
  .eyebrow {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .skeleton {
    height: 220px;
    animation: pulse 1.2s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.55;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .skeleton {
      animation: none;
    }
  }
  .totals {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: var(--s-3);
    margin: 0;
  }
  .totals > div {
    padding: var(--s-3) var(--s-4);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    background: var(--panel-2);
  }
  dt {
    font-size: var(--fs-xs);
    color: var(--muted);
  }
  dd {
    margin: 0;
    font: 700 28px/1.2 var(--display);
    font-variant-numeric: tabular-nums;
  }
  dd.warn {
    color: var(--warn-ink);
  }
  .chipsets {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: var(--s-2);
  }
  .cs {
    width: 100%;
    min-height: 44px;
    display: grid;
    gap: 4px;
    text-align: left;
    padding: var(--s-3);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
    transition: border-color 0.15s ease;
  }
  .cs:hover {
    border-color: var(--rule-strong);
  }
  .cs.on {
    border-color: var(--focus);
    background: var(--panel-2);
  }
  .cs-name {
    font-weight: 600;
    font-size: var(--fs-sm);
  }
  .cs-meta {
    font-size: var(--fs-xs);
    color: var(--muted);
  }
  .meter {
    height: 4px;
    border-radius: 99px;
    background: var(--rule);
    overflow: hidden;
  }
  .meter span {
    display: block;
    height: 100%;
    background: var(--success-ink);
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-3);
    align-items: center;
    justify-content: space-between;
  }
  .search {
    display: flex;
    align-items: center;
    gap: var(--s-2);
    flex: 1 1 220px;
    max-width: 360px;
    min-height: 44px;
    padding: 0 12px;
    border: 1px solid var(--rule);
    border-radius: var(--r-sm);
    background: var(--night);
    color: var(--muted);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    outline: none;
  }
  .search:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 1px;
  }
  .ports {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .port {
    display: grid;
    gap: var(--s-2);
    padding: var(--s-3) var(--s-4);
  }
  .port + .port {
    border-top: 1px solid var(--rule);
  }
  .port-head {
    display: grid;
    gap: 2px;
  }
  .port-name {
    font-weight: 600;
    color: var(--ink);
  }
  .port-sub {
    font-size: var(--fs-xs);
    color: var(--muted);
  }
  .tags {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .tag2 {
    font-size: var(--fs-xs);
    padding: 3px 8px;
    border-radius: 99px;
    border: 1px solid var(--rule);
  }
  .tag2.ok {
    color: var(--success-ink);
  }
  .tag2.warn {
    color: var(--warn-ink);
  }
  .tag2.bad {
    color: var(--danger-ink);
  }
  .miss {
    margin: 0;
    font-size: var(--fs-xs);
    color: var(--muted);
  }
</style>
