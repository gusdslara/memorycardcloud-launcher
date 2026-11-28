<script lang="ts">
  /**
   * Pedidos de jogos: quem joga pede o port de um jogo (opcionalmente para um sistema), os outros votam
   * e o robô caçador procura no GitHub os mais pedidos sozinho. Servidor: go-backend/handlers/game_requests.go.
   * Sem conta funciona (como os comentários): isca para robôs, sem links e limite por endereço.
   */
  import { get } from "svelte/store";
  import { session } from "$lib/session";
  import { API_BASE, PLATFORM_NAME, PLATFORMS, detectPlatform, type SupportedPlatform } from "$lib/site";
  import { allPorts, consoleLabel } from "$lib/catalog";
  import Radar from "lucide-svelte/icons/radar";
  import ThumbsUp from "lucide-svelte/icons/thumbs-up";
  import Search from "lucide-svelte/icons/search";
  import Send from "lucide-svelte/icons/send";
  import Gamepad2 from "lucide-svelte/icons/gamepad-2";

  type Status = "open" | "searching" | "found" | "not_found" | "done" | "rejected";
  interface GameRequest {
    id: number;
    game: string;
    platform: SupportedPlatform | "";
    console: string;
    note: string;
    votes: number;
    status: Status;
    portId?: string;
    reply?: string;
    huntedAt?: string;
    huntCount: number;
    candidates: number;
    voted?: boolean;
    createdAt: string;
  }

  const CONSOLES = [
    "Xbox 360", "Xbox", "Nintendo Switch", "Nintendo 64", "GameCube / Wii", "Wii U", "PlayStation 1", "PlayStation 2",
    "PlayStation 3", "PlayStation 4", "PlayStation 5", "PlayStation Portable", "Nintendo DS / 3DS", "Game Boy / GBA",
    "Super Nintendo", "NES", "Sega Genesis / CD", "Dreamcast / Saturn", "Arcade", "PC / Retro", "Outros",
  ];
  const STATUS: Record<Status, { label: string; tone: string; hint: string }> = {
    open: { label: "Na fila do robô", tone: "", hint: "O robô caçador procura os mais votados primeiro." },
    searching: { label: "Procurando agora", tone: "badge-warn", hint: "O robô está olhando o GitHub neste momento." },
    found: { label: "Achamos candidatos", tone: "badge-success", hint: "Há projetos com build; a equipe está conferindo antes de publicar." },
    not_found: { label: "Nada com build ainda", tone: "", hint: "Ninguém publicou um port jogável ainda. O robô procura de novo a cada 3 dias." },
    done: { label: "Disponível", tone: "badge-success", hint: "Já está no catálogo." },
    rejected: { label: "Encerrado", tone: "badge-danger", hint: "" },
  };
  const TABS = [
    { id: "active", label: "Mais pedidos" },
    { id: "found", label: "Com candidatos" },
    { id: "done", label: "Atendidos" },
  ] as const;

  let tab = $state<(typeof TABS)[number]["id"]>("active");
  let items = $state<GameRequest[]>([]);
  let status = $state<"loading" | "ready" | "offline">("loading");
  let filter = $state("");

  let game = $state("");
  let platform = $state<SupportedPlatform | "">("");
  let consoleName = $state("");
  let note = $state("");
  let website = $state(""); // isca
  let sending = $state(false);
  let error = $state("");
  let done = $state<{ created: boolean; game: string } | null>(null);
  let voting = $state<number | null>(null);

  $effect.pre(() => {
    const p = detectPlatform();
    platform = p === "android" || p === "ios" ? p : "";
  });

  /** fetch com o token da sessão quando há uma (visitante vai sem). */
  function send(path: string, init: RequestInit = {}) {
    const token = get(session).token;
    const headers = new Headers(init.headers);
    if (token) headers.set("Authorization", `Bearer ${token}`);
    if (init.body) headers.set("Content-Type", "application/json");
    return fetch(`${API_BASE}${path}`, { ...init, headers, credentials: "include" });
  }

  async function load() {
    try {
      const r = await send(`/game-requests?status=${tab}&limit=200`);
      if (!r.ok) throw new Error(String(r.status));
      items = (await r.json()).items ?? [];
      status = "ready";
    } catch {
      status = "offline";
    }
  }
  $effect(() => {
    void tab;
    void $session.status; // depois do login, "voted" muda
    load();
  });

  const norm = (s: string) =>
    s
      .toLowerCase()
      .normalize("NFD")
      .replace(/[̀-ͯ]/g, "")
      .replace(/\b(ii|iii|iv)\b/g, (m) => ({ ii: "2", iii: "3", iv: "4" })[m as "ii"] ?? m)
      .replace(/[^a-z0-9]+/g, " ")
      .trim();

  // Antes de pedir: talvez já exista
  const existing = $derived.by(() => {
    const q = norm(game);
    if (q.length < 3) return [];
    const words = q.split(" ");
    const seen = new Set<string>();
    return allPorts
      .filter((p) => {
        const t = norm(`${p.projectName} ${p.name}`);
        return words.every((w) => t.includes(w));
      })
      .filter((p) => (seen.has(p.projectName) ? false : (seen.add(p.projectName), true)))
      .slice(0, 4);
  });
  const similar = $derived.by(() => {
    const q = norm(game);
    if (q.length < 3) return [];
    return items.filter((r) => norm(r.game).includes(q) || q.includes(norm(r.game))).slice(0, 3);
  });

  const shown = $derived.by(() => {
    const q = norm(filter);
    return q ? items.filter((r) => norm(r.game).includes(q)) : items;
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    done = null;
    if (game.trim().length < 2) {
      error = "Diga o nome do jogo.";
      return;
    }
    sending = true;
    try {
      const r = await send("/game-requests", {
        method: "POST",
        body: JSON.stringify({ game: game.trim(), platform, console: consoleName, note: note.trim(), website }),
      });
      const body = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(body.message || "Não deu para enviar o pedido agora.");
      done = { created: !!body.created, game: body.request?.game ?? game };
      game = "";
      note = "";
      if (tab !== "active") tab = "active";
      else await load();
    } catch (err) {
      error = (err as Error).message;
    } finally {
      sending = false;
    }
  }

  async function vote(r: GameRequest) {
    if (r.voted) return;
    voting = r.id;
    try {
      const res = await send(`/game-requests/${r.id}/vote`, { method: "POST" });
      if (res.ok) {
        const v = await res.json();
        items = items.map((x) => (x.id === r.id ? { ...x, votes: v.votes, voted: true, status: v.status } : x));
      }
    } finally {
      voting = null;
    }
  }

  const where = (r: GameRequest) => [r.platform ? PLATFORM_NAME[r.platform] : "Qualquer sistema", r.console ? consoleLabel(r.console) : ""].filter(Boolean).join(" · ");
  const dateFmt = new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "short" });
