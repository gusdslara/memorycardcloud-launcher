<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import PortReviews from "$lib/components/PortReviews.svelte";
  import PortComments from "$lib/components/PortComments.svelte";
  import PortVersions from "$lib/components/PortVersions.svelte";
  import { optionLabel, reportsLine } from "$shared/services/reviewsApi.ts";
  import ItemArt from "$shared/components/ItemArt.svelte";
  import type { SupportedPlatform } from "$shared/types/ports";
  import { portById, portOptions, consoleLabel, TYPE_LABEL } from "$lib/catalog";
  import { live } from "$lib/live";
  import { detectPlatform, PLATFORM_NAME, PLATFORMS } from "$lib/site";
  import { downloadOptions } from "$lib/downloads";
  import DownloadPanel from "$lib/components/DownloadPanel.svelte";
  import SubscribeCallout from "$lib/components/SubscribeCallout.svelte";
  import LegalNote from "$lib/components/LegalNote.svelte";
  import { coverArt, isRejectedArt } from "$shared/art";
  import ProjectSource from "$shared/components/ProjectSource.svelte";
  import { projectLinks } from "$shared/services/projectLinks.ts";
  import AdSlot from "$lib/components/AdSlot.svelte";
  import GameDetails from "$shared/components/GameDetails.svelte";
  import { analyzeGameNeeds } from "$shared/services/gameNeeds.ts";
  import { estimateInstallSize, formatApproxBytes } from "$shared/data/installSize.ts";

  let { data } = $props();
  const port = $derived(portById.get(data.id)!);
  // Todos os projetos do jogo (o recomendado primeiro); trocar no seletor abre a página do outro projeto
  const options = $derived(portOptions(port.id));
  const gameTitle = $derived(options[0]?.projectName ?? port.projectName);
  const cover = $derived(options.map((p) => $live[p.id]?.images.cover).find(Boolean));
  // Screenshots: com a gameplay revisada pelo servidor (IA), só as conferidas; senão as do build menos as rejeitadas
  const reviewed = $derived(options.map((p) => $live[p.id]?.images).find((im) => im?.reviewed));
  const meta = $derived.by(() => {
    if (!data.meta && !reviewed) return undefined;
    const base = data.meta ?? {};
    const shots = reviewed
      ? (reviewed.shots ?? []).map((url) => ({ url, source: "memorycard" }))
      : (base.shots ?? []).filter((s) => !isRejectedArt(s.url));
    return { ...base, shots };
  });
  function switchProject(id: string) {
    if (id !== port.id) goto(`/ports/${id}/`, { replaceState: true, noScroll: true, keepFocus: true });
  }
  let platform = $state<SupportedPlatform>("windows");
  onMount(() => (platform = detectPlatform()));
  const req = $derived(port.romRequirements);
  // Tipo de arquivo, formatos, região e se dá para apagar o original (mesma análise do app)
  const needs = $derived(analyzeGameNeeds(port));
  const KEY_NAMES: Record<string, string> = {
    "switch-prod-keys": "prod.keys do seu Switch",
    "switch-title-keys": "title.keys do seu Switch",
    "3ds-aes-keys": "aes_keys.txt do seu 3DS",
    "ps1-bios": "BIOS do PS1",
    "ps2-bios": "BIOS do PS2",
    "ps3-firmware": "Firmware do PS3",
    "saturn-bios": "BIOS do Saturn",
    "segacd-bios": "BIOS do Sega CD",
    "dc-boot": "BIOS do Dreamcast",
  };
  const REGION_PT: Record<string, string> = { USA: "EUA", Europe: "Europa", Japan: "Japão", Korea: "Coreia", Asia: "Ásia" };
  const osList = $derived(port.supportedOs.map((o) => PLATFORM_NAME[o] ?? o));
  // Espaço estimado depois de instalado no sistema escolhido: port (release ao vivo) + arquivos do jogo
  const sizePlatform = $derived(port.supportedOs.includes(platform) ? platform : port.supportedOs[0]);
  const livePlat = $derived(sizePlatform ? $live[port.id]?.platforms?.[sizePlatform] : undefined);
  const here = $derived($live[port.id]?.platforms?.[platform]);
  const size = $derived(sizePlatform ? estimateInstallSize(port, sizePlatform, livePlat?.size, livePlat?.assetName) : null);
