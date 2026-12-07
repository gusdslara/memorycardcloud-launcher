<script lang="ts">
  /**
   * Superadmin: "Novidades" (go-backend/handlers/catalog_news.go).
   * Controla o robô caçador (ligado, intervalo, publicação automática com regras) e a lista de jogos
   * novos que o app mostra no modal "Novidades" e na notificação. Cada novidade pode ser escondida,
   * renomeada, ganhar uma capa ou sair da lista (o port continua no catálogo).
   */
  import { onMount } from "svelte";
  import { api } from "../session";
  import AdminSection from "./AdminSection.svelte";

  let { hunter = false }: {hunter?: boolean} = $props();
  interface Settings {
    enabled: boolean;
    intervalHours: number;
    autoPublish: boolean;
    autoMinStars: number;
    autoPlatforms: string[];
    newsEnabled: boolean;
    newsFromCatalog: boolean;
    updatedAt?: string;
  }
  interface News {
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
    hidden: boolean;
    platforms: string[];
    portSizes: Record<string, number>;
    createdAt: string;
  }
  interface ListResponse {
    items: News[];
    total: number;
    bySource: Record<string, number>;
    lastWeek: number;
  }

  const PLATFORMS = [
    { id: "android", label: "Android" },
    { id: "windows", label: "Windows" },
    { id: "linux", label: "Linux" },
    { id: "macos", label: "macOS" },
    { id: "ios", label: "iOS" },
  ];
  const PLATFORM_NAME: Record<string, string> = Object.fromEntries(PLATFORMS.map((p) => [p.id, p.label]));
  const SOURCE_LABEL: Record<string, string> = { hunter: "Robô caçador", submission: "Enviado por jogador", catalog: "Catálogo oficial" };
  const FILTERS = [
    { id: "0", label: "Publicadas" },
    { id: "1", label: "Escondidas" },
    { id: "", label: "Todas" },
  ] as const;

  let settings = $state<Settings | null>(null);
  let saved = $state<string>("");
  let saving = $state(false);
  let settingsError = $state("");

  let filter = $state<(typeof FILTERS)[number]["id"]>("0");
  let search = $state("");
  let page = $state(1);
  let list = $state<ListResponse | null>(null);
  let listStatus = $state<"loading" | "ready" | "error">("loading");
  let listError = $state("");
  let busy = $state<number | null>(null);
  let rowError = $state<Record<number, string>>({});
  let drafts = $state<Record<number, { name: string; coverUrl: string }>>({});

  onMount(() => {
    loadSettings();
    if (!hunter) loadList();
  });

  async function loadSettings() {
    try {
      settings = await api<Settings>("/admin/hunt/settings");
      saved = JSON.stringify(settings);
      settingsError = "";
    } catch (e) {
      settingsError = (e as Error).message;
    }
  }

  const dirty = $derived(settings !== null && JSON.stringify(settings) !== saved);

  async function saveSettings() {
    if (!settings) return;
    saving = true;
    settingsError = "";
    try {
      settings = await api<Settings>("/admin/hunt/settings", { method: "PUT", body: JSON.stringify(settings) });
      saved = JSON.stringify(settings);
    } catch (e) {
      settingsError = (e as Error).message;
    } finally {
      saving = false;
    }
  }

  function togglePlatform(id: string, on: boolean) {
    if (!settings) return;
    const set = new Set(settings.autoPlatforms);
    if (on) set.add(id);
    else set.delete(id);
    settings.autoPlatforms = PLATFORMS.map((p) => p.id).filter((p) => set.has(p));
  }

  async function loadList() {
    listStatus = "loading";
    try {
      const qs = new URLSearchParams({ page: String(page), size: "40" });
      if (filter) qs.set("hidden", filter);
      if (search.trim()) qs.set("q", search.trim());
      list = await api<ListResponse>(`/admin/news?${qs}`);
      listStatus = "ready";
    } catch (e) {
      listError = (e as Error).message;
      listStatus = "error";
    }
  }

  function setFilter(f: (typeof FILTERS)[number]["id"]) {
    filter = f;
    page = 1;
    loadList();
  }

  function draftOf(n: News) {
    return drafts[n.id] ?? { name: n.name, coverUrl: n.coverUrl };
  }

  async function patch(n: News, body: Record<string, unknown>) {
    busy = n.id;
    rowError[n.id] = "";
    try {
      const r = await api<News>(`/admin/news/${n.id}`, { method: "PATCH", body: JSON.stringify(body) });
      if (list) list.items = list.items.map((x) => (x.id === n.id ? r : x));
      delete drafts[n.id];
    } catch (e) {
      rowError[n.id] = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  async function remove(n: News) {
    if (!confirm(`Tirar "${n.name}" das novidades? O port continua no catálogo.`)) return;
    busy = n.id;
    try {
      await api(`/admin/news/${n.id}`, { method: "DELETE" });
      if (list) {
        list.items = list.items.filter((x) => x.id !== n.id);
        list.total--;
      }
    } catch (e) {
      rowError[n.id] = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  function mb(bytes?: number) {
    if (!bytes) return "";
    return bytes >= 1e9 ? `${(bytes / 1e9).toFixed(1).replace(".", ",")} GB` : `${Math.max(1, Math.round(bytes / 1e6))} MB`;
  }
  function day(iso?: string) {
    return iso ? new Date(iso).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" }) : "—";
  }
</script>

<div class="stack">
  <AdminSection
    title={hunter ? "Agenda e publicação automática" : "Notificações do app"}
    summary={hunter && settings ? `${settings.enabled ? `A cada ${settings.intervalHours} h` : "Desligado"} · ${settings.autoPublish ? `publica sozinho (★ ${settings.autoMinStars}+)` : "publicação manual"}` : hunter ? "Carregando…" : "Visibilidade das novidades para os jogadores"}
    open
  >
    {#snippet badges()}
      {#if hunter && settings}
        <span class="badge {settings.enabled ? 'badge-success' : ''}">{settings.enabled ? "Agenda ligada" : "Agenda desligada"}</span>
        {#if settings.autoPublish}<span class="badge badge-warn">Publica sozinho</span>{/if}
      {/if}
    {/snippet}

    {#if settingsError}<p class="notice notice-warn" role="alert">{settingsError}</p>{/if}
    {#if settings}
      <form class="form" onsubmit={(e) => { e.preventDefault(); saveSettings(); }}>
        {#if hunter}<div class="grid">
          <label class="check"><input type="checkbox" bind:checked={settings.enabled} /> Buscas prontas rodam sozinhas</label>
          <label class="field">
            <span>Intervalo (horas)</span>
            <input type="number" min="1" max="168" bind:value={settings.intervalHours} disabled={!settings.enabled} />
          </label>
        </div>

        <fieldset class="box">
          <legend>Publicação automática</legend>
          <label class="check"><input type="checkbox" bind:checked={settings.autoPublish} /> Publicar o que a busca agendada achar, sem esperar análise</label>
          <p class="muted small">
            Só entra quem passa nas regras abaixo e não conflita com o catálogo. O resto continua em "Caçador de ports" para você decidir.
          </p>
          <div class="grid" class:off={!settings.autoPublish}>
            <label class="field">
              <span>Mínimo de estrelas no GitHub</span>
              <input type="number" min="0" max="10000" bind:value={settings.autoMinStars} disabled={!settings.autoPublish} />
            </label>
            <div class="field">
              <span>Com binário para (vazio = qualquer)</span>
              <div class="cluster">
                {#each PLATFORMS as p (p.id)}
                  <label class="check">
                    <input type="checkbox" disabled={!settings.autoPublish} checked={settings.autoPlatforms.includes(p.id)} onchange={(e) => togglePlatform(p.id, e.currentTarget.checked)} />
                    {p.label}
                  </label>
                {/each}
              </div>
            </div>
          </div>
        </fieldset>

        {:else}<fieldset class="box">
          <legend>Novidades no app</legend>
          <label class="check"><input type="checkbox" bind:checked={settings.newsEnabled} /> Novos ports aparecem e notificam na hora</label>
          <p class="muted small">Desligado, eles entram escondidos na lista abaixo e só saem quando você mostrar.</p>
          <label class="check"><input type="checkbox" bind:checked={settings.newsFromCatalog} /> Anunciar também os ports que um deploy adicionou ao catálogo oficial</label>
        </fieldset>

        {/if}<div class="actions">
          <button type="submit" class="btn btn-primary btn-sm" disabled={!dirty || saving}>{saving ? "Salvando…" : "Salvar"}</button>
          {#if dirty}<button type="button" class="btn btn-quiet btn-sm" onclick={() => (settings = JSON.parse(saved))}>Desfazer</button>{/if}
          {#if settings.updatedAt && !dirty}<span class="muted small">Salvo em {day(settings.updatedAt)}</span>{/if}
        </div>
      </form>
    {/if}
  </AdminSection>

  {#if !hunter}<section class="stack-sm" aria-labelledby="news-title">
    <div class="toolbar">
      <div>
        <h2 id="news-title" class="h3">Novidades</h2>
        {#if list}
          <p class="muted small">
            {list.lastWeek} nos últimos 7 dias ·
            {#each Object.entries(list.bySource) as [s, n], i (s)}{i ? " · " : ""}{SOURCE_LABEL[s] ?? s}: {n}{/each}
          </p>
        {/if}
      </div>
      <div class="tools">
        <div class="segmented" role="tablist" aria-label="Filtrar novidades">
          {#each FILTERS as f (f.id)}
            <button class="chip" role="tab" aria-selected={filter === f.id} onclick={() => setFilter(f.id)}>{f.label}</button>
          {/each}
        </div>
        <input type="search" aria-label="Filtrar por nome" placeholder="Filtrar…" bind:value={search} onkeydown={(e) => e.key === "Enter" && ((page = 1), loadList())} />
        <button class="btn btn-quiet btn-sm" onclick={loadList} disabled={listStatus === "loading"}>{listStatus === "loading" ? "Carregando…" : "Atualizar"}</button>
      </div>
    </div>

    {#if listStatus === "error"}
      <p class="notice notice-warn" role="alert">{listError}</p>
    {:else if listStatus === "ready" && !list?.items.length}
      <div class="card card-lg empty">
        <p class="empty-title">Nenhuma novidade aqui</p>
        <p class="muted small">Ports publicados pelo robô, aprovados em "Ports enviados" ou novos no catálogo oficial aparecem aqui.</p>
      </div>
    {:else if list}
      <div class="stack-sm">
        {#each list.items as n (n.id)}
          {@const d = draftOf(n)}
          <AdminSection variant="item" title={n.name} summary={`${n.console || "—"} · ${SOURCE_LABEL[n.source] ?? n.source} · ${day(n.createdAt)}`} lazy>
            {#snippet lead()}
              {#if n.coverUrl}<img class="thumb" src={n.coverUrl} alt="" loading="lazy" />{:else}<span class="thumb thumb-empty" aria-hidden="true"></span>{/if}
            {/snippet}
            {#snippet badges()}
              {#if n.hidden}<span class="badge badge-warn">Escondida</span>{/if}
              {#each n.platforms as p (p)}<span class="badge">{PLATFORM_NAME[p] ?? p} {mb(n.portSizes[p])}</span>{/each}
            {/snippet}

            <dl class="details">
              <div><dt>Jogo</dt><dd>{n.game || "—"}</dd></div>
              <div><dt>Id do port</dt><dd><code>{n.portId}</code></dd></div>
              {#if n.repo}<div><dt>GitHub</dt><dd><a href="https://github.com/{n.repo}" target="_blank" rel="noopener noreferrer">{n.repo} ↗</a>{n.stars ? ` · ★ ${n.stars}` : ""}</dd></div>{/if}
            </dl>
            <div class="grid">
              <label class="field"><span>Nome mostrado</span><input type="text" maxlength="160" value={d.name} oninput={(e) => (drafts[n.id] = { ...d, name: e.currentTarget.value })} /></label>
              <label class="field"><span>Capa (https://…)</span><input type="text" maxlength="500" value={d.coverUrl} placeholder="Vazio: o app usa a capa do catálogo" oninput={(e) => (drafts[n.id] = { ...d, coverUrl: e.currentTarget.value })} /></label>
            </div>
            {#if rowError[n.id]}<p class="notice notice-warn" role="alert">{rowError[n.id]}</p>{/if}
            <div class="actions">
              {#if drafts[n.id]}
                <button class="btn btn-primary btn-sm" disabled={busy === n.id} onclick={() => patch(n, { name: d.name, coverUrl: d.coverUrl })}>Salvar</button>
              {/if}
              <button class="btn btn-quiet btn-sm" disabled={busy === n.id} onclick={() => patch(n, { hidden: !n.hidden })}>{n.hidden ? "Mostrar no app" : "Esconder"}</button>
              <button class="btn btn-danger-quiet btn-sm" disabled={busy === n.id} onclick={() => remove(n)}>Tirar das novidades</button>
            </div>
          </AdminSection>
        {/each}
      </div>
      {#if list.total > 40}
        <div class="actions">
          <button class="btn btn-quiet btn-sm" disabled={page <= 1} onclick={() => (page--, loadList())}>Anterior</button>
          <span class="muted small">Página {page} de {Math.ceil(list.total / 40)}</span>
          <button class="btn btn-quiet btn-sm" disabled={page * 40 >= list.total} onclick={() => (page++, loadList())}>Próxima</button>
        </div>
      {/if}
    {/if}
  </section>{/if}
</div>

<style>
  .form {
    display: grid;
    gap: var(--s-3);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: var(--s-3);
    align-items: end;
  }
  .grid.off {
    opacity: 0.55;
  }
  .field {
    display: grid;
    gap: 4px;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    min-width: 0;
  }
  input[type="text"],
  input[type="search"],
  input[type="number"] {
    width: 100%;
    min-height: 40px;
    padding: 8px 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
  }
  .box {
    display: grid;
    gap: var(--s-2);
    margin: 0;
    padding: var(--s-3);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  legend {
    padding: 0 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    font-size: var(--fs-sm);
    cursor: pointer;
  }
  .check input {
    width: 18px;
    height: 18px;
    accent-color: var(--focus);
  }
  .cluster {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s-3);
  }
  .actions,
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2);
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: flex-end;
    gap: var(--s-3);
  }
  .tools input {
    width: auto;
    min-width: 160px;
  }
  .h3 {
    margin: 0;
    font-size: 18px;
  }
  .empty {
    text-align: center;
  }
  .empty-title {
    font-weight: 600;
    margin: 0 0 4px;
  }
  .details {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: var(--s-2) var(--s-3);
    margin: 0 0 var(--s-3);
    font-size: var(--fs-sm);
  }
  .details dt {
    color: var(--muted);
    font-size: 12px;
  }
  .details dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .thumb {
    width: 36px;
    height: 48px;
    border-radius: 4px;
    object-fit: cover;
    background: var(--night);
    flex: none;
  }
  .thumb-empty {
    display: inline-block;
    border: 1px dashed var(--rule);
  }
</style>
