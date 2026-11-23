<script lang="ts">
  /**
   * Comentários abertos de um port: qualquer pessoa escreve. Com conta sai o nome da conta; sem conta,
   * um apelido (sem links). Um nível de respostas. O autor (com conta) e o superadmin apagam.
   * Servidor: go-backend/handlers/comments.go.
   */
  import { get } from "svelte/store";
  import { session, api } from "$lib/session";
  import { API_BASE, detectPlatform, PLATFORM_NAME } from "$lib/site";
  import { fetchComments, postComment, formatCommentDate, type PortComment, type CommentPage } from "$shared/services/communityApi.ts";
  import MessageSquare from "lucide-svelte/icons/message-square";
  import CornerDownRight from "lucide-svelte/icons/corner-down-right";
  import Trash2 from "lucide-svelte/icons/trash-2";
  import ShieldCheck from "lucide-svelte/icons/shield-check";

  let { portId, portName }: { portId: string; portName: string } = $props();

  const NICK_KEY = "mc:comment-nick";
  const HW_KEY = "mc:comment-hw";

  let page = $state<CommentPage | null>(null);
  let status = $state<"loading" | "ready" | "offline">("loading");
  let body = $state("");
  let nickname = $state("");
  let hardware = $state("");
  let platform = $state("");
  let website = $state(""); // isca: fica vazio
  let replyTo = $state<PortComment | null>(null);
  let sending = $state(false);
  let error = $state("");
  let errorField = $state("");
  let sent = $state(false);
  let textarea = $state<HTMLTextAreaElement | null>(null);

  const logged = $derived($session.status === "user");
  const isAdmin = $derived(!!$session.user?.is_admin);

  /** fetch com o token da sessão, quando há uma (visitante vai sem). */
  const send = (url: string, init: RequestInit = {}) => {
    const token = get(session).token;
    const headers = new Headers(init.headers);
    if (token) headers.set("Authorization", `Bearer ${token}`);
    return fetch(url, { ...init, headers, credentials: "include" });
  };

  $effect.pre(() => {
    platform = detectPlatform();
    try {
      nickname = localStorage.getItem(NICK_KEY) ?? "";
      hardware = localStorage.getItem(HW_KEY) ?? "";
    } catch {
      /* sem armazenamento local */
    }
  });

  async function load() {
    try {
      page = await fetchComments(API_BASE, portId, send);
      status = "ready";
    } catch {
      status = "offline";
    }
  }

  $effect(() => {
    void portId;
    void $session.status; // depois do login, "mine" muda
    status = page ? status : "loading";
    load();
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    errorField = "";
    sent = false;
    if (body.trim().length < 2) {
      error = "Escreva o comentário.";
      errorField = "body";
      return;
    }
    if (!logged && nickname.trim().length < 2) {
      error = "Escolha um apelido para assinar o comentário.";
      errorField = "nickname";
      return;
    }
    sending = true;
    try {
      await postComment(
        API_BASE,
        { port: portId, body: body.trim(), parentId: replyTo?.id, nickname: logged ? undefined : nickname.trim(), platform, hardware: hardware.trim(), website },
        send,
      );
      try {
        if (!logged) localStorage.setItem(NICK_KEY, nickname.trim());
        localStorage.setItem(HW_KEY, hardware.trim());
      } catch {
        /* sem armazenamento local */
      }
      body = "";
      replyTo = null;
      sent = true;
      await load();
    } catch (err) {
      error = (err as Error).message;
      errorField = (err as { field?: string }).field ?? "";
    } finally {
      sending = false;
    }
  }

  function reply(c: PortComment) {
    replyTo = c;
    sent = false;
    textarea?.focus();
    textarea?.scrollIntoView({ block: "center", behavior: "smooth" });
  }

  async function remove(c: PortComment) {
    if (!confirm(c.replies?.length ? "Apagar este comentário e as respostas dele?" : "Apagar este comentário?")) return;
    try {
      await api(`/comments/${c.id}`, { method: "DELETE" });
      await load();
    } catch (err) {
      error = (err as Error).message;
    }
  }

  const where = (c: PortComment) => [c.platform ? (PLATFORM_NAME[c.platform as keyof typeof PLATFORM_NAME] ?? c.platform) : "", c.hardware].filter(Boolean).join(" · ");
</script>

{#snippet comment(c: PortComment, isReply: boolean)}
  <article class="c" class:reply={isReply}>
    <header class="top">
      <p class="who">
        <strong>{c.author}</strong>
        {#if c.admin}<span class="badge badge-success role"><ShieldCheck size={12} aria-hidden="true" /> Equipe</span>{:else if c.guest}<span class="faint"> · visitante</span>{/if}
        <span class="muted"> · <time datetime={c.createdAt}>{formatCommentDate(c.createdAt)}</time></span>
      </p>
      {#if where(c)}<p class="where">{where(c)}</p>{/if}
    </header>
    <p class="body">{c.body}</p>
    <div class="acts">
      <button type="button" class="act" onclick={() => reply(c)}><CornerDownRight size={14} aria-hidden="true" /> Responder</button>
      {#if c.mine || isAdmin}
        <button type="button" class="act danger" onclick={() => remove(c)}><Trash2 size={14} aria-hidden="true" /> Apagar</button>
      {/if}
    </div>
  </article>
{/snippet}

<section class="stack-sm" aria-labelledby="comments-title">
  <h2 id="comments-title" class="section-title">
    <MessageSquare size={20} aria-hidden="true" /> Comentários{#if page?.total}<span class="count">{page.total}</span>{/if}
  </h2>
  <p class="muted small">Dicas, configurações e como {portName} rodou no seu aparelho. Qualquer pessoa pode comentar, com ou sem conta.</p>

  <form class="form card" onsubmit={submit} novalidate>
    {#if replyTo}
      <p class="replying">
        Respondendo a <strong>{replyTo.author}</strong>
        <button type="button" class="act" onclick={() => (replyTo = null)}>Cancelar</button>
      </p>
    {/if}
    <label class="field">
      <span class="sr-only">Comentário</span>
      <textarea
        bind:this={textarea}
        bind:value={body}
        rows="3"
        maxlength="1500"
        placeholder={replyTo ? "Sua resposta…" : "Rodou? Em qual aparelho, com que configuração?"}
        aria-invalid={errorField === "body"}
      ></textarea>
    </label>
    <div class="row">
      {#if !logged}
        <label class="field">
          <span>Apelido</span>
          <input type="text" bind:value={nickname} maxlength="30" autocomplete="nickname" placeholder="Como você quer assinar" aria-invalid={errorField === "nickname"} />
        </label>
      {/if}
      <label class="field">
        <span>Aparelho ou chipset (opcional)</span>
        <input type="text" bind:value={hardware} maxlength="120" placeholder="Ex.: Galaxy S24, Snapdragon 8 Gen 3" />
      </label>
      <label class="field narrow">
        <span>Sistema</span>
        <select bind:value={platform}>
          <option value="">Não dizer</option>
          {#each Object.entries(PLATFORM_NAME) as [id, name] (id)}<option value={id}>{name}</option>{/each}
        </select>
      </label>
    </div>
    <!-- isca para robôs: fora da tela e fora da navegação por teclado -->
    <div class="hp" aria-hidden="true">
      <label>Site <input type="text" tabindex="-1" autocomplete="off" bind:value={website} /></label>
    </div>
    {#if error}<p class="notice notice-danger" role="alert">{error}</p>{/if}
    {#if sent}<p class="notice notice-success" role="status">Comentário publicado.</p>{/if}
    <div class="submit">
      <button type="submit" class="btn btn-primary btn-sm" disabled={sending} aria-busy={sending}>{sending ? "Enviando…" : replyTo ? "Responder" : "Comentar"}</button>
      <span class="fine">
        {#if logged}Comentando como {$session.user?.name || "sua conta"}.{:else}Sem conta, links não são aceitos. <a href="/entrar/">Entrar</a> para postar links e apagar os seus comentários.{/if}
      </span>
    </div>
  </form>

  {#if status === "loading"}
    <div class="card skeleton" aria-hidden="true"></div>
  {:else if status === "offline"}
    <p class="muted">Não deu para carregar os comentários agora.</p>
  {:else if !page?.items.length}
    <p class="muted">Ninguém comentou ainda. Seja a primeira pessoa a contar como rodou.</p>
  {:else}
    <ul class="threads" aria-label="Comentários">
      {#each page.items as c (c.id)}
        <li class="thread">
          {@render comment(c, false)}
          {#if c.replies?.length}
            <ul class="replies" aria-label="Respostas">
              {#each c.replies as r (r.id)}<li>{@render comment(r, true)}</li>{/each}
            </ul>
          {/if}
        </li>
      {/each}
    </ul>
    {#if page.threads > page.items.length}<p class="fine">Mostrando as {page.items.length} conversas mais recentes de {page.threads}.</p>{/if}
  {/if}
</section>

<style>
  .section-title {
    display: flex;
    align-items: center;
    gap: var(--s-2);
  }
  .count {
    font-size: var(--fs-sm);
    font-family: var(--body);
    font-weight: 500;
    color: var(--muted);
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
    flex: 1 1 200px;
  }
  .field.narrow {
    flex: 0 1 150px;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s-3);
  }
  textarea,
  input[type="text"],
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
  [aria-invalid="true"] {
    border-color: var(--danger-ink);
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
  .replying {
    margin: 0;
    display: flex;
    align-items: center;
    gap: var(--s-3);
    font-size: var(--fs-sm);
    color: var(--ink-2);
  }
  .skeleton {
    height: 88px;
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
  .threads,
  .replies {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .threads {
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .thread + .thread {
    border-top: 1px solid var(--rule);
  }
  .replies {
    margin-left: var(--s-4);
    border-left: 2px solid var(--rule);
  }
  .c {
    display: grid;
    gap: var(--s-1);
    padding: var(--s-3) var(--s-4);
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 2px var(--s-3);
  }
  .who,
  .where,
  .body {
    margin: 0;
    font-size: var(--fs-sm);
  }
  .who strong {
    color: var(--ink);
  }
  .role {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-left: 6px;
    vertical-align: middle;
  }
  .where {
    color: var(--muted);
    font-size: var(--fs-xs);
  }
  .body {
    color: var(--ink-2);
    white-space: pre-line;
    overflow-wrap: anywhere;
    font-size: 15px;
  }
  .faint {
    color: var(--faint);
  }
  .acts {
    display: flex;
    gap: var(--s-3);
  }
  .act {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 44px;
    padding: 0 4px;
    background: none;
    border: 0;
    color: var(--muted);
    font: inherit;
    font-size: var(--fs-xs);
    cursor: pointer;
  }
  .act:hover {
    color: var(--ink);
  }
  .act.danger:hover {
    color: var(--danger-ink);
  }
</style>