</script>

<svelte:head>
  <title>{port.name} ({port.projectName}): download oficial | MemoryCard.cloud</title>
  <meta name="description" content={`${port.description} Download oficial para ${osList.join(", ")}.`} />
</svelte:head>

<article class="wrap detail">
  <nav class="crumbs" aria-label="Você está em">
    <a href="/ports/">Ports</a>
    <span aria-hidden="true">/</span>
    <span>{consoleLabel(port.console)}</span>
  </nav>

  <div class="detail-grid">
    <header class="detail-head stack">
      <div class="item-head">
        <div class="item-art">
          <ItemArt shape="cover" size={104} title={gameTitle} seed={port.console} label={consoleLabel(port.console)} sources={coverArt(gameTitle, cover)} />
        </div>
        <div class="txt">
          <p class="eyebrow">{gameTitle}</p>
          <h1>{port.name}</h1>
          <p class="byline">por {port.author}</p>
        </div>
      </div>
      <ul class="cluster badges" aria-label="Características">
        <li class="badge">{TYPE_LABEL[port.portType] ?? port.portType}</li>
        <li class="badge">{consoleLabel(port.console)}</li>
        {#each osList as os}<li class="badge">{os}</li>{/each}
      </ul>
      {#if options.length > 1}
        <label class="project">
          <span class="project-label">Projeto ({options.length} para {gameTitle})</span>
          <select value={port.id} onchange={(e) => switchProject(e.currentTarget.value)}>
            {#each options as o, i (o.id)}
              <option value={o.id}>{optionLabel(o, i === 0)}</option>
            {/each}
          </select>
          <span class="fine">{reportsLine(port.stats?.reports)}. O recomendado é o mais usado e mais bem avaliado; trocar aqui troca o download e as informações.</span>
        </label>
      {:else}
        <p class="fine">{reportsLine(port.stats?.reports)}</p>
      {/if}
    </header>

    <aside class="detail-side">
      <DownloadPanel
        options={PLATFORMS.map((pl) => downloadOptions("port", port, pl, $live[port.id]?.platforms[pl]))}
        installId={`port/${port.id}`}
        title={port.name}
        projects={port.platformProjects}
        bind:platform
      />
      <div class="origin">
        <ProjectSource
          links={projectLinks(port, platform)}
          stars={port.platformProjects?.[platform] ? undefined : port.stats?.stars}
          version={here?.version}
          publishedAt={here?.publishedAt}
          releasePage={here?.releasePage}
          headingLevel={2}
        />
      </div>
    </aside>

    <div class="detail-main">
      <section class="stack-sm prose" aria-label="Sobre">
        <p class="lead">{port.description}</p>
        {#if port.longDescription}<p class="muted">{port.longDescription}</p>{/if}
        {#if port.compatibilityNote}<p class="notice notice-warn">{port.compatibilityNote}</p>{/if}
      </section>

      <div class="card card-lg">
        <GameDetails meta={meta} title={gameTitle} variant="page" headingLevel={2} />
      </div>

      <section class="card card-lg stack-sm" aria-labelledby="req-title">
        <h2 id="req-title" class="section-title">O que você precisa</h2>
        <p>{req.fileDescription}.</p>
        <dl class="needs">
          <div><dt>Arquivo do jogo</dt><dd>{needs.kindLabel}</dd></div>
          {#if size && sizePlatform}
            <div>
              <dt>Espaço depois de instalado</dt>
              <dd title="{size.gameNote}. O port {livePlat?.size ? 'pelo tamanho da release' : 'pelo tamanho típico'}.">
                {formatApproxBytes(size.totalBytes)} no {PLATFORM_NAME[sizePlatform] ?? sizePlatform}
                <span class="fine">(port {formatApproxBytes(size.portBytes)} + jogo {formatApproxBytes(size.gameBytes)}, estimativa)</span>
              </dd>
            </div>
          {/if}
          {#if needs.kind !== "none"}
            <div>
              <dt>Formatos aceitos</dt>
              <dd class="cluster exts">
                {#each needs.formats as f}<code class="tag">{f}</code>{/each}
                {#each needs.unsupported as f}<code class="tag" style="text-decoration: line-through; opacity: 0.7" title="Não funciona">{f}</code>{/each}
              </dd>
            </div>
            <div>
              <dt>Região</dt>
              <dd>
                {needs.regionLabel}{needs.regionGuess ? " (padrão dos ports de N64)" : ""}
                {#each needs.excludedRegions as r}<span class="badge badge-warn" style="margin-left: 0.4rem">{REGION_PT[r] ?? r} não funciona</span>{/each}
              </dd>
            </div>
          {/if}
          {#if needs.version || needs.serials.length}
            <div><dt>Versão</dt><dd>{[needs.version, ...needs.serials].filter(Boolean).join(" · ")}</dd></div>
          {/if}
          {#if needs.keys.length}
            <div><dt>Chaves e BIOS</dt><dd>{needs.keys.map((k) => KEY_NAMES[k] ?? k).join(", ")} (o app guarda e aplica)</dd></div>
          {/if}
        </dl>
        <p class="notice {needs.keep === 'discard-after-setup' || needs.keep === 'nothing' ? 'notice-success' : 'notice-warn'}">
          <strong>{needs.keepTitle}.</strong> {needs.keepDetail}
        </p>
        {#each needs.notes as n}<p class="fine">{n}</p>{/each}
        {#if req.instructions}<p class="muted">{req.instructions}</p>{/if}
        <p class="fine">Traga a sua própria cópia do jogo, obtida de forma legal: o MemoryCard não oferece nem envia ROMs ou ISOs.</p>
      </section>

      <section class="card card-lg stack-sm" aria-labelledby="app-title">
        <h2 id="app-title" class="section-title">Instalação completa pelo app</h2>
        <ol class="flow">
          <li>Baixa a release oficial de {port.name} pelo nosso servidor e aplica a config do seu aparelho.</li>
          <li>Encontra o seu arquivo do jogo ({req.fileDescription}) na pasta que você indicar e coloca no lugar certo.</li>
          <li>Adiciona o jogo ao launcher, com controle configurado e o save no backup automático.</li>
        </ol>
      </section>

      {#if port.release}<PortVersions portId={port.id} bind:platform />{/if}

      <AdSlot slot="port" />
      <PortReviews {port} {options} />
      <PortComments portId={port.id} portName={port.name} />
      <SubscribeCallout context="port" game={port.projectName} />
      <LegalNote />
    </div>
  </div>
</article>

<style>
  .origin {
    margin-top: var(--s-4);
  }
  .needs {
    display: grid;
    gap: 0.6rem 1.5rem;
    grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
    margin: 0;
  }
  .needs dt {
    font-size: 0.78rem;
    color: var(--muted);
  }
  .needs dd {
    margin: 0.15rem 0 0;
    color: var(--ink);
  }
  .txt {
    min-width: 0;
  }
  .project {
    display: grid;
    gap: var(--s-2);
  }
  .project-label {
    font-size: var(--fs-sm);
    font-weight: 600;
    color: var(--ink-2);
  }
  .project select {
    width: 100%;
    min-height: 44px;
    padding: 0 12px;
    border-radius: var(--r-md);
    background: var(--panel);
    border: 1px solid var(--rule);
    color: var(--ink);
    font: inherit;
    font-size: var(--fs-sm);
  }
  .project select:focus-visible {
    outline: 2px solid var(--action);
    outline-offset: 2px;
  }
  .badges {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .exts {
    margin-top: var(--s-1);
  }
  .flow {
    margin: 0;
    padding-left: 20px;
    display: grid;
    gap: var(--s-2);
    color: var(--muted);
  }
  .flow li::marker {
    color: var(--ink);
    font-weight: 600;
  }
</style>
