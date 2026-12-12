<script lang="ts">
  /**
   * Superadmin: revisão por IA das capas e da gameplay do catálogo.
   * O servidor (go-backend/internal/catalog/ai_review.go) mostra cada imagem a um modelo de visão
   * (OpenAI ou Gemini, escolhido aqui), troca capas erradas por outra fonte aprovada e só serve
   * screenshots conferidas. As chaves ficam no servidor: esta tela só vê se há chave e os 4 últimos caracteres.
   * API: /api/admin/scrape/ai* (go-backend/internal/catalog/ai_admin.go).
   */
  import { onMount, onDestroy } from "svelte";
  import { api } from "../session";
  import AdminSection from "./AdminSection.svelte";
  import Sparkles from "lucide-svelte/icons/sparkles";
  import Play from "lucide-svelte/icons/play";
  import Square from "lucide-svelte/icons/square";
  import RefreshCw from "lucide-svelte/icons/refresh-cw";
  import Check from "lucide-svelte/icons/check";
  import X from "lucide-svelte/icons/x";
  import Search from "lucide-svelte/icons/search";
  import KeyRound from "lucide-svelte/icons/key-round";
  import ImageOff from "lucide-svelte/icons/image-off";
  import Link from "lucide-svelte/icons/link";

  // ---------------------------------------------------------------- types (mirror ai_admin.go)
  interface KeyInfo { set: boolean; hint?: string; env?: boolean }
  interface Config {
    enabled: boolean;
    provider: "openai" | "gemini";
    openaiModel: string;
    geminiModel: string;
    autoReview: boolean;
    minConfidence: number;
    maxShots: number;
    maxCandidates: number;
    openaiKey: KeyInfo;
    geminiKey: KeyInfo;
    ready: boolean;
    updatedAt?: string;
  }
  interface Verdict {
    ok: boolean;
    kind?: string;
    sameGame: boolean;
    confidence: number;
    detected?: string;
    reason?: string;
    provider?: string;
    model?: string;
    manual?: boolean;
    at?: string;
  }
  interface RunStats {
    startedAt: string;
    finishedAt?: string;
    scope: string;
    trigger: string;
    provider: string;
    model: string;
    items: number;
    done: number;
    coversApproved: number;
    coversReplaced: number;
    coversFound: number;
    coversRejected: number;
    coversDoubtful: number;
    coversMissing: number;
    shotsApproved: number;
    shotsRejected: number;
    gamesNoShots: number;
    errors: number;
    requests: number;
    tokens: number;
    error?: string;
  }
  interface Overview {
    config: Config;
    progress: { running: boolean; current?: string[]; run: RunStats };
    usage: { requests: number; inputTokens: number; outputTokens: number; errors: number; lastError?: string; lastErrorAt?: string };
    runs: RunStats[] | null;
    counts: Record<string, number>;
    pending: Record<string, number>;
  }
  interface Candidate { source: string; url?: string; detail?: string; verdict?: Verdict; error?: string }
  interface Review {
    status: string;
    sourceUrl?: string;
    verdict?: Verdict;
    previous?: string;
    tried?: Candidate[];
    reviewedAt: string;
    error?: string;
  }
  interface ShotView { url: string; served?: string; source?: string; verdict?: Verdict }
  interface Row {
    id: string;
    name: string;
    projectName?: string;
    console?: string;
    alternativeOf?: string;
    cover: { status: string; url?: string; source?: string; sourceUrl?: string };
    coverVerdict?: Verdict;
    review?: Review;
    identity?: { isGame: boolean; title?: string; year?: number; platform?: string; confidence: number; note?: string };
    gameStatus?: string;
    shots: ShotView[];
    rejectedShots: ShotView[];
    rejectedCovers?: string[];
    busy?: boolean;
  }
  interface ItemsResp { total: number; page: number; size: number; filter: string; counts: Record<string, number>; items: Row[] }

  const FILTERS: { id: string; label: string }[] = [
    { id: "all", label: "Todos" },
    { id: "replaced", label: "Capa trocada" },
    { id: "rejected", label: "Com rejeições" },
    { id: "doubtful", label: "Em dúvida" },
    { id: "nocover", label: "Sem capa" },
    { id: "noshots", label: "Sem gameplay" },
    { id: "approved", label: "Capa aprovada" },
    { id: "pending", label: "Não revisados" },
    { id: "errors", label: "Erros" },
  ];
  const SCOPES: { id: string; label: string; hint: string }[] = [
    { id: "unreviewed", label: "Novos e alterados", hint: "nunca revisados ou com imagem nova desde a última revisão" },
    { id: "problems", label: "Problemas", hint: "sem capa aprovada, sem gameplay, em dúvida ou com erro" },
    { id: "all", label: "Tudo", hint: "revisa o catálogo inteiro (vereditos já dados vêm do cache, sem custo)" },
  ];
  const STATUS: Record<string, { label: string; tone: "" | "success" | "warn" | "danger" }> = {
    approved: { label: "capa aprovada", tone: "success" },
    replaced: { label: "capa trocada", tone: "success" },
    found: { label: "capa encontrada", tone: "success" },
    manual: { label: "decisão manual", tone: "success" },
    rejected: { label: "capa rejeitada", tone: "danger" },
    doubtful: { label: "em dúvida", tone: "warn" },
    missing: { label: "sem capa", tone: "warn" },
    error: { label: "erro", tone: "danger" },
  };

  // ---------------------------------------------------------------- state
  let ov = $state<Overview | null>(null);
  let loadError = $state("");
  let msg = $state<{ kind: "ok" | "warn"; text: string } | null>(null);
  let busy = $state("");

  // config form (keys are write-only: empty = keep)
  let fProvider = $state<"openai" | "gemini">("openai");
  let fOpenAIKey = $state("");
  let fGeminiKey = $state("");
  let fOpenAIModel = $state("");
  let fGeminiModel = $state("");
  let fEnabled = $state(false);
  let fAuto = $state(false);
  let fMinConf = $state(0.6);
  let fMaxShots = $state(4);
  let fMaxCand = $state(6);
  let models = $state<Record<string, string[]>>({});
  let formLoaded = false;

  let scope = $state("unreviewed");
  let limit = $state(0);

  let filter = $state("all");
  let query = $state("");
  let page = $state(1);
  let items = $state<ItemsResp | null>(null);
  let itemsLoading = $state(false);
  let open = $state<Record<string, Row>>({});
  let coverUrlInput = $state<Record<string, string>>({});

  const pct = (a: number, b: number) => (b > 0 ? Math.round((a / b) * 100) : 0);
  const fmtN = (n: number) => new Intl.NumberFormat("pt-BR").format(n ?? 0);
  const when = (s?: string) => (s ? new Date(s).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" }) : "—");
  const confPct = (v?: Verdict) => (v ? `${Math.round(v.confidence * 100)}%` : "");

  function fillForm(c: Config) {
    fProvider = c.provider;
    fOpenAIModel = c.openaiModel;
    fGeminiModel = c.geminiModel;
    fEnabled = c.enabled;
    fAuto = c.autoReview;
    fMinConf = c.minConfidence;
    fMaxShots = c.maxShots;
    fMaxCand = c.maxCandidates;
  }

  async function loadOverview() {
    try {
      ov = await api<Overview>("/admin/scrape/ai");
      loadError = "";
      if (!formLoaded) {
        fillForm(ov.config);
        formLoaded = true;
      }
    } catch (e) {
      loadError = (e as Error).message;
    }
  }

  async function loadItems() {
    itemsLoading = true;
    try {
      const q = new URLSearchParams({ filter, page: String(page), size: "24" });
      if (query.trim()) q.set("q", query.trim());
      items = await api<ItemsResp>(`/admin/scrape/ai/items?${q}`);
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    } finally {
      itemsLoading = false;
    }
  }

  async function act(key: string, fn: () => Promise<unknown>, ok?: string) {
    busy = key;
    msg = null;
    try {
      await fn();
      if (ok) msg = { kind: "ok", text: ok };
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    } finally {
      busy = "";
    }
  }

  async function saveConfig() {
    await act("save", async () => {
      const body: Record<string, unknown> = {
        provider: fProvider,
        openaiModel: fOpenAIModel,
        geminiModel: fGeminiModel,
        enabled: fEnabled,
        autoReview: fAuto,
        minConfidence: Number(fMinConf),
        maxShots: Number(fMaxShots),
        maxCandidates: Number(fMaxCand),
      };
      if (fOpenAIKey.trim()) body.openaiKey = fOpenAIKey.trim();
      if (fGeminiKey.trim()) body.geminiKey = fGeminiKey.trim();
      const c = await api<Config>("/admin/scrape/ai/config", { method: "PUT", body: JSON.stringify(body) });
      fOpenAIKey = fGeminiKey = "";
      fillForm(c);
      await loadOverview();
    }, "Configuração salva.");
  }

  async function eraseKey(p: "openai" | "gemini") {
    await act("erase-" + p, async () => {
      const body = p === "openai" ? { openaiKey: "-" } : { geminiKey: "-" };
      if (fProvider === p) Object.assign(body, { enabled: false });
      const c = await api<Config>("/admin/scrape/ai/config", { method: "PUT", body: JSON.stringify(body) });
      fillForm(c);
      await loadOverview();
    }, "Chave apagada do servidor.");
  }

  async function testProvider() {
    await act("test", async () => {
      const r = await api<{ ok: boolean; model: string; ms: number }>(`/admin/scrape/ai/test?provider=${fProvider}`, { method: "POST" });
      msg = { kind: "ok", text: `Conexão ok: ${r.model} respondeu em ${r.ms} ms.` };
    });
  }

  async function loadModels() {
    await act("models", async () => {
      const r = await api<{ provider: string; models: string[] }>(`/admin/scrape/ai/models?provider=${fProvider}`);
      models = { ...models, [r.provider]: r.models };
    });
  }

  async function startRun() {
    await act("run", async () => {
      const q = new URLSearchParams({ scope });
      if (limit > 0) q.set("limit", String(limit));
      const r = await api<{ items: number }>(`/admin/scrape/ai/run?${q}`, { method: "POST" });
      msg = { kind: "ok", text: r.items ? `Revisão iniciada: ${r.items} ports na fila.` : "Nada para revisar neste escopo." };
      await loadOverview();
    });
  }

  async function stopRun() {
    await act("stop", () => api("/admin/scrape/ai/stop", { method: "POST" }), "Parando a revisão…");
  }

  async function toggleItem(r: Row) {
    if (open[r.id]) {
      const { [r.id]: _, ...rest } = open;
      open = rest;
      return;
    }
    await refreshItem(r.id);
  }

  async function refreshItem(id: string) {
    try {
      open = { ...open, [id]: await api<Row>(`/admin/scrape/ai/items/${encodeURIComponent(id)}`) };
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    }
  }

  async function reviewOne(id: string) {
    await act("review-" + id, async () => {
      await api(`/admin/scrape/ai/items/${encodeURIComponent(id)}/review`, { method: "POST" });
      msg = { kind: "ok", text: "Revisão do port iniciada; a lista atualiza em alguns segundos." };
      setTimeout(() => (refreshItem(id), loadItems()), 6000);
    });
  }

  async function cover(id: string, action: "approve" | "reject" | "set") {
    const url = action === "set" ? (coverUrlInput[id] ?? "").trim() : "";
    if (action === "set" && !url) {
      msg = { kind: "warn", text: "Cole a URL da capa correta." };
      return;
    }
    await act(`cover-${action}-${id}`, async () => {
      await api(`/admin/scrape/ai/items/${encodeURIComponent(id)}/cover`, { method: "POST", body: JSON.stringify({ action, url }) });
      coverUrlInput = { ...coverUrlInput, [id]: "" };
      await Promise.all([refreshItem(id), loadItems()]);
    }, action === "reject" ? "Capa rejeitada; buscando outra." : "Capa atualizada.");
  }

  async function shot(id: string, action: "approve" | "reject", url: string) {
    await act(`shot-${action}-${url}`, async () => {
      await api(`/admin/scrape/ai/items/${encodeURIComponent(id)}/shot`, { method: "POST", body: JSON.stringify({ action, url }) });
      await Promise.all([refreshItem(id), loadItems()]);
    });
  }

  function setFilter(f: string) {
    filter = f;
    page = 1;
    loadItems();
  }

  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  function onSearch() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      page = 1;
      loadItems();
    }, 300);
  }

  let timer: ReturnType<typeof setInterval> | undefined;
  let wasRunning = false;
  onMount(() => {
    loadOverview().then(loadItems);
    timer = setInterval(async () => {
      if (document.hidden) return;
      await loadOverview();
      const running = !!ov?.progress.running;
      if (running || wasRunning) loadItems();
      wasRunning = running;
    }, 4000);
  });
  onDestroy(() => {
    clearInterval(timer);
    clearTimeout(searchTimer);
  });

  const run = $derived(ov?.progress.run);
  const running = $derived(!!ov?.progress.running);
  const keyOf = $derived(fProvider === "openai" ? ov?.config.openaiKey : ov?.config.geminiKey);
  const modelList = $derived(models[fProvider] ?? []);
  const pages = $derived(items ? Math.max(1, Math.ceil(items.total / items.size)) : 1);