</script>

<svelte:head>
  <title>Pedir um port | MemoryCard.cloud</title>
  <meta name="description" content="Peça o port, recomp ou decomp de um jogo para Android, iPhone, Windows, Linux ou macOS. O robô caçador do MemoryCard procura no GitHub os jogos mais pedidos." />
</svelte:head>

<div class="wrap stack page">
  <header class="stack-sm">
    <p class="eyebrow"><Radar size={14} aria-hidden="true" /> Robô caçador de ports</p>
    <h1>Peça um port</h1>
    <p class="lead muted">
      Diga qual jogo você quer jogar e em qual sistema. O robô caçador procura no GitHub os mais pedidos, confere se existe uma build de verdade
      (APK, EXE, AppImage) e a equipe publica no catálogo.
    </p>
  </header>

  <div class="grid">
    <form class="card card-lg form" onsubmit={submit} novalidate aria-labelledby="ask-title">
      <h2 id="ask-title" class="section-title"><Gamepad2 size={20} aria-hidden="true" /> Qual jogo?</h2>
      <label class="field">
        <span>Nome do jogo</span>
        <input type="text" bind:value={game} maxlength="120" placeholder="Ex.: Dark Souls II, Black Ops 3" autocomplete="off" aria-invalid={!!error && game.trim().length < 2} />
      </label>
      {#if existing.length}
        <div class="notice notice-success hint" role="status">
          <p>Talvez já exista:</p>
          <ul>
            {#each existing as p (p.id)}
              <li><a href={`/ports/${p.id}/`}>{p.projectName}</a> <span class="faint">({p.supportedOs.map((o) => PLATFORM_NAME[o] ?? o).join(", ")})</span></li>
            {/each}
          </ul>
        </div>
      {/if}
      {#if similar.length}
        <div class="notice hint">
          <p>Já pediram parecido; vote em vez de pedir de novo:</p>
          <ul>
            {#each similar as r (r.id)}
              <li>
                {r.game} <span class="faint">({where(r)})</span>
                <button type="button" class="act" disabled={r.voted || voting === r.id} onclick={() => vote(r)}>{r.voted ? "Votado" : "Votar"}</button>
              </li>
            {/each}
          </ul>
        </div>
      {/if}
      <div class="row">
        <label class="field">
          <span>Sistema onde quer jogar</span>
          <select bind:value={platform}>
            <option value="">Qualquer</option>
            {#each PLATFORMS as p (p)}<option value={p}>{PLATFORM_NAME[p]}</option>{/each}
          </select>
        </label>
        <label class="field">
          <span>Console de origem (opcional)</span>
          <select bind:value={consoleName}>
            <option value="">Não sei</option>
            {#each CONSOLES as c (c)}<option value={c}>{consoleLabel(c)}</option>{/each}
          </select>
        </label>
      </div>
      <label class="field">
        <span>Observação (opcional)</span>
        <textarea bind:value={note} rows="2" maxlength="500" placeholder="Versão, região, o que você já tentou…"></textarea>
      </label>
      <div class="hp" aria-hidden="true">
        <label>Site <input type="text" tabindex="-1" autocomplete="off" bind:value={website} /></label>
      </div>
      {#if error}<p class="notice notice-danger" role="alert">{error}</p>{/if}
      {#if done}
        <p class="notice notice-success" role="status">
          {done.created ? `Pedido de ${done.game} registrado. O robô vai procurar.` : `Alguém já tinha pedido ${done.game}: contamos o seu voto.`}
        </p>
      {/if}
      <div class="submit">
        <button type="submit" class="btn btn-primary" disabled={sending} aria-busy={sending}>
          <Send size={16} aria-hidden="true" /> {sending ? "Enviando…" : "Pedir"}
        </button>
        <span class="fine">Sem conta funciona. Só ports não oficiais com código aberto; não pedimos nem fornecemos jogos.</span>
      </div>
    </form>

    <section class="stack-sm list" aria-labelledby="list-title">
      <h2 id="list-title" class="sr-only">Pedidos</h2>
      <div class="list-head">
        <div class="segmented" role="tablist" aria-label="Pedidos">
          {#each TABS as t (t.id)}
            <button class="chip" role="tab" aria-selected={tab === t.id} onclick={() => (tab = t.id)}>{t.label}</button>
          {/each}
        </div>
        <label class="search">
          <Search size={16} aria-hidden="true" />
          <span class="sr-only">Filtrar pedidos</span>
          <input type="search" bind:value={filter} placeholder="Filtrar" />
        </label>
      </div>

      {#if status === "loading"}
        <div class="card skeleton" aria-busy="true" aria-label="Carregando"></div>
      {:else if status === "offline"}
        <div class="card stack-sm">
          <p>Não deu para carregar os pedidos agora.</p>
          <div><button class="btn btn-quiet btn-sm" onclick={load}>Tentar de novo</button></div>
        </div>
      {:else if !shown.length}
        <p class="muted">{filter ? "Nenhum pedido com esse nome." : tab === "active" ? "Nenhum pedido ainda. Seja a primeira pessoa a pedir." : "Nada aqui ainda."}</p>
      {:else}
        <ol class="reqs">
          {#each shown as r (r.id)}
            <li class="req">
              <div class="votes">
                <button
                  type="button"
                  class="vote"
                  class:on={r.voted}
                  aria-pressed={!!r.voted}
                  disabled={r.voted || voting === r.id || r.status === "done" || r.status === "rejected"}
                  onclick={() => vote(r)}
                  title={r.voted ? "Você já votou" : "Eu também quero"}
                >
                  <ThumbsUp size={16} aria-hidden="true" />
                  <span class="n">{r.votes}</span>
                  <span class="sr-only">{r.voted ? "votos, você já votou" : "votos: votar"}</span>
                </button>
              </div>
              <div class="body">
                <p class="title">
                  {#if r.status === "done" && r.portId}<a href={`/ports/${r.portId}/`}>{r.game}</a>{:else}<strong>{r.game}</strong>{/if}
                  <span class={`badge ${STATUS[r.status].tone}`} title={STATUS[r.status].hint}>{STATUS[r.status].label}</span>
                </p>
                <p class="meta">
                  {where(r)}
                  {#if r.huntedAt}<span> · procurado em {dateFmt.format(new Date(r.huntedAt))}</span>{/if}
                  {#if r.status === "found" && r.candidates}<span> · {r.candidates} {r.candidates === 1 ? "projeto" : "projetos"} em análise</span>{/if}
                </p>
                {#if r.note}<p class="note">{r.note}</p>{/if}
                {#if r.reply}<p class="reply"><strong>Equipe:</strong> {r.reply}</p>{/if}
              </div>
            </li>
          {/each}
        </ol>
      {/if}
    </section>
  </div>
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
  .grid {
    display: grid;
    gap: var(--s-5, 24px);
    align-items: start;
  }
  @media (min-width: 960px) {
    .grid {
      grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
    }
    .form {
      position: sticky;
      top: 88px;
    }
  }
  .section-title {
    display: flex;
    align-items: center;
    gap: var(--s-2);
  }
  .form {
    display: grid;
    gap: var(--s-3);
  }
  .field {
    display: grid;
    gap: 4px;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    min-width: 0;
    flex: 1 1 180px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-3);
  }
  textarea,
  input[type="text"],
  input[type="search"],
  select {
    width: 100%;
    min-height: 44px;
    padding: 10px 12px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 15px;
  }
  textarea {
    resize: vertical;
    line-height: 1.5;
  }
  textarea:focus-visible,
  input:focus-visible,
  select:focus-visible {
    outline: 2px solid var(--action);
    outline-offset: 1px;
  }
  [aria-invalid="true"] {
    border-color: var(--danger-ink);
  }
  .hint {
    display: block;
  }
  .hint p {
    margin: 0 0 4px;
  }
  .hint ul {
    margin: 0;
    padding-left: 18px;
    display: grid;
    gap: 4px;
  }
  .hp {
    position: absolute;
    left: -9999px;
    width: 1px;
    height: 1px;
    overflow: hidden;
  }
  .submit {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-3);
  }
  .submit .btn {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
  }
  .act {
    margin-left: 6px;
    background: none;
    border: 1px solid var(--rule);
    border-radius: var(--r-sm);
    color: var(--ink);
    font: inherit;
    font-size: var(--fs-sm);
    padding: 2px 10px;
    min-height: 32px;
    cursor: pointer;
  }
  .act:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .list-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s-3);
  }
  .search {
    position: relative;
    display: flex;
    align-items: center;
    flex: 0 1 220px;
    color: var(--muted);
  }
  .search :global(svg) {
    position: absolute;
    left: 12px;
    pointer-events: none;
  }
  .search input {
    padding-left: 36px;
  }
  .reqs {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .req {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--s-3);
    padding: var(--s-3) var(--s-4);
  }
  .req + .req {
    border-top: 1px solid var(--rule);
  }
  .vote {
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 52px;
    min-height: 52px;
    padding: 6px;
    border-radius: var(--r-md);
    border: 1px solid var(--rule);
    background: var(--panel);
    color: var(--ink-2);
    font: inherit;
    cursor: pointer;
    transition:
      border-color 0.15s ease,
      color 0.15s ease,
      transform 0.1s ease;
  }
  .vote:hover:not(:disabled) {
    border-color: var(--action);
    color: var(--ink);
  }
  .vote:active:not(:disabled) {
    transform: scale(0.96);
  }
  .vote:focus-visible {
    outline: 2px solid var(--action);
    outline-offset: 2px;
  }
  .vote.on {
    border-color: var(--action);
    color: var(--action);
  }
  .vote:disabled:not(.on) {
    opacity: 0.6;
    cursor: default;
  }
  .vote .n {
    font-weight: 700;
    font-size: 15px;
    font-variant-numeric: tabular-nums;
  }
  .title {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2);
    overflow-wrap: anywhere;
  }
  .meta,
  .note,
  .reply {
    margin: 2px 0 0;
    font-size: var(--fs-sm);
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .note {
    color: var(--ink-2);
  }
  .faint {
    color: var(--muted);
  }
  .skeleton {
    height: 240px;
    animation: pulse 1.2s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.55;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .skeleton,
    .vote {
      animation: none;
      transition: none;
    }
  }
</style>
