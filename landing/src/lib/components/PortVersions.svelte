<script lang="ts">
  /**
   * Todas as versões (releases) de um port, não só a mais recente: voltar para uma versão que rodava,
   * testar um pré-lançamento ou baixar a outra build da mesma release. Servidor:
   * go-backend/internal/catalog/versions.go (GET /api/catalog/items/:id/versions, cache de 1 h).
   * Quando a release só tem um .zip, o servidor olha dentro dele e mostra o APK/EXE que está lá.
   */
  import { API_BASE, PLATFORM_NAME, type SupportedPlatform } from "$lib/site";
  import { formatBytes } from "$lib/session";
  import History from "lucide-svelte/icons/history";
  import Download from "lucide-svelte/icons/download";
  import ExternalLink from "lucide-svelte/icons/external-link";
  import PackageOpen from "lucide-svelte/icons/package-open";

  interface VersionFile {
    name: string;
    url: string;
    size?: number;
    platform?: string;
    inner?: string;
    guessed?: boolean;
  }
  interface Version {
    repo: string;
    tag: string;
    name?: string;
    publishedAt?: string;
    prerelease?: boolean;
    latest?: boolean;
    page: string;
    platforms: Partial<Record<SupportedPlatform, VersionFile>>;
    files: VersionFile[];
  }
  interface VersionsResponse {
    versions: Version[];
    stale?: boolean;
  }

  let { portId, platform = $bindable<SupportedPlatform>("windows") }: { portId: string; platform?: SupportedPlatform } = $props();

  const PAGE = 6;
  let data = $state<VersionsResponse | null>(null);
  let status = $state<"loading" | "ready" | "none" | "offline">("loading");
  let shown = $state(PAGE);
  let onlyMine = $state(true);

  $effect(() => {
    const id = portId;
    status = "loading";
    shown = PAGE;
    const ctrl = new AbortController();
    fetch(`${API_BASE}/catalog/items/${encodeURIComponent(id)}/versions`, { signal: ctrl.signal })
      .then(async (r) => {
        if (r.status === 404) return (status = "none");
        const body = (await r.json()) as VersionsResponse;
        if (!body?.versions?.length) return (status = r.ok ? "none" : "offline");
        data = body;
        status = "ready";
      })
      .catch((e) => {
        if ((e as Error).name !== "AbortError") status = "offline";
      });
    return () => ctrl.abort();
  });

  // sistema mostrado: o do visitante; se este port não tem build para ele, o primeiro que tem
  const plat = $derived.by<SupportedPlatform>(() => {
    const vs = data?.versions ?? [];
    if (!vs.length || vs.some((v) => v.platforms[platform])) return platform;
    const order: SupportedPlatform[] = ["windows", "android", "linux", "macos", "ios"];
    return order.find((p) => vs.some((v) => v.platforms[p])) ?? platform;
  });
  const list = $derived((data?.versions ?? []).filter((v) => !onlyMine || v.platforms[plat]));
  const hiddenForPlatform = $derived((data?.versions.length ?? 0) - list.length);
  const dateFmt = new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "short", year: "numeric" });
  const when = (s?: string) => (s ? dateFmt.format(new Date(s)) : "");
  const innerName = (f: VersionFile) => f.inner?.split("/").pop() ?? "";
  const archiveKind = (name: string) => name.match(/\.(zip|7z|rar|tar\.\w+)$/i)?.[0] ?? "arquivo";
</script>

