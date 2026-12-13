<script lang="ts">
  /**
   * Superadmin: robô de IA que confere se cada web port é port de verdade (decomp, recomp, port do código, engine
   * reimplementada que carrega os dados originais) ou remake / clone / réplica de fã. Usa o mesmo provedor da
   * Revisão por IA (OpenAI ou Gemini, configurado na aba ao lado). O que for marcado como "não é port" some do site e
   * do app na hora (GET /api/catalog/webports). API: /api/admin/scrape/ai/webports* (go-backend/internal/catalog/webports_ai.go).
   */
  import { onMount, onDestroy } from "svelte";
  import { api } from "../session";
  import { webPorts } from "../catalog";
  import AdminSection from "./AdminSection.svelte";
  import Play from "lucide-svelte/icons/play";
  import Square from "lucide-svelte/icons/square";
  import RefreshCw from "lucide-svelte/icons/refresh-cw";
  import Check from "lucide-svelte/icons/check";
  import X from "lucide-svelte/icons/x";
  import Undo2 from "lucide-svelte/icons/undo-2";
  import ExternalLink from "lucide-svelte/icons/external-link";
  import Github from "lucide-svelte/icons/github";
  import Search from "lucide-svelte/icons/search";
  import Globe from "lucide-svelte/icons/globe";

  interface Row {
    id: string;
    name: string;
    game: string;
    url: string;
    repo?: string;
    realPort: boolean;
    kind?: string;
    originalGame?: string;
    usesOriginal: boolean;
    confidence: number;
    reason?: string;
    provider?: string;
    model?: string;
    manual?: "port" | "notport" | "";
    error?: string;
    at: string;
    status: "port" | "notport" | "doubtful" | "error" | "manual_port" | "manual_notport";
    hidden: boolean;
  }
  interface RunStats {
    startedAt: string;
    finishedAt?: string;
    provider: string;
    model: string;
    items: number;
    done: number;
    ports: number;
    notPorts: number;
    doubtful: number;
    errors: number;
    error?: string;
  }
  interface Overview {
    running: boolean;
    current?: string[];
    run: RunStats;
    ready: boolean;
    minConfidence: number;
    counts: Record<string, number>;
    items: Row[];
  }

  const KIND: Record<string, string> = {
    decomp: "decompilação",
    recomp: "recompilação",
    source_port: "port do código",
    engine_reimplementation: "engine reimplementada",
    official: "build oficial",
    emulation: "emulação",
    remake: "remake",
    clone: "clone",
    fan_replica: "réplica de fã",
    inspired: "inspirado",
    other: "outro",
  };
  const STATUS: Record<Row["status"], { label: string; tone: string }> = {
    port: { label: "port de verdade", tone: "badge-success" },
    manual_port: { label: "port (decisão sua)", tone: "badge-success" },
    notport: { label: "não é port: escondido", tone: "badge-danger" },
    manual_notport: { label: "não é port (decisão sua)", tone: "badge-danger" },
    doubtful: { label: "em dúvida: continua visível", tone: "badge-warn" },
    error: { label: "erro", tone: "badge-danger" },
  };
  const FILTERS: { id: string; label: string; match: (r: Row) => boolean }[] = [
    { id: "hidden", label: "Escondidos", match: (r) => r.hidden },
    { id: "doubtful", label: "Em dúvida", match: (r) => r.status === "doubtful" },
    { id: "error", label: "Erros", match: (r) => r.status === "error" },
    { id: "port", label: "Ports", match: (r) => !r.hidden && r.status !== "doubtful" && r.status !== "error" },
    { id: "all", label: "Todos", match: () => true },
  ];

  let ov = $state<Overview | null>(null);
  let loadError = $state("");
  let msg = $state<{ kind: "ok" | "warn"; text: string } | null>(null);
  let busy = $state("");
  let filter = $state("hidden");
  let query = $state("");

  const fmtN = (n: number) => new Intl.NumberFormat("pt-BR").format(n ?? 0);
  const pct = (a: number, b: number) => (b > 0 ? Math.round((a / b) * 100) : 0);
  const when = (s?: string) => (s ? new Date(s).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" }) : "—");

  /** O que vai para o robô: a lista que o site mostra hoje (curados + gerados, já sem os cortes fixos). */
  const payload = () =>
    webPorts.map((w) => ({ id: w.id, name: w.name, game: w.projectName, url: w.webUrl, repo: w.githubRepo ?? "", description: w.description }));
  const inCatalog = new Map(webPorts.map((w) => [w.id, w]));

  async function load() {
    try {
      ov = await api<Overview>("/admin/scrape/ai/webports");
      loadError = "";
    } catch (e) {
      loadError = (e as Error).message;
    }
  }

  async function act(key: string, fn: () => Promise<unknown>, ok?: string) {
    busy = key;
    msg = null;
    try {
      await fn();
      if (ok) msg = { kind: "ok", text: ok };
      await load();
    } catch (e) {
      msg = { kind: "warn", text: (e as Error).message };
    } finally {
      busy = "";
    }
  }

  const start = (fresh: boolean) =>
    act("run", async () => {
      const r = await api<{ items: number }>(`/admin/scrape/ai/webports/run${fresh ? "?fresh=1" : ""}`, {
        method: "POST",
        body: JSON.stringify({ items: payload() }),
      });
      msg = { kind: "ok", text: r.items ? `Análise iniciada: ${r.items} web ports na fila.` : "Todos já foram analisados. Use Analisar tudo de novo para refazer." };
    });
  const stop = () => act("stop", () => api("/admin/scrape/ai/webports/stop", { method: "POST" }), "Parando a análise…");
  const decide = (r: Row, action: "port" | "notport" | "clear") =>
    act(`${action}-${r.id}`, () => api(`/admin/scrape/ai/webports/${encodeURIComponent(r.id)}`, { method: "POST", body: JSON.stringify({ action }) }));
  const again = (r: Row) =>
    act(`review-${r.id}`, () => api(`/admin/scrape/ai/webports/${encodeURIComponent(r.id)}`, { method: "POST", body: JSON.stringify({ action: "review" }) }), "Analisando de novo…");

  let timer: ReturnType<typeof setInterval> | undefined;
  onMount(() => {
    load();
    timer = setInterval(() => !document.hidden && (ov?.running || busy) && load(), 3000);
  });
  onDestroy(() => clearInterval(timer));

  const run = $derived(ov?.run);
  const q = $derived(query.trim().toLowerCase());
  const counts = $derived(Object.fromEntries(FILTERS.map((f) => [f.id, (ov?.items ?? []).filter(f.match).length])));
  const rows = $derived(
    (ov?.items ?? []).filter((r) => FILTERS.find((f) => f.id === filter)!.match(r) && (!q || `${r.name} ${r.game} ${r.id} ${r.originalGame ?? ""}`.toLowerCase().includes(q))),
  );
  const notAnalyzed = $derived(ov ? webPorts.filter((w) => !ov!.items.some((r) => r.id === w.id)).length : 0);
</script>

<div class="stack">
  {#if msg}<p class="notice {msg.kind === 'ok' ? 'notice-success' : 'notice-warn'}" role="status">{msg.text}</p>{/if}
  {#if loadError}
    <p class="notice notice-danger" role="alert">Não foi possível ler a análise dos web ports: {loadError}</p>
    <button class="btn btn-quiet btn-sm start" onclick={load}><RefreshCw size={16} aria-hidden="true" /> Tentar de novo</button>
  {/if}

  <AdminSection title="Web ports: só port de verdade" summary="A IA lê o repositório e a página de cada web port e esconde remakes, clones e réplicas" open>
    {#snippet badges()}
      {#if ov?.running}<span class="badge badge-success"><span class="dot pulse"></span>analisando {run?.done ?? 0}/{run?.items ?? 0}</span>
      {:else if ov && !ov.ready}<span class="badge badge-warn">IA desligada</span>
      {:else if ov?.counts.hidden}<span class="badge">{fmtN(ov.counts.hidden)} escondidos</span>{/if}
    {/snippet}

    <div class="stack-sm">
      <p class="small muted">
        Port de verdade roda o jogo original: decompilação, recompilação, port do código liberado ou engine reimplementada que carrega os
        arquivos do jogo. Remake com arte refeita, clone, "inspirado em" e réplica parcial (como a de Hit &amp; Run em three.js) saem do site
        e do app assim que a IA decide com pelo menos {Math.round((ov?.minConfidence ?? 0.6) * 100)}% de confiança. Abaixo disso o port fica
        visível e aparece em Em dúvida para você decidir.
      </p>
      {#if ov && !ov.ready}
        <p class="notice notice-warn">
          Configure a chave da OpenAI ou do Gemini e ative a IA na aba <strong>Revisão por IA</strong>. Este robô usa o mesmo provedor e o mesmo
          modelo.
        </p>
      {/if}

      {#if ov?.running && run}
        <div class="progress" role="progressbar" aria-valuemin="0" aria-valuemax={run.items} aria-valuenow={run.done} aria-label="Progresso da análise">
          <div class="progress-bar" style:width="{pct(run.done, run.items)}%"></div>
        </div>
        <p class="small muted">{fmtN(run.done)} de {fmtN(run.items)} · {run.model}{#if ov.current?.length} · agora: {ov.current.join(", ")}{/if}</p>
      {/if}
      {#if run?.startedAt && !run.startedAt.startsWith("0001")}
        <dl class="kv">
          <div><dt>Ports</dt><dd class="good">{fmtN(run.ports)}</dd></div>
          <div><dt>Não são port</dt><dd class="bad">{fmtN(run.notPorts)}</dd></div>
          <div><dt>Em dúvida</dt><dd>{fmtN(run.doubtful)}</dd></div>
          <div><dt>Erros</dt><dd>{fmtN(run.errors)}</dd></div>
          <div><dt>Última análise</dt><dd class="when">{when(run.finishedAt || run.startedAt)}</dd></div>
        </dl>
        {#if run.error}<p class="notice notice-warn">{run.error}</p>{/if}
      {/if}

      <div class="cluster">
        {#if ov?.running}
          <button class="btn btn-danger-quiet btn-sm" onclick={stop} disabled={busy === "stop"}><Square size={16} aria-hidden="true" /> Parar</button>
        {:else}
          <button class="btn btn-primary btn-sm" onclick={() => start(false)} disabled={!ov?.ready || busy === "run"}>
            <Play size={16} aria-hidden="true" /> Analisar {notAnalyzed ? `${fmtN(notAnalyzed)} novos` : "novos"}
          </button>
          <button class="btn btn-quiet btn-sm" onclick={() => start(true)} disabled={!ov?.ready || busy === "run"}>
            <RefreshCw size={16} aria-hidden="true" /> Analisar tudo de novo ({fmtN(webPorts.length)})
          </button>
        {/if}
      </div>
      <p class="fine muted">Uma chamada por web port, só texto (repositório, README e página do jogo). Suas decisões manuais nunca são sobrescritas.</p>
    </div>
  </AdminSection>

  <AdminSection title="Resultados" summary="Confira e corrija o que a IA decidiu" open={!!ov?.items.length}>
    <div class="stack-sm">
      <div class="cluster">
        <div class="segmented seg-scroll" role="group" aria-label="Filtrar resultados">
          {#each FILTERS as f (f.id)}
            <button class="chip" aria-pressed={filter === f.id} onclick={() => (filter = f.id)}>{f.label} <span class="muted">{fmtN(counts[f.id] ?? 0)}</span></button>
          {/each}
        </div>
        <label class="search grow">
          <Search size={16} aria-hidden="true" />
          <span class="sr-only">Buscar web port</span>
          <input type="search" placeholder="Buscar por jogo ou projeto" bind:value={query} />
        </label>
      </div>

      {#if !ov}
        <div class="skel" aria-hidden="true"></div>
      {:else if !rows.length}
        <p class="muted small empty">{ov.items.length ? "Nada neste filtro." : "Nenhum web port analisado ainda."}</p>
      {:else}
        <ul class="rows">
          {#each rows as r (r.id)}
            <li class="row">
              <div class="row-t">
                <div class="cluster tight">
                  <strong>{r.name}</strong>
                  <span class="muted small">listado como {r.game}</span>
                  {#if !inCatalog.has(r.id)}<span class="badge">fora do catálogo</span>{/if}
                </div>
                <div class="cluster tight">
                  <span class="badge {STATUS[r.status].tone}">{STATUS[r.status].label}</span>
                  {#if r.kind}<span class="badge">{KIND[r.kind] ?? r.kind}</span>{/if}
                  {#if !r.error && r.provider}<span class="small muted">{Math.round(r.confidence * 100)}% · {r.model}</span>{/if}
                </div>
                {#if r.error}<p class="small bad">{r.error}</p>
                {:else if r.reason}<p class="small">{r.reason}{#if r.originalGame && r.originalGame.toLowerCase() !== r.game.toLowerCase()} <span class="muted">(jogo: {r.originalGame})</span>{/if}</p>{/if}
                <div class="cluster tight links">
                  <a class="small" href={r.url} target="_blank" rel="noopener noreferrer"><Globe size={14} aria-hidden="true" /> Página<span class="sr-only"> de {r.name} (nova aba)</span> <ExternalLink size={12} aria-hidden="true" /></a>
                  {#if r.repo}<a class="small" href="https://github.com/{r.repo}" target="_blank" rel="noopener noreferrer"><Github size={14} aria-hidden="true" /> {r.repo}<span class="sr-only"> (nova aba)</span></a>{/if}
                </div>
              </div>
              <div class="row-a">
                {#if r.manual}
                  <button class="btn btn-quiet btn-sm" onclick={() => decide(r, "clear")} disabled={busy === `clear-${r.id}`}><Undo2 size={16} aria-hidden="true" /> Voltar para a IA</button>
                {:else}
                  <button class="btn btn-quiet btn-sm" onclick={() => decide(r, "port")} disabled={busy === `port-${r.id}`}><Check size={16} aria-hidden="true" /> É port</button>
                  <button class="btn btn-danger-quiet btn-sm" onclick={() => decide(r, "notport")} disabled={busy === `notport-${r.id}`}><X size={16} aria-hidden="true" /> Não é port</button>
                  <button class="btn btn-quiet btn-sm" onclick={() => again(r)} disabled={!ov.ready || ov.running || busy === `review-${r.id}`}><RefreshCw size={16} aria-hidden="true" /> Analisar de novo</button>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </AdminSection>
</div>

<style>
  .start { justify-self: start; }
  .stack-sm, .cluster, .rows, .row { min-width: 0; max-width: 100%; }
  .seg-scroll { max-width: 100%; overflow-x: auto; scrollbar-width: thin; }
  .grow { flex: 1 1 240px; min-width: 0; }
  .tight { gap: 6px; }
  .search { display: flex; align-items: center; gap: var(--s-2); color: var(--muted); }
  .search input {
    flex: 1;
    min-width: 0;
    height: 44px;
    padding: 0 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
  }
  .search input:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .progress { height: 8px; border-radius: var(--r-pill); background: var(--panel-3); overflow: hidden; }
  .progress-bar { height: 100%; background: var(--success); transition: width 0.4s ease; }
  .kv { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: var(--s-2); margin: 0; }
  .kv div { background: var(--panel-2); border: 1px solid var(--rule); border-radius: var(--r-sm); padding: var(--s-2) var(--s-3); }
  .kv dt { font-size: var(--fs-xs); color: var(--muted); }
  .kv dd { margin: 0; font-size: var(--fs-md); font-weight: 600; color: var(--ink); }
  .kv dd.when { font-size: var(--fs-sm); font-weight: 500; }
  .good { color: var(--success-ink) !important; }
  .bad { color: var(--danger-ink) !important; }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: currentColor; margin-right: 6px; }
  .pulse { animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  .skel { height: 120px; border-radius: var(--r-md); background: var(--panel-2); animation: pulse 1.4s ease-in-out infinite; }
  .empty { margin: 0; }
  .rows { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s-2); }
  .row {
    display: grid;
    gap: var(--s-3);
    padding: var(--s-3);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    background: var(--panel);
  }
  @media (min-width: 860px) { .row { grid-template-columns: 1fr auto; align-items: start; } }
  .row-t { display: grid; gap: 6px; min-width: 0; }
  .row-t p { margin: 0; overflow-wrap: anywhere; }
  .row-a { display: flex; flex-wrap: wrap; gap: 6px; }
  @media (min-width: 860px) { .row-a { justify-content: flex-end; max-width: 300px; } }
  .links a { display: inline-flex; align-items: center; gap: 4px; min-height: 32px; color: var(--ink-2); overflow-wrap: anywhere; }
  .links a:hover { color: var(--ink); }
  @media (prefers-reduced-motion: reduce) {
    .pulse, .skel { animation: none; }
    .progress-bar { transition: none; }
  }
</style>
