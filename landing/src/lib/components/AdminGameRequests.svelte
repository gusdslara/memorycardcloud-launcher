<script lang="ts">
  /**
   * Superadmin: pedidos de jogos dos jogadores (go-backend/handlers/game_requests.go). O robô caçador
   * procura sozinho o mais votado quando está parado; aqui dá para caçar um agora, ligar o pedido ao
   * port que o atende (vira "Disponível" na página /pedidos) ou encerrar com uma resposta pública.
   */
  import { onMount } from "svelte";
  import { api } from "../session";
  import { kickHunt } from "../admin-hunt";
  import { portById } from "../catalog";

  type Status = "open" | "searching" | "found" | "not_found" | "done" | "rejected";
  interface GameRequest {
    id: number;
    game: string;
    platform: string;
    console: string;
    note: string;
    votes: number;
    status: Status;
    portId?: string;
    reply?: string;
    huntedAt?: string;
    huntCount: number;
    candidates: number;
    createdAt: string;
  }
  const LABEL: Record<Status, string> = {
    open: "Na fila",
    searching: "Procurando",
    found: "Com candidatos",
    not_found: "Nada achado",
    done: "Atendido",
    rejected: "Encerrado",
  };
  const TONE: Partial<Record<Status, string>> = { searching: "badge-warn", found: "badge-success", done: "badge-success", rejected: "badge-danger" };
  const PLATFORM: Record<string, string> = { android: "Android", ios: "iOS", windows: "Windows", linux: "Linux", macos: "macOS" };
  const FILTERS = [
    { id: "active", label: "Abertos" },
    { id: "found", label: "Com candidatos" },
    { id: "done", label: "Atendidos" },
    { id: "rejected", label: "Encerrados" },
    { id: "all", label: "Todos" },
  ] as const;

  let filter = $state<(typeof FILTERS)[number]["id"]>("active");
  let items = $state<GameRequest[]>([]);
  let counts = $state<Record<string, number>>({});
  let status = $state<"loading" | "ready" | "error">("loading");
  let error = $state("");
  let msg = $state("");
  let busy = $state<number | null>(null);
  let open = $state<number | null>(null);
  let portDraft = $state("");
  let replyDraft = $state("");

  async function load() {
    status = "loading";
    try {
      const r = await api<{ items: GameRequest[]; counts: Record<string, number> }>(`/admin/game-requests?status=${filter}`);
      items = r.items ?? [];
      counts = r.counts ?? {};
      status = "ready";
    } catch (e) {
      error = (e as Error).message;
      status = "error";
    }
  }
  onMount(load);

  const activeCount = $derived((counts.open ?? 0) + (counts.searching ?? 0) + (counts.found ?? 0) + (counts.not_found ?? 0));
  const countOf = (id: string) => (id === "active" ? activeCount : id === "all" ? Object.values(counts).reduce((a, b) => a + b, 0) : (counts[id] ?? 0));

  async function hunt(r: GameRequest) {
    busy = r.id;
    msg = error = "";
    try {
      await api(`/admin/game-requests/${r.id}/hunt`, { method: "POST" });
      items = items.map((x) => (x.id === r.id ? { ...x, status: "searching" } : x));
      msg = `Caçando "${r.game}" agora: acompanhe o progresso no robô caçador abaixo.`;
      kickHunt();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  async function patch(r: GameRequest, body: Record<string, unknown>, ok: string) {
    busy = r.id;
    msg = error = "";
    try {
      const upd = await api<GameRequest>(`/admin/game-requests/${r.id}`, { method: "PATCH", body: JSON.stringify(body) });
      items = items.map((x) => (x.id === r.id ? upd : x));
      msg = ok;
      open = null;
      load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  async function remove(r: GameRequest) {
    if (!confirm(`Apagar o pedido "${r.game}" e os ${r.votes} votos?`)) return;
    busy = r.id;
    try {
      await api(`/admin/game-requests/${r.id}`, { method: "DELETE" });
      items = items.filter((x) => x.id !== r.id);
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  function edit(r: GameRequest) {
    open = open === r.id ? null : r.id;
    portDraft = r.portId ?? "";
    replyDraft = r.reply ?? "";
  }
  const day = (s?: string) => (s ? new Date(s).toLocaleDateString("pt-BR", { day: "2-digit", month: "short" }) : "");
  const portName = (id: string) => portById.get(id)?.name;
</script>

<section class="card card-lg stack-sm" aria-labelledby="req-h">
  <div class="head">
    <div>
      <h2 class="section-title" id="req-h">Pedidos dos jogadores</h2>
      <p class="muted small">
        Quem joga pede em <a href="/pedidos/">/pedidos</a>. Quando está parado, o robô caça sozinho o pedido mais votado (a cada 20 min; os sem resultado voltam
        à fila depois de 3 dias ou com voto novo).
      </p>
    </div>
    <button class="btn btn-quiet btn-sm" onclick={load} disabled={status === "loading"}>{status === "loading" ? "Carregando…" : "Atualizar"}</button>
  </div>

  <div class="segmented" role="tablist" aria-label="Filtrar pedidos">
    {#each FILTERS as f (f.id)}
      <button class="chip" role="tab" aria-selected={filter === f.id} onclick={() => ((filter = f.id), load())}>
        {f.label} <span class="n">{countOf(f.id)}</span>
      </button>
    {/each}
  </div>

  {#if msg}<p class="notice notice-success" role="status">{msg}</p>{/if}
  {#if error}<p class="notice notice-danger" role="alert">{error}</p>{/if}

  {#if status === "ready" && !items.length}
    <p class="muted">Nenhum pedido aqui.</p>
  {:else if items.length}
    <div class="table" role="table" aria-label="Pedidos">
      {#each items as r (r.id)}
        <div class="tr" role="row">
          <div class="votes" role="cell" title="Votos">{r.votes}</div>
          <div class="main" role="cell">
            <p class="title">
              <strong>{r.game}</strong>
              <span class="badge {TONE[r.status] ?? ''}">{LABEL[r.status]}</span>
            </p>
            <p class="meta">
              {r.platform ? PLATFORM[r.platform] : "Qualquer sistema"}{r.console ? ` · ${r.console}` : ""} · pedido em {day(r.createdAt)}
              {#if r.huntedAt} · caçado {r.huntCount}× (último {day(r.huntedAt)}, {r.candidates} {r.candidates === 1 ? "candidato" : "candidatos"}){/if}
              {#if r.portId} · port: <a href={`/ports/${r.portId}/`}>{portName(r.portId) ?? r.portId}</a>{/if}
            </p>
            {#if r.note}<p class="note">“{r.note}”</p>{/if}
            {#if r.reply}<p class="note"><strong>Resposta:</strong> {r.reply}</p>{/if}
          </div>
          <div class="acts" role="cell">
            <button class="btn btn-primary btn-sm" disabled={busy === r.id || r.status === "searching"} onclick={() => hunt(r)}>
              {r.status === "searching" ? "Caçando…" : "Caçar agora"}
            </button>
            <button class="btn btn-quiet btn-sm" aria-expanded={open === r.id} onclick={() => edit(r)}>Responder</button>
          </div>
          {#if open === r.id}
            <form class="editor" onsubmit={(e) => { e.preventDefault(); patch(r, { portId: portDraft.trim(), reply: replyDraft }, `"${r.game}" atualizado.`); }}>
              <label class="field">
                <span>Port que atende (id do catálogo)</span>
                <input type="text" bind:value={portDraft} placeholder="Ex.: ds2-sotfs-recomp" />
              </label>
              <label class="field">
                <span>Resposta pública (opcional)</span>
                <input type="text" bind:value={replyDraft} maxlength="300" placeholder="Ex.: Já está no catálogo para Android." />
              </label>
              <div class="row">
                <button type="submit" class="btn btn-primary btn-sm" disabled={busy === r.id}>Salvar{portDraft.trim() ? " como atendido" : ""}</button>
                {#if r.status !== "open"}
                  <button type="button" class="btn btn-quiet btn-sm" disabled={busy === r.id} onclick={() => patch(r, { status: "open", reply: replyDraft }, `"${r.game}" voltou para a fila.`)}>Voltar para a fila</button>
                {/if}
                <button type="button" class="btn btn-danger-quiet btn-sm" disabled={busy === r.id} onclick={() => patch(r, { status: "rejected", reply: replyDraft }, `"${r.game}" encerrado.`)}>Encerrar</button>
                <button type="button" class="btn btn-danger-quiet btn-sm" disabled={busy === r.id} onclick={() => remove(r)}>Apagar</button>
              </div>
            </form>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</section>

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: start;
    gap: var(--s-3);
  }
  .n {
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    margin-left: 4px;
  }
  .table {
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .tr {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr) auto;
    gap: var(--s-3);
    padding: var(--s-3);
    align-items: start;
  }
  .tr + .tr {
    border-top: 1px solid var(--rule);
  }
  .votes {
    font-weight: 700;
    font-size: 18px;
    text-align: center;
    font-variant-numeric: tabular-nums;
    padding-top: 2px;
  }
  .title {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-2);
    align-items: center;
    overflow-wrap: anywhere;
  }
  .meta,
  .note {
    margin: 2px 0 0;
    font-size: var(--fs-sm);
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .note {
    color: var(--ink-2);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-2);
    justify-content: end;
  }
  .editor {
    grid-column: 1 / -1;
    display: grid;
    gap: var(--s-3);
    padding: var(--s-3);
    border-radius: var(--r-md);
    background: var(--panel);
  }
  .field {
    display: grid;
    gap: 4px;
    font-size: var(--fs-sm);
    color: var(--ink-2);
  }
  .field input {
    width: 100%;
    min-height: 44px;
    padding: 10px 12px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-2);
  }
  @media (max-width: 640px) {
    .tr {
      grid-template-columns: 40px minmax(0, 1fr);
    }
    .acts {
      grid-column: 2;
      justify-content: start;
    }
  }
</style>
