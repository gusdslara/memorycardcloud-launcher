<script lang="ts">
  /**
   * Superadmin: robô caçador de ports (go-backend/handlers/port_hunter.go).
   * Roda no servidor: busca no GitHub por jogo, assunto/gênero, console e plataforma (ou buscas prontas
   * como "Xbox 360 → Android"), confere a release de cada repositório e guarda só os que têm binário de
   * verdade (.apk, .ipa, .exe…) e ainda não estão no catálogo. Aqui você dispara, acompanha o progresso,
   * e manda cada achado para os ports da comunidade (publicar na hora ou deixar em análise) ou descarta.
   */
  import { onDestroy, onMount } from "svelte";
  import { api } from "../session";
  import { huntKick } from "../admin-hunt";
  import ManualPortForm from "./ManualPortForm.svelte";
  import AdminSection from "./AdminSection.svelte";

  interface Preset {
    id: string;
    label: string;
    platform?: string;
    queries: string[];
  }
  interface HuntStatus {
    running: boolean;
    trigger?: string;
    game?: string;
    requestId?: number;
    peeked?: number;
    phase?: string;
    current?: string;
    done: number;
    total: number;
    startedAt?: string;
    finishedAt?: string;
    queries?: string[];
    requests: number;
    reposSeen: number;
    inCatalog: number;
    known: number;
    notPort: number;
    noRelease: number;
    found: number;
    errors: number;
    error?: string;
    log?: string[];
  }
  interface StatusResponse {
    status: HuntStatus;
    presets: Preset[];
    consoles: string[];
    counts: Record<string, number>;
    token: boolean;
    schedule: boolean;
  }
  interface Asset {
    name: string;
    url: string;
    size?: number;
    pattern?: string;
    inner?: string;
  }
  interface Candidate {
    id: number;
    repo: string;
    url: string;
    game: string;
    console: string;
    portType: string;
    description: string;
    stars: number;
    pushedAt?: string;
    platforms: string;
    assets: Record<string, Asset>;
    releaseTag: string;
    releaseAt?: string;
    query: string;
    status: "new" | "sent" | "dismissed";
    submissionId?: number;
    createdAt: string;
  }

  const PLATFORMS = [
    { id: "", label: "Qualquer" },
    { id: "android", label: "Android (APK)" },
    { id: "ios", label: "iOS (IPA)" },
    { id: "windows", label: "Windows" },
    { id: "linux", label: "Linux" },
    { id: "macos", label: "macOS" },
  ];
  const PLATFORM_NAME: Record<string, string> = { android: "Android", ios: "iOS", windows: "Windows", linux: "Linux", macos: "macOS" };
  const TYPES = [
    { id: "recomp", label: "Recompilação" },
    { id: "decomp", label: "Decompilação" },
    { id: "source_port", label: "Source port" },
    { id: "remake", label: "Remake" },
    { id: "compat_layer", label: "Camada de compatibilidade" },
  ];
  const FILTERS = [
    { id: "new", label: "Novos" },
    { id: "sent", label: "Enviados" },
    { id: "dismissed", label: "Descartados" },
  ] as const;

  let info = $state<StatusResponse | null>(null);
  let loadError = $state("");
  let msg = $state<{ kind: "ok" | "warn"; text: string } | null>(null);

  // formulário da busca
  let mode = $state<"search" | "manual">("search");
  let game = $state("");
  let subject = $state("");
  let consoleName = $state("");
  let platform = $state("");
  let rawQuery = $state("");
  let picked = $state<Record<string, boolean>>({});
  let anyRelease = $state(false);
  let starting = $state(false);

  // candidatos
  let filter = $state<(typeof FILTERS)[number]["id"]>("new");
  let listPlatform = $state("");
  let search = $state("");
  let items = $state<Candidate[]>([]);
  let total = $state(0);
  let page = $state(1);
  let listStatus = $state<"loading" | "ready" | "error">("loading");
  let busy = $state<number | null>(null);
  let edit = $state<Record<number, { game: string; console: string; portType: string }>>({});
  let rowError = $state<Record<number, string>>({});

  let timer: ReturnType<typeof setTimeout> | undefined;
  let alive = true;
  let wasRunning = false;

  onMount(async () => {
    await refresh();
    loadList();
  });
  // "Caçar agora" num pedido de jogo: mostra o progresso já, sem esperar o próximo ciclo
  let kicks = 0;
  const unkick = huntKick.subscribe(() => {
    if (kicks++ > 0) {
      wasRunning = true;
      refresh();
    }
  });
  onDestroy(unkick);
  onDestroy(() => {
    alive = false;
    clearTimeout(timer);
  });

  async function refresh() {
    clearTimeout(timer);
    try {
      info = await api<StatusResponse>("/admin/hunt/status");
      loadError = "";
      if (wasRunning && !info.status.running) loadList(); // terminou: mostra o que achou
      wasRunning = info.status.running;
    } catch (e) {
      loadError = (e as Error).message;
    }
    if (alive) timer = setTimeout(refresh, info?.status.running ? 2000 : 20000);
  }

  async function run(body: Record<string, unknown>) {
    starting = true;
    msg = null;
    try {
      await api("/admin/hunt/run", { method: "POST", body: JSON.stringify(body) });
      wasRunning = true;
      await refresh();
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    } finally {
      starting = false;
    }
  }

  function runForm() {
    const presets = Object.keys(picked).filter((k) => picked[k]);
    return run({ game, subject, console: consoleName, platform, query: rawQuery, presets, anyRelease });
  }

  async function stop() {
    try {
      await api("/admin/hunt/stop", { method: "POST" });
      await refresh();
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    }
  }

  async function loadList() {
    listStatus = "loading";
    try {
      const qs = new URLSearchParams({ status: filter, page: String(page), size: "50" });
      if (listPlatform) qs.set("platform", listPlatform);
      if (search.trim()) qs.set("q", search.trim());
      const r = await api<{ items: Candidate[]; total: number }>(`/admin/hunt/candidates?${qs}`);
      items = r.items ?? [];
      total = r.total ?? 0;
      listStatus = "ready";
    } catch (e) {
      loadError = (e as Error).message;
      listStatus = "error";
    }
  }

  function setFilter(f: typeof filter) {
    filter = f;
    page = 1;
    loadList();
  }

  const draftOf = (c: Candidate) => edit[c.id] ?? { game: c.game, console: c.console, portType: c.portType };
  function setDraft(c: Candidate, patch: Partial<{ game: string; console: string; portType: string }>) {
    edit = { ...edit, [c.id]: { ...draftOf(c), ...patch } };
  }

  async function act(c: Candidate, path: string, body: unknown, okText: string) {
    busy = c.id;
    rowError = { ...rowError, [c.id]: "" };
    try {
      await api(`/admin/hunt/candidates/${c.id}/${path}`, { method: "POST", body: body ? JSON.stringify(body) : undefined });
      msg = { kind: "ok", text: okText };
      items = items.filter((x) => x.id !== c.id);
      total = Math.max(0, total - 1);
      refresh();
    } catch (e) {
      rowError = { ...rowError, [c.id]: (e as Error).message };
    } finally {
      busy = null;
    }
  }

  const send = (c: Candidate, approve: boolean) =>
    act(c, "send", { ...draftOf(c), approve }, approve ? `${draftOf(c).game} publicado nos ports da comunidade.` : `${draftOf(c).game} enviado para "Ports enviados" (em análise).`);
  const dismiss = (c: Candidate) => act(c, "dismiss", null, `${c.repo} descartado: o robô não traz de volta.`);
  const restore = (c: Candidate) => act(c, "restore", null, `${c.repo} voltou para os novos.`);

  async function dismissAll() {
    if (!items.length) return;
    try {
      const r = await api<{ dismissed: number }>("/admin/hunt/candidates/dismiss", { method: "POST", body: JSON.stringify({ ids: items.map((c) => c.id) }) });
      msg = { kind: "ok", text: `${r.dismissed} candidatos descartados.` };
      await loadList();
      refresh();
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    }
  }

  const when = (s?: string | null) => (s ? new Date(s).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" }) : "");
  const day = (s?: string | null) => (s ? new Date(s).toLocaleDateString("pt-BR") : "—");
  const mb = (n?: number) => (n ? `${(n / 1048576).toFixed(n > 104857600 ? 0 : 1)} MB` : "");
  const st = $derived(info?.status);
  const pct = $derived(st && st.total > 0 ? Math.round((st.done / st.total) * 100) : 0);
  const phaseLabel = $derived(st?.phase === "publish" ? "Validando e publicando ports" : st?.phase === "search" ? "Buscando no GitHub" : st?.phase === "releases" ? "Conferindo releases" : "Parado");
  const pages = $derived(Math.max(1, Math.ceil(total / 50)));
</script>

<div class="stack">
  {#if msg}<p class="notice {msg.kind === 'ok' ? 'notice-success' : 'notice-warn'}" role="status">{msg.text}</p>{/if}
  {#if loadError}<p class="notice notice-danger" role="alert">Robô caçador: {loadError}</p>{/if}

  <section class="card card-lg stack-sm" aria-labelledby="hunt-h">
    <div class="head">
      <div>
        <h2 class="section-title" id="hunt-h">Robô caçador de ports</h2>
        <p class="muted small">
          Procura no GitHub ports e recomps com release de verdade (APK, IPA, EXE…) que ainda não estão no catálogo. Roda neste servidor.
        </p>
      </div>
      <div class="badges">
        {#if st?.running}<span class="badge badge-warn">Rodando</span>{:else}<span class="badge">Parado</span>{/if}
        {#if info}
          <span class="badge {info.token ? 'badge-success' : 'badge-warn'}" title={info.token ? "GITHUB_TOKEN definido: 30 buscas/min" : "Sem GITHUB_TOKEN: 10 buscas/min, mais lento"}>
            {info.token ? "Com token" : "Sem token"}
          </span>
          <span class="badge" title="Buscas prontas rodam sozinhas (PORT_HUNT / PORT_HUNT_INTERVAL)">{info.schedule ? "Automático: ligado" : "Automático: desligado"}</span>
        {/if}
      </div>
    </div>

    {#if st && (st.running || st.startedAt)}
      <div class="progress" aria-live="polite">
        <div class="bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={pct} aria-label="Progresso da busca">
          <span style:width="{st.running ? pct : 100}%"></span>
        </div>
        <p class="small">
          {#if st.running}
            <strong>{phaseLabel}</strong> {st.done}/{st.total}{st.current ? ` · ${st.current}` : ""}
            {#if st.game}<br /><span class="muted">{st.trigger === "pedido" ? "Pedido de jogador" : "Jogo"}: <strong>{st.game}</strong></span>{/if}
          {:else}
            <strong>{st.error ? `Terminou com erro: ${st.error}` : "Terminou"}</strong> · {when(st.finishedAt)}{st.trigger === "schedule" ? " · automático" : st.trigger === "pedido" ? ` · pedido: ${st.game ?? ""}` : ""}
          {/if}
        </p>
        <dl class="stats">
          <div><dt>Novos</dt><dd class="hi">{st.found}</dd></div>
          <div><dt>Repositórios vistos</dt><dd>{st.reposSeen}</dd></div>
          <div><dt>Já no catálogo</dt><dd>{st.inCatalog}</dd></div>
          <div><dt>Já eram candidatos</dt><dd>{st.known}</dd></div>
          <div><dt>Sem binário</dt><dd>{st.noRelease}</dd></div>
          <div><dt>Não são ports</dt><dd>{st.notPort}</dd></div>
          <div><dt>Zips abertos</dt><dd title="Arquivos .zip cujo conteúdo foi listado para achar APK/EXE dentro">{st.peeked ?? 0}</dd></div>
          <div><dt>Requisições</dt><dd>{st.requests}</dd></div>
          <div><dt>Erros</dt><dd>{st.errors}</dd></div>
        </dl>
        {#if st.log?.length}
          <details class="log">
            <summary>Registro ({st.log.length} linhas)</summary>
            <pre>{st.log.slice(-80).join("\n")}</pre>
          </details>
        {/if}
      </div>
    {/if}

    <div class="actions" aria-label="Cadastro de ports">
      <button class="btn" class:btn-primary={mode === "search"} aria-pressed={mode === "search"} onclick={() => mode = "search"}>Buscar projetos</button>
      <button class="btn" class:btn-primary={mode === "manual"} aria-pressed={mode === "manual"} onclick={() => mode = "manual"}>Adicionar manualmente</button>
    </div>
    {#if mode === "manual"}
      <ManualPortForm consoles={info?.consoles ?? []} />
    {:else}
    <form class="form" onsubmit={(e) => { e.preventDefault(); runForm(); }}>
      <div class="grid">
        <label class="field"><span>Jogo</span><input type="text" bind:value={game} maxlength="120" placeholder="Ex.: Dark Souls 2" /></label>
        <label class="field"><span>Assunto ou gênero</span><input type="text" bind:value={subject} maxlength="120" placeholder="Ex.: corrida, dragon ball, source engine" /></label>
        <label class="field">
          <span>Console de origem</span>
          <select bind:value={consoleName}>
            <option value="">Qualquer</option>
            {#each info?.consoles ?? [] as c (c)}<option value={c}>{c}</option>{/each}
          </select>
        </label>
        <label class="field">
          <span>Roda em</span>
          <select bind:value={platform}>
            {#each PLATFORMS as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
          </select>
        </label>
      </div>
      <details class="adv"><summary>Buscas por plataforma</summary><fieldset class="presets">
        <legend>Buscas prontas</legend>
        {#each info?.presets ?? [] as p (p.id)}
          <label class="check" title={p.queries.join(" · ")}><input type="checkbox" bind:checked={picked[p.id]} /> {p.label}</label>
        {/each}
      </fieldset></details>
      <details class="adv">
        <summary>Avançado</summary>
        <label class="field"><span>Busca do GitHub (usada como está)</span><input type="text" bind:value={rawQuery} maxlength="200" placeholder="Ex.: topic:rexglue android in:readme" /></label>
        <label class="check"><input type="checkbox" bind:checked={anyRelease} /> Guardar também repositórios sem binário na release</label>
      </details>
      <div class="actions">
        {#if st?.running}
          <button type="button" class="btn btn-danger-quiet btn-sm" onclick={stop}>Parar</button>
        {:else}
          <button type="submit" class="btn btn-primary btn-sm" disabled={starting}>{starting ? "Começando…" : "Buscar agora"}</button>
          <button type="button" class="btn btn-quiet btn-sm" disabled={starting} onclick={() => run({ presets: (info?.presets ?? []).map((p) => p.id), recentDays: 45 })}>
            Rodar todas as buscas prontas
          </button>
        {/if}
      </div>
    </form>
    {/if}
  </section>

  <div class="toolbar">
    <div class="segmented" role="tablist" aria-label="Filtrar candidatos">
      {#each FILTERS as f (f.id)}
        <button class="chip" role="tab" aria-selected={filter === f.id} onclick={() => setFilter(f.id)}>
          {f.label} <span class="n">{info?.counts?.[f.id] ?? 0}</span>
        </button>
      {/each}
    </div>
    <div class="tools">
      <select aria-label="Plataforma" bind:value={listPlatform} onchange={() => { page = 1; loadList(); }}>
        <option value="">Todas as plataformas</option>
        {#each PLATFORMS.slice(1) as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
      </select>
      <input type="search" aria-label="Filtrar por nome" placeholder="Filtrar…" bind:value={search} onkeydown={(e) => e.key === "Enter" && ((page = 1), loadList())} />
      <button class="btn btn-quiet btn-sm" onclick={loadList} disabled={listStatus === "loading"}>{listStatus === "loading" ? "Carregando…" : "Atualizar"}</button>
    </div>
  </div>

  {#if listStatus === "ready" && !items.length}
    <div class="card card-lg empty">
      <p class="empty-title">{filter === "new" ? "Nenhum candidato novo" : "Nada aqui"}</p>
      <p class="muted small">Rode uma busca acima. O que o robô achar com release baixável e fora do catálogo aparece aqui.</p>
    </div>
  {:else}
    <div class="stack-sm">
      {#each items as c (c.id)}
        {@const d = draftOf(c)}
        <AdminSection variant="item" title={c.game || c.repo} summary={`${c.repo} · ★ ${c.stars} · ${c.console}`} lazy>
          {#snippet badges()}
            {#each c.platforms.split(",").filter(Boolean) as p (p)}<span class="badge {p === 'android' || p === 'ios' ? 'badge-success' : ''}">{PLATFORM_NAME[p] ?? p}</span>{/each}
            {#if !c.platforms}<span class="badge badge-warn">Sem binário</span>{/if}
          {/snippet}

          <p class="desc">{c.description || "Sem descrição."}</p>
          <dl class="details">
            <div class="wide"><dt>GitHub</dt><dd><a href={c.url} target="_blank" rel="noopener noreferrer">github.com/{c.repo} ↗</a></dd></div>
            <div><dt>Release</dt><dd>{c.releaseTag || "—"}{c.releaseAt ? ` · ${day(c.releaseAt)}` : ""}</dd></div>
            <div><dt>Último push</dt><dd>{day(c.pushedAt)}</dd></div>
            <div><dt>Achado por</dt><dd><code>{c.query}</code></dd></div>
            {#if Object.keys(c.assets ?? {}).length}
              <div class="wide">
                <dt>Arquivos</dt>
                <dd class="list">
                  {#each Object.entries(c.assets) as [os, a] (os)}
                    <span><strong>{PLATFORM_NAME[os] ?? os}:</strong> <a href={a.url} target="_blank" rel="noopener noreferrer nofollow">{a.name}</a> {mb(a.size)}{#if a.inner} <span class="badge badge-success" title="O robô olhou dentro do zip">dentro: {a.inner.split("/").pop()}</span>{/if} <code title="Padrão usado para achar o arquivo nas próximas releases">{a.pattern}</code></span>
                  {/each}
                </dd>
              </div>
            {/if}
          </dl>

          {#if c.status === "new"}
            <div class="grid">
              <label class="field"><span>Nome do jogo</span><input type="text" maxlength="160" value={d.game} oninput={(e) => setDraft(c, { game: e.currentTarget.value })} /></label>
              <label class="field">
                <span>Console de origem</span>
                <select value={d.console} onchange={(e) => setDraft(c, { console: e.currentTarget.value })}>
                  {#each info?.consoles ?? [] as k (k)}<option value={k}>{k}</option>{/each}
                </select>
              </label>
              <label class="field">
                <span>Tipo</span>
                <select value={d.portType} onchange={(e) => setDraft(c, { portType: e.currentTarget.value })}>
                  {#each TYPES as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
                </select>
              </label>
            </div>
          {/if}

          {#if rowError[c.id]}<p class="notice notice-danger" role="alert">{rowError[c.id]}</p>{/if}

          <div class="actions">
            {#if c.status === "new"}
              <button class="btn btn-primary btn-sm" disabled={busy === c.id} onclick={() => send(c, true)}>{busy === c.id ? "Enviando…" : "Publicar agora"}</button>
              <button class="btn btn-quiet btn-sm" disabled={busy === c.id} onclick={() => send(c, false)}>Mandar para análise</button>
              <button class="btn btn-danger-quiet btn-sm" disabled={busy === c.id} onclick={() => dismiss(c)}>Descartar</button>
            {:else if c.status === "dismissed"}
              <button class="btn btn-quiet btn-sm" disabled={busy === c.id} onclick={() => restore(c)}>Voltar para novos</button>
            {:else}
              <span class="muted small">Virou o envio #{c.submissionId}: veja em "Ports enviados".</span>
            {/if}
          </div>
        </AdminSection>
      {/each}
    </div>
    <div class="pager">
      {#if pages > 1}
        <button class="btn btn-quiet btn-sm" disabled={page <= 1} onclick={() => { page--; loadList(); }}>Anterior</button>
        <span class="small muted">Página {page} de {pages} · {total} candidatos</span>
        <button class="btn btn-quiet btn-sm" disabled={page >= pages} onclick={() => { page++; loadList(); }}>Próxima</button>
      {/if}
      {#if filter === "new" && items.length > 1}
        <button class="linkish" onclick={dismissAll}>Descartar os {items.length} desta página</button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: var(--s-3);
  }
  .badges {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: flex-start;
  }
  .progress {
    display: grid;
    gap: var(--s-2);
    padding: var(--s-3);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    background: var(--panel-2);
  }
  .bar {
    height: 8px;
    border-radius: 99px;
    background: var(--night);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--focus);
    transition: width 0.4s ease;
  }
  .stats {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: var(--s-2) var(--s-3);
    margin: 0;
  }
  .stats dd {
    font-size: 18px;
    font-variant-numeric: tabular-nums;
    font-family: var(--display);
  }
  .stats .hi {
    color: var(--success-ink, var(--ink));
  }
  .log pre {
    max-height: 260px;
    overflow: auto;
    margin: var(--s-2) 0 0;
    padding: var(--s-2);
    font: 12px/1.5 var(--mono);
    background: var(--night);
    border-radius: var(--r-sm);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  summary {
    cursor: pointer;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    min-height: 32px;
  }
  .form {
    display: grid;
    gap: var(--s-3);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 19rem), 1fr));
    gap: var(--s-3);
  }
  .field {
    display: grid;
    gap: 8px;
    font-size: 15px;
    color: var(--ink-2);
    min-width: 0;
  }
  input[type="text"],
  input[type="search"],
  select {
    width: 100%;
    min-height: 46px;
    padding: 8px 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
  }
  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-2) var(--s-4);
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
    min-height: 32px;
    font-size: 14px;
    cursor: pointer;
  }
  .adv {
    display: grid;
    gap: var(--s-2);
  }
  .adv[open] summary {
    margin-bottom: var(--s-2);
  }
  .actions,
  .tools,
  .pager {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2);
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s-3);
  }
  .tools select,
  .tools input {
    width: auto;
    max-width: 220px;
  }
  .toolbar .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 40px;
  }
  .n {
    font-size: 12px;
    opacity: 0.75;
    font-variant-numeric: tabular-nums;
  }
  .empty {
    display: grid;
    gap: var(--s-2);
    text-align: center;
    justify-items: center;
  }
  .empty-title {
    font-family: var(--display);
    font-weight: 600;
  }
  .desc {
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  .details {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s-3) var(--s-4);
    margin: 0;
  }
  .details > div {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .details .wide {
    grid-column: 1 / -1;
  }
  dt {
    font-size: 12px;
    color: var(--muted);
    font-weight: 500;
  }
  dd {
    margin: 0;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  dd a {
    color: var(--ink);
  }
  .list {
    display: grid;
    gap: 4px;
  }
  code {
    font-size: 12px;
  }
  .linkish {
    margin-left: auto;
    min-height: 38px;
    background: none;
    border: 0;
    padding: 0 4px;
    color: var(--warn-ink);
    text-decoration: underline;
    cursor: pointer;
    font: inherit;
  }
  @media (max-width: 700px) {
    .details {
      grid-template-columns: 1fr;
    }
    .tools select,
    .tools input {
      max-width: none;
      flex: 1 1 140px;
    }
  }
</style>