{#if status !== "none"}
  <section class="stack-sm" aria-labelledby="versions-title">
    <div class="head">
      <h2 id="versions-title" class="section-title"><History size={20} aria-hidden="true" /> Versões</h2>
      {#if status === "ready"}
        <label class="toggle">
          <input type="checkbox" bind:checked={onlyMine} />
          <span>Só com build para {PLATFORM_NAME[plat] ?? plat}</span>
        </label>
      {/if}
    </div>
    <p class="muted small">
      O app instala a mais recente. Se uma atualização piorou no seu aparelho, baixe uma versão anterior aqui.
    </p>

    {#if status === "loading"}
      <div class="card skeleton" aria-hidden="true"></div>
    {:else if status === "offline"}
      <p class="muted">Não deu para carregar as versões agora. Tente de novo em alguns minutos.</p>
    {:else}
      {#if data?.stale}<p class="fine">O GitHub limitou as consultas: esta lista pode estar algumas horas atrasada.</p>{/if}
      {#if !list.length}
        <p class="muted">Nenhuma versão tem build para {PLATFORM_NAME[plat] ?? plat}. Desmarque o filtro para ver todas.</p>
      {:else}
        <ol class="versions">
          {#each list.slice(0, shown) as v (v.repo + v.tag)}
            {@const f = v.platforms[plat]}
            <li class="v">
              <div class="v-head">
                <p class="tag-line">
                  <strong class="tagname">{v.tag}</strong>
                  {#if v.latest}<span class="badge badge-success" title="A versão que o app instala">Mais recente</span>{/if}
                  {#if v.prerelease}<span class="badge badge-warn">Pré-lançamento</span>{/if}
                </p>
                <p class="meta">
                  {#if v.publishedAt}<time datetime={v.publishedAt}>{when(v.publishedAt)}</time>{/if}
                  {#if v.name && v.name !== v.tag}<span class="faint"> · {v.name}</span>{/if}
                  {#if (data?.versions ?? []).some((x) => x.repo !== v.repo)}<span class="faint"> · {v.repo}</span>{/if}
                </p>
              </div>
              <div class="v-acts">
                {#if f}
                  <a class="btn btn-sm" href={f.url} rel="noopener nofollow" download>
                    <Download size={16} aria-hidden="true" /> {PLATFORM_NAME[plat]}{#if f.size}<span class="size"> · {formatBytes(f.size)}</span>{/if}
                  </a>
                {/if}
                <a class="btn btn-sm btn-quiet" href={v.page} target="_blank" rel="noopener">
                  Notas <ExternalLink size={14} aria-hidden="true" />
                </a>
              </div>
              {#if f?.inner}
                <p class="inner fine">
                  <PackageOpen size={14} aria-hidden="true" />
                  O {plat === "android" ? "APK" : "programa"} vem dentro do {archiveKind(f.name)}: <code>{innerName(f)}</code>. O app MemoryCard extrai e instala sozinho.
                </p>
              {/if}
              {#if v.files.length > 1}
                <details class="files">
                  <summary>Todos os arquivos ({v.files.length})</summary>
                  <ul>
                    {#each v.files as file (file.url)}
                      <li>
                        <a href={file.url} rel="noopener nofollow">{file.name}</a>
                        <span class="faint">
                          {#if file.platform}{PLATFORM_NAME[file.platform as SupportedPlatform] ?? file.platform}{/if}{#if file.size}{file.platform ? " · " : ""}{formatBytes(file.size)}{/if}
                        </span>
                      </li>
                    {/each}
                  </ul>
                </details>
              {/if}
            </li>
          {/each}
        </ol>
        {#if list.length > shown}
          <button type="button" class="btn btn-sm btn-quiet more" onclick={() => (shown += 10)}>Ver mais {Math.min(10, list.length - shown)} versões</button>
        {/if}
      {/if}
      {#if onlyMine && hiddenForPlatform > 0 && list.length}
        <p class="fine">{hiddenForPlatform} {hiddenForPlatform === 1 ? "versão sem build" : "versões sem build"} para {PLATFORM_NAME[plat]} escondida{hiddenForPlatform === 1 ? "" : "s"}.</p>
      {/if}
    {/if}
  </section>
{/if}

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s-2) var(--s-4);
  }
  .section-title {
    display: flex;
    align-items: center;
    gap: var(--s-2);
  }
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: var(--s-2);
    min-height: 44px;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    cursor: pointer;
  }
  .toggle input {
    width: 18px;
    height: 18px;
    accent-color: var(--action);
  }
  .versions {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .v {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--s-2) var(--s-3);
    padding: var(--s-3) var(--s-4);
  }
  .v + .v {
    border-top: 1px solid var(--rule);
  }
  .v-head {
    min-width: 0;
  }
  .tag-line {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2);
  }
  .tagname {
    font-family: var(--mono, ui-monospace, monospace);
    font-size: 15px;
    overflow-wrap: anywhere;
  }
  .meta {
    margin: 2px 0 0;
    font-size: var(--fs-sm);
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .v-acts {
    display: flex;
    flex-wrap: wrap;
    align-items: start;
    justify-content: end;
    gap: var(--s-2);
  }
  .v-acts .btn {
    min-height: 44px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .size {
    color: var(--muted);
    font-weight: 400;
  }
  .inner,
  .files {
    grid-column: 1 / -1;
    margin: 0;
  }
  .inner {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .inner code {
    overflow-wrap: anywhere;
  }
  .files summary {
    cursor: pointer;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    min-height: 32px;
    display: flex;
    align-items: center;
  }
  .files summary:focus-visible {
    outline: 2px solid var(--action);
    outline-offset: 2px;
    border-radius: var(--r-sm);
  }
  .files ul {
    list-style: none;
    margin: var(--s-2) 0 0;
    padding: 0;
    display: grid;
    gap: 6px;
    font-size: var(--fs-sm);
  }
  .files li {
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--s-2);
    overflow-wrap: anywhere;
  }
  .faint {
    color: var(--muted);
  }
  .more {
    justify-self: start;
    min-height: 44px;
  }
  .skeleton {
    height: 120px;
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
  @media (max-width: 560px) {
    .v {
      grid-template-columns: 1fr;
    }
    .v-acts {
      justify-content: start;
    }
  }
</style>