</script>

<div class="stack">
  {#if msg}<p class="notice {msg.kind === 'ok' ? 'notice-success' : 'notice-warn'}" role="status">{msg.text}</p>{/if}
  {#if loadError}
    <p class="notice notice-danger" role="alert">Não foi possível ler a revisão por IA: {loadError}</p>
    <button class="btn btn-quiet btn-sm start" onclick={loadOverview}><RefreshCw size={16} /> Tentar de novo</button>
  {/if}

  <!-- ---------------------------------------------------------- configuração -->
  <AdminSection title="Provedor de IA" summary="OpenAI ou Gemini: a chave fica só no servidor" open={!!ov && !ov.config.ready}>
    {#snippet badges()}
      {#if ov?.config.ready}<span class="badge badge-success">{ov.config.provider === "openai" ? "OpenAI" : "Gemini"} ativo</span>
      {:else if ov}<span class="badge badge-warn">desligado</span>{/if}
      {#if ov?.config.autoReview && ov.config.ready}<span class="badge">automático</span>{/if}
    {/snippet}
    <form class="stack-sm" onsubmit={(e) => (e.preventDefault(), saveConfig())}>
      <fieldset class="seg-field">
        <legend class="small muted">Provedor</legend>
        <div class="segmented" role="group" aria-label="Provedor de IA">
          <button type="button" class="chip" aria-pressed={fProvider === "openai"} onclick={() => (fProvider = "openai")}>OpenAI</button>
          <button type="button" class="chip" aria-pressed={fProvider === "gemini"} onclick={() => (fProvider = "gemini")}>Google Gemini</button>
        </div>
      </fieldset>

      <div class="grid2">
        {#if fProvider === "openai"}
          <label class="field">
            <span><KeyRound size={14} aria-hidden="true" /> Chave da OpenAI</span>
            <input type="password" autocomplete="off" spellcheck="false" placeholder={ov?.config.openaiKey.set ? `salva (…${ov.config.openaiKey.hint ?? ""}) — cole outra para trocar` : "sk-…"} bind:value={fOpenAIKey} />
          </label>
          <label class="field">
            <span>Modelo</span>
            <input list="ai-models-openai" bind:value={fOpenAIModel} placeholder="gpt-4.1-mini" />
            <datalist id="ai-models-openai">{#each models.openai ?? [] as m (m)}<option value={m}></option>{/each}</datalist>
          </label>
        {:else}
          <label class="field">
            <span><KeyRound size={14} aria-hidden="true" /> Chave do Gemini (Google AI Studio)</span>
            <input type="password" autocomplete="off" spellcheck="false" placeholder={ov?.config.geminiKey.set ? `salva (…${ov.config.geminiKey.hint ?? ""}) — cole outra para trocar` : "AIza…"} bind:value={fGeminiKey} />
          </label>
          <label class="field">
            <span>Modelo</span>
            <input list="ai-models-gemini" bind:value={fGeminiModel} placeholder="gemini-2.5-flash" />
            <datalist id="ai-models-gemini">{#each models.gemini ?? [] as m (m)}<option value={m}></option>{/each}</datalist>
          </label>
        {/if}
      </div>
      {#if keyOf?.set}
        <p class="small muted">
          Chave salva {keyOf.env ? "(variável de ambiente do servidor)" : ""} terminando em <code>{keyOf.hint ?? "…"}</code>.
          {#if !keyOf.env}<button type="button" class="btn btn-danger-quiet btn-sm" disabled={busy === "erase-" + fProvider} onclick={() => eraseKey(fProvider)}>Apagar chave</button>{/if}
        </p>
      {/if}
      {#if modelList.length}<p class="small muted">{modelList.length} modelos disponíveis para esta chave (sugestões no campo Modelo).</p>{/if}

      <div class="grid3">
        <label class="field">
          <span>Confiança mínima ({Math.round(fMinConf * 100)}%)</span>
          <input type="range" min="0.3" max="0.95" step="0.05" bind:value={fMinConf} />
        </label>
        <label class="field">
          <span>Screenshots por jogo</span>
          <input type="number" min="1" max="8" bind:value={fMaxShots} />
        </label>
        <label class="field">
          <span>Imagens avaliadas por capa/jogo</span>
          <input type="number" min="2" max="12" bind:value={fMaxCand} />
        </label>
      </div>
      <div class="cluster">
        <label class="check"><input type="checkbox" bind:checked={fEnabled} /> Ativar a revisão por IA</label>
        <label class="check"><input type="checkbox" bind:checked={fAuto} /> Revisar sozinho após cada raspagem (imagens novas)</label>
      </div>
      <div class="cluster">
        <button class="btn btn-primary btn-sm" type="submit" disabled={busy === "save"}>{busy === "save" ? "Salvando…" : "Salvar"}</button>
        <button class="btn btn-quiet btn-sm" type="button" onclick={testProvider} disabled={busy === "test" || !keyOf?.set}>{busy === "test" ? "Testando…" : "Testar conexão"}</button>
        <button class="btn btn-quiet btn-sm" type="button" onclick={loadModels} disabled={busy === "models" || !keyOf?.set}>Listar modelos</button>
      </div>
      <p class="fine muted">
        Cada imagem é reduzida para no máximo 768 px antes de ir ao modelo (pouco custo por chamada). Vereditos ficam em cache por
        imagem e jogo: revisar de novo só paga o que mudou.
      </p>
    </form>
  </AdminSection>

  <!-- ---------------------------------------------------------- execução -->
  <AdminSection title="Revisão" summary="Conferir capas e gameplay, trocar o que estiver errado" open={!!ov?.config.ready}>
    {#snippet badges()}
      {#if running}<span class="badge badge-success"><span class="dot pulse"></span>revisando {run?.done ?? 0}/{run?.items ?? 0}</span>
      {:else if ov?.pending.unreviewed}<span class="badge">{fmtN(ov.pending.unreviewed)} a revisar</span>{/if}
    {/snippet}
    {#if ov}
      {#if running && run}
        <div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax={run.items} aria-valuenow={run.done} aria-label="Progresso da revisão">
          <div class="progress-bar" style:width="{pct(run.done, run.items)}%"></div>
        </div>
        <p class="small muted">
          {fmtN(run.done)} de {fmtN(run.items)} ports · {run.model}
          {#if ov.progress.current?.length} · agora: {ov.progress.current.join(", ")}{/if}
        </p>
      {/if}
      {#if run}
        <dl class="kv">
          <div><dt>Capas aprovadas</dt><dd>{fmtN(run.coversApproved)}</dd></div>
          <div><dt>Capas trocadas</dt><dd class="good">{fmtN(run.coversReplaced + run.coversFound)}</dd></div>
          <div><dt>Capas removidas</dt><dd class:bad={run.coversRejected > 0}>{fmtN(run.coversRejected)}</dd></div>
          <div><dt>Em dúvida</dt><dd>{fmtN(run.coversDoubtful)}</dd></div>
          <div><dt>Screenshots aprovadas</dt><dd class="good">{fmtN(run.shotsApproved)}</dd></div>
          <div><dt>Screenshots rejeitadas</dt><dd>{fmtN(run.shotsRejected)}</dd></div>
          <div><dt>Chamadas · tokens</dt><dd>{fmtN(run.requests)} · {fmtN(run.tokens)}</dd></div>
          <div><dt>Erros</dt><dd class:bad={run.errors > 0}>{fmtN(run.errors)}</dd></div>
        </dl>
        {#if run.error}<p class="notice notice-warn small">{run.error}</p>{/if}
      {/if}

      <div class="cluster end">
        <label class="field">
          <span>O que revisar</span>
          <select bind:value={scope} disabled={running}>
            {#each SCOPES as s (s.id)}<option value={s.id}>{s.label} ({fmtN(ov.pending[s.id] ?? 0)})</option>{/each}
          </select>
        </label>
        <label class="field narrow">
          <span>Máx. de ports (0 = todos)</span>
          <input type="number" min="0" step="10" bind:value={limit} disabled={running} />
        </label>
        {#if running}
          <button class="btn btn-quiet" onclick={stopRun} disabled={busy === "stop"}><Square size={16} /> Parar</button>
        {:else}
          <button class="btn btn-primary" onclick={startRun} disabled={busy === "run" || !ov.config.ready}><Play size={16} /> Iniciar revisão</button>
        {/if}
      </div>
      <p class="small muted">{SCOPES.find((s) => s.id === scope)?.hint}.{#if !ov.config.ready} Ative o provedor acima para começar.{/if}</p>

      <p class="small muted">
        Uso total: {fmtN(ov.usage.requests)} chamadas · {fmtN(ov.usage.inputTokens + ov.usage.outputTokens)} tokens
        {#if ov.usage.errors} · {fmtN(ov.usage.errors)} com erro{/if}
      </p>
      {#if ov.usage.lastError}<p class="fine muted">Último erro ({when(ov.usage.lastErrorAt)}): {ov.usage.lastError}</p>{/if}

      {#if ov.runs?.length}
        <div class="table-wrap">
          <table class="runs">
            <caption class="sr-only">Últimas revisões</caption>
            <thead><tr><th scope="col">Início</th><th scope="col">Escopo</th><th scope="col">Ports</th><th scope="col">Trocadas</th><th scope="col">Removidas</th><th scope="col">Shots ok</th><th scope="col">Erros</th><th scope="col">Modelo</th></tr></thead>
            <tbody>
              {#each ov.runs.slice(0, 8) as r (r.startedAt)}
                <tr>
                  <td>{when(r.startedAt)}</td>
                  <td>{r.scope}{r.trigger === "auto" ? " (auto)" : ""}</td>
                  <td>{r.done}/{r.items}</td>
                  <td>{r.coversReplaced + r.coversFound}</td>
                  <td>{r.coversRejected}</td>
                  <td>{r.shotsApproved}</td>
                  <td>{r.errors}{r.error ? " ⋅ " + r.error : ""}</td>
                  <td>{r.model}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {:else if !loadError}
      <div class="skel" aria-hidden="true"></div>
    {/if}
  </AdminSection>

  <!-- ---------------------------------------------------------- resultados -->
  <AdminSection title="Resultados por port" summary="Veredito, motivo e ações manuais" open>
    {#snippet badges()}
      {#if ov?.counts.replaced}<span class="badge badge-success">{fmtN(ov.counts.replaced)} trocadas</span>{/if}
      {#if ov?.counts.doubtful}<span class="badge badge-warn">{fmtN(ov.counts.doubtful)} em dúvida</span>{/if}
    {/snippet}
    <div class="stack-sm">
      <div class="scroller">
        <div class="cluster nowrap" role="toolbar" aria-label="Filtro">
          {#each FILTERS as f (f.id)}
            <button class="chip" aria-pressed={filter === f.id} onclick={() => setFilter(f.id)}>
              {f.label} <span class="muted">{fmtN(items?.counts[f.id] ?? ov?.counts[f.id] ?? 0)}</span>
            </button>
          {/each}
        </div>
      </div>
      <label class="search">
        <Search size={16} aria-hidden="true" />
        <span class="sr-only">Buscar port</span>
        <input type="search" placeholder="Buscar por nome, jogo, id ou console" bind:value={query} oninput={onSearch} />
      </label>

      {#if itemsLoading && !items}
        <div class="skel" aria-hidden="true"></div>
      {:else if items && !items.items.length}
        <p class="empty muted"><ImageOff size={18} aria-hidden="true" /> Nenhum port neste filtro.</p>
      {:else if items}
        <ul class="rows" aria-busy={itemsLoading}>
          {#each items.items as r (r.id)}
            {@const st = r.review ? STATUS[r.review.status] : undefined}
            {@const d = open[r.id]}
            <li class="row">
              <button class="row-h" aria-expanded={!!d} onclick={() => toggleItem(r)}>
                <span class="thumb">
                  {#if r.cover.url}<img src={r.cover.url} alt="" loading="lazy" referrerpolicy="no-referrer" />{:else}<ImageOff size={20} aria-hidden="true" />{/if}
                </span>
                <span class="row-t">
                  <strong>{r.projectName || r.name}</strong>
                  <span class="small muted">
                    {r.name}{r.console ? ` · ${r.console}` : ""}{r.alternativeOf ? " · alternativa" : ""}
                    {#if r.identity?.title && r.identity.title !== r.projectName} · IA: {r.identity.title}{r.identity.year ? ` (${r.identity.year})` : ""}{/if}
                  </span>
                  {#if r.review?.verdict?.reason}<span class="small">{r.review.verdict.reason}</span>{/if}
                </span>
                <span class="row-b">
                  {#if r.busy}<span class="badge"><span class="dot pulse"></span>revisando</span>{/if}
                  {#if st}<span class="badge {st.tone ? 'badge-' + st.tone : ''}">{st.label}</span>{:else}<span class="badge">não revisado</span>{/if}
                  {#if r.gameStatus}<span class="badge {r.shots.length ? 'badge-success' : 'badge-warn'}">{r.shots.length} shot{r.shots.length === 1 ? "" : "s"}</span>{/if}
                  {#if r.rejectedShots.length}<span class="badge">{r.rejectedShots.length} rejeitada{r.rejectedShots.length === 1 ? "" : "s"}</span>{/if}
                </span>
              </button>

              {#if d}
                <div class="row-d stack-sm">
                  <div class="cover-box">
                    <div class="big">
                      {#if d.cover.url}<img src={d.cover.url} alt="Capa atual de {d.projectName || d.name}" referrerpolicy="no-referrer" />{:else}<span class="muted small">sem capa (o app usa a capa gerada)</span>{/if}
                    </div>
                    <div class="stack-sm grow">
                      {#if d.coverVerdict}
                        <p class="small">
                          <strong>{d.coverVerdict.ok ? "Aprovada" : "Reprovada"}</strong> · {d.coverVerdict.kind ?? "—"} · confiança {confPct(d.coverVerdict)}
                          {#if d.coverVerdict.manual} · decisão manual{/if}
                        </p>
                      {/if}
                      {#if d.review?.verdict?.reason}<p class="small">{d.review.verdict.reason}</p>{/if}
                      {#if d.cover.sourceUrl}<p class="fine muted url">Fonte: {d.cover.source} · <a href={d.cover.sourceUrl} target="_blank" rel="noreferrer noopener">{d.cover.sourceUrl}</a></p>{/if}
                      {#if d.review?.previous}<p class="fine muted url">Substituiu: <a href={d.review.previous} target="_blank" rel="noreferrer noopener">{d.review.previous}</a></p>{/if}
                      {#if d.identity}
                        <p class="fine muted">
                          Jogo identificado: {d.identity.title ?? "—"}{d.identity.year ? ` (${d.identity.year})` : ""}{d.identity.platform ? ` · ${d.identity.platform}` : ""} · {Math.round(d.identity.confidence * 100)}%
                          {#if d.identity.note} · {d.identity.note}{/if}
                        </p>
                      {/if}
                      <div class="cluster">
                        <button class="btn btn-quiet btn-sm" disabled={busy === "review-" + d.id || d.busy || !ov?.config.ready} onclick={() => reviewOne(d.id)}><Sparkles size={16} /> Revisar de novo</button>
                        {#if d.cover.url}
                          <button class="btn btn-quiet btn-sm" disabled={busy.startsWith("cover-")} onclick={() => cover(d.id, "approve")}><Check size={16} /> Capa certa</button>
                          <button class="btn btn-danger-quiet btn-sm" disabled={busy.startsWith("cover-")} onclick={() => cover(d.id, "reject")}><X size={16} /> Capa errada</button>
                        {/if}
                      </div>
                      <form class="cluster" onsubmit={(e) => (e.preventDefault(), cover(d.id, "set"))}>
                        <label class="field grow">
                          <span><Link size={14} aria-hidden="true" /> Definir capa por URL</span>
                          <input type="url" placeholder="https://…" value={coverUrlInput[d.id] ?? ""} oninput={(e) => (coverUrlInput = { ...coverUrlInput, [d.id]: (e.target as HTMLInputElement).value })} />
                        </label>
                        <button class="btn btn-quiet btn-sm" type="submit" disabled={busy.startsWith("cover-set")}>Usar esta</button>
                      </form>
                    </div>
                  </div>

                  {#if d.review?.tried?.length}
                    <details>
                      <summary class="small">Candidatas avaliadas ({d.review.tried.length})</summary>
                      <ul class="tried">
                        {#each d.review.tried as c, i (i)}
                          <li class="small">
                            <span class="badge {c.verdict?.ok ? 'badge-success' : c.verdict ? 'badge-danger' : ''}">{c.verdict ? (c.verdict.ok ? "aprovada" : "reprovada") : "não avaliada"}</span>
                            <span class="muted">{c.source}</span>
                            {#if c.url}<a class="url" href={c.url} target="_blank" rel="noreferrer noopener">{c.url}</a>{:else}<span class="muted">{c.detail}</span>{/if}
                            {#if c.verdict}<span>· {c.verdict.kind} · {confPct(c.verdict)} · {c.verdict.reason}</span>{/if}
                            {#if c.error}<span class="muted">· {c.error}</span>{/if}
                          </li>
                        {/each}
                      </ul>
                    </details>
                  {/if}

                  <h4 class="sub-h">Gameplay aprovada</h4>
                  {#if d.shots.length}
                    <ul class="shots">
                      {#each d.shots as s (s.url)}
                        <li>
                          <a href={s.url} target="_blank" rel="noreferrer noopener"><img src={s.served ?? s.url} alt="Screenshot de {d.projectName || d.name}" loading="lazy" referrerpolicy="no-referrer" /></a>
                          <span class="fine muted">{s.source}{s.verdict ? ` · ${confPct(s.verdict)}` : ""}{s.verdict?.manual ? " · manual" : ""}</span>
                          <button class="btn btn-danger-quiet btn-sm" disabled={busy === "shot-reject-" + s.url} onclick={() => shot(d.id, "reject", s.url)}><X size={14} /> Não é gameplay</button>
                        </li>
                      {/each}
                    </ul>
                  {:else}
                    <p class="small muted">{d.gameStatus ? "Nenhuma screenshot aprovada: o app mostra só a capa." : "Ainda não revisado."}</p>
                  {/if}

                  {#if d.rejectedShots.length}
                    <h4 class="sub-h">Rejeitadas (escondidas no app e no site)</h4>
                    <ul class="shots rejected">
                      {#each d.rejectedShots as s (s.url)}
                        <li>
                          <a href={s.url} target="_blank" rel="noreferrer noopener"><img src={s.url} alt="Imagem rejeitada" loading="lazy" referrerpolicy="no-referrer" /></a>
                          <span class="fine muted">{s.verdict?.kind ?? ""}{s.verdict ? ` · ${confPct(s.verdict)}` : ""} · {s.verdict?.reason ?? ""}</span>
                          <button class="btn btn-quiet btn-sm" disabled={busy === "shot-approve-" + s.url} onclick={() => shot(d.id, "approve", s.url)}><Check size={14} /> É gameplay</button>
                        </li>
                      {/each}
                    </ul>
                  {/if}
                  {#if d.rejectedCovers?.length}
                    <details>
                      <summary class="small">Capas rejeitadas ({d.rejectedCovers.length})</summary>
                      <ul class="tried">{#each d.rejectedCovers as u (u)}<li class="small"><a class="url" href={u} target="_blank" rel="noreferrer noopener">{u}</a></li>{/each}</ul>
                    </details>
                  {/if}
                </div>
              {/if}
            </li>
          {/each}
        </ul>
        {#if pages > 1}
          <nav class="cluster" aria-label="Páginas">
            <button class="btn btn-quiet btn-sm" disabled={page <= 1} onclick={() => (page--, loadItems())}>Anterior</button>
            <span class="small muted">Página {page} de {pages} · {fmtN(items.total)} ports</span>
            <button class="btn btn-quiet btn-sm" disabled={page >= pages} onclick={() => (page++, loadItems())}>Próxima</button>
          </nav>
        {/if}
      {/if}
    </div>
  </AdminSection>
</div>

<style>
  .start { justify-self: start; }
  .seg-field { border: 0; padding: 0; margin: 0; display: grid; gap: var(--s-2); }
  .grid2, .grid3 { display: grid; gap: var(--s-3); }
  @media (min-width: 720px) {
    .grid2 { grid-template-columns: 2fr 1fr; }
    .grid3 { grid-template-columns: repeat(3, 1fr); }
  }
  .field { display: grid; gap: 4px; font-size: var(--fs-sm); color: var(--ink-2); min-width: 0; }
  .field span { display: inline-flex; align-items: center; gap: 6px; }
  .field.narrow { max-width: 180px; }
  .grow { flex: 1 1 260px; min-width: 0; }
  .field input:not([type="checkbox"]):not([type="range"]), .field select, .search input {
    height: 44px;
    padding: 0 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
    max-width: 100%;
  }
  .field input:focus-visible, .field select:focus-visible, .search input:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .check { display: inline-flex; align-items: center; gap: var(--s-2); min-height: 44px; font-size: var(--fs-sm); color: var(--ink-2); }
  .end { align-items: end; }
  .nowrap { flex-wrap: nowrap; }
  .search { display: flex; align-items: center; gap: var(--s-2); color: var(--muted); }
  .search input { flex: 1; }
  .progress { height: 8px; border-radius: var(--r-pill); background: var(--panel-3); overflow: hidden; }
  .progress-bar { height: 100%; background: var(--success); transition: width 0.4s ease; }
  .kv { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: var(--s-2); margin: 0; }
  .kv div { background: var(--panel-2); border: 1px solid var(--rule); border-radius: var(--r-sm); padding: var(--s-2) var(--s-3); }
  .kv dt { font-size: var(--fs-xs); color: var(--muted); }
  .kv dd { margin: 0; font-size: var(--fs-md); font-weight: 600; color: var(--ink); }
  .good { color: var(--success-ink) !important; }
  .bad { color: var(--danger-ink) !important; }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: currentColor; margin-right: 6px; }
  .pulse { animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  .skel { height: 120px; border-radius: var(--r-md); background: var(--panel-2); animation: pulse 1.4s ease-in-out infinite; }
  .table-wrap { overflow-x: auto; }
  .runs { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  .runs th, .runs td { text-align: left; padding: 6px 8px; border-bottom: 1px solid var(--rule); white-space: nowrap; }
  .runs th { color: var(--muted); font-weight: 500; }
  .empty { display: flex; align-items: center; gap: var(--s-2); }
  .rows { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s-2); }
  .rows[aria-busy="true"] { opacity: 0.7; }
  .row { border: 1px solid var(--rule); border-radius: var(--r-md); background: var(--panel); }
  .row-h {
    width: 100%;
    display: grid;
    grid-template-columns: 56px 1fr;
    gap: var(--s-3);
    align-items: center;
    padding: var(--s-2) var(--s-3);
    background: none;
    border: 0;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    min-height: 44px;
    border-radius: var(--r-md);
  }
  .row-h:hover { background: var(--panel-2); }
  .row-h:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  @media (min-width: 720px) { .row-h { grid-template-columns: 56px 1fr auto; } }
  .row-b { display: flex; flex-wrap: wrap; gap: 6px; grid-column: 2; }
  @media (min-width: 720px) { .row-b { grid-column: auto; justify-content: flex-end; } }
  .row-t { display: grid; gap: 2px; min-width: 0; }
  .row-t > * { overflow-wrap: anywhere; }
  .thumb {
    width: 56px;
    aspect-ratio: 3 / 4;
    border-radius: var(--r-sm);
    background: var(--panel-3);
    display: grid;
    place-items: center;
    overflow: hidden;
    color: var(--muted);
  }
  .thumb img, .big img { width: 100%; height: 100%; object-fit: cover; }
  .row-d { padding: var(--s-3); border-top: 1px solid var(--rule); }
  .cover-box { display: flex; flex-wrap: wrap; gap: var(--s-4); }
  .big { width: 150px; aspect-ratio: 3 / 4; border-radius: var(--r-sm); background: var(--panel-3); overflow: hidden; display: grid; place-items: center; text-align: center; padding: 0; }
  .url { overflow-wrap: anywhere; }
  .tried { list-style: none; padding: 0; margin: var(--s-2) 0 0; display: grid; gap: 6px; }
  .tried li { display: flex; flex-wrap: wrap; gap: 6px; align-items: baseline; }
  .sub-h { margin: var(--s-2) 0 0; font-size: var(--fs-sm); color: var(--ink-2); }
  .shots { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: var(--s-3); }
  .shots li { display: grid; gap: 4px; align-content: start; }
  .shots img { width: 100%; aspect-ratio: 16 / 9; object-fit: cover; border-radius: var(--r-sm); background: var(--panel-3); display: block; }
  .shots.rejected img { opacity: 0.55; filter: grayscale(0.6); }
  @media (prefers-reduced-motion: reduce) {
    .pulse, .skel { animation: none; }
    .progress-bar { transition: none; }
  }
</style>
