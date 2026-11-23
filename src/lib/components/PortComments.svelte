<script lang="ts">
  /**
   * Comentários abertos de um port: qualquer pessoa escreve. Com conta sai o nome da conta; sem conta,
   * um apelido (sem links). Um nível de respostas. O autor (com conta) e o superadmin apagam.
   * Servidor: go-backend/handlers/comments.go. A mesma conversa aparece no site.
   */
  import { onMount } from "svelte";
  import { MessageSquare, CornerDownRight, Trash2, ShieldCheck, RefreshCw } from "lucide-svelte";
  import type { PortItem, SupportedPlatform } from "../types/ports";
  import { API_BASE_URL } from "../config";
  import { auth } from "../stores/auth";
  import { customFetch } from "../services/api";
  import { describeHardware } from "../services/hardware";
  import { PLATFORM_LABEL } from "../services/reviewsApi";
  import { fetchComments, postComment, deleteComment, formatCommentDate, type PortComment, type CommentPage } from "../services/communityApi";
  import { Badge, Button, Skeleton } from "./ui";

  export let port: PortItem;
  export let platform: SupportedPlatform;

  const NICK_KEY = "mc:comment-nick";

  let page: CommentPage | null = null;
  let status: "loading" | "ready" | "offline" = "loading";
  let body = "";
  let nickname = "";
  let hardware = "";
  let website = ""; // isca contra robôs: fica vazio
  let replyTo: PortComment | null = null;
  let sending = false;
  let error = "";
  let errorField = "";
  let sent = false;
  let confirming: number | null = null;
  let textarea: HTMLTextAreaElement;

  $: logged = !!$auth.token;
  $: isAdmin = !!$auth.user?.is_admin;

  async function load() {
    try {
      page = await fetchComments(API_BASE_URL, port.id, customFetch);
      status = "ready";
    } catch {
      status = page ? "ready" : "offline";
    }
  }

  onMount(async () => {
    try {
      nickname = localStorage.getItem(NICK_KEY) ?? "";
    } catch {
      /* sem armazenamento local */
    }
    load();
    hardware = await describeHardware().catch(() => "");
  });

  async function submit() {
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
        API_BASE_URL,
        {
          port: port.id,
          body: body.trim(),
          parentId: replyTo?.id,
          nickname: logged ? undefined : nickname.trim(),
          platform,
          hardware: hardware.trim().slice(0, 120),
          website,
        },
        customFetch,
      );
      try {
        if (!logged) localStorage.setItem(NICK_KEY, nickname.trim());
      } catch {
        /* sem armazenamento local */
      }
      body = "";
      replyTo = null;
      sent = true;
      await load();
    } catch (e) {
      error = (e as Error).message;
      errorField = (e as { field?: string }).field ?? "";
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
    if (confirming !== c.id) {
      confirming = c.id; // segundo toque confirma
      return;
    }
    confirming = null;
    try {
      await deleteComment(API_BASE_URL, c.id, customFetch);
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  const where = (c: PortComment) => [c.platform ? (PLATFORM_LABEL[c.platform] ?? c.platform) : "", c.hardware].filter(Boolean).join(" · ");
  const inputClass = "mt-1.5 w-full bg-night border rounded-md px-3 text-ink placeholder-muted focus:outline-none focus:border-action";
</script>

<section class="space-y-3" aria-labelledby="comments-title">
  <div>
    <h3 id="comments-title" class="flex items-center gap-1.5 text-sm font-semibold text-ink">
      <MessageSquare size={16} aria-hidden="true" />Comentários{#if page?.total}<span class="text-xs font-normal text-muted">{page.total}</span>{/if}
    </h3>
    <p class="text-xs text-muted mt-0.5">Dicas, configurações e como rodou no seu aparelho. Qualquer pessoa pode comentar, com ou sem conta.</p>
  </div>

  <form class="card bg-panel-2 space-y-3" on:submit|preventDefault={submit} novalidate>
    {#if replyTo}
      <p class="flex items-center gap-3 text-xs text-ink-2">
        <span>Respondendo a <strong class="font-semibold">{replyTo.author}</strong></span>
        <button type="button" class="underline text-muted hover:text-ink min-h-[32px]" on:click={() => (replyTo = null)}>Cancelar</button>
      </p>
    {/if}
    <label class="block text-xs font-medium text-ink-2">
      <span class="sr-only">Comentário</span>
      <textarea
        bind:this={textarea}
        bind:value={body}
        rows="3"
        maxlength="1500"
        class="{inputClass} py-2 mt-0 {errorField === 'body' ? 'border-danger' : 'border-rule'}"
        placeholder={replyTo ? "Sua resposta…" : "Rodou? Com que configuração?"}
        aria-invalid={errorField === "body"}
      ></textarea>
    </label>
    <div class="grid gap-3 sm:grid-cols-2">
      {#if !logged}
        <label class="block text-xs font-medium text-ink-2">
          Apelido
          <input
            type="text"
            maxlength="30"
            autocomplete="nickname"
            placeholder="Como você quer assinar"
            class="{inputClass} h-11 {errorField === 'nickname' ? 'border-danger' : 'border-rule'}"
            aria-invalid={errorField === "nickname"}
            bind:value={nickname}
          />
        </label>
      {/if}
      <label class="block text-xs font-medium text-ink-2">
        Aparelho (opcional)
        <input type="text" maxlength="120" class="{inputClass} h-11 border-rule" bind:value={hardware} />
      </label>
    </div>
    <!-- isca para robôs: fora da tela e fora da navegação por teclado -->
    <div class="absolute -left-[9999px] w-px h-px overflow-hidden" aria-hidden="true">
      <label>Site <input type="text" tabindex="-1" autocomplete="off" bind:value={website} /></label>
    </div>
    {#if error}<p class="text-xs text-danger-ink" role="alert">{error}</p>{/if}
    {#if sent}<p class="text-xs text-success-ink" role="status">Comentário publicado.</p>{/if}
    <div class="flex items-center justify-between gap-3 flex-wrap">
      <p class="text-[11px] text-faint">
        {#if logged}Comentando como {$auth.user?.name || "sua conta"}.{:else}Sem conta, links não são aceitos.{/if}
      </p>
      <Button type="submit" size="sm" loading={sending}>{replyTo ? "Responder" : "Comentar"}</Button>
    </div>
  </form>

  {#if status === "loading"}
    <Skeleton class="h-16" />
  {:else if status === "offline"}
    <div class="flex items-center justify-between gap-2 text-xs text-muted">
      <span>Não deu para carregar os comentários agora.</span>
      <Button variant="ghost" size="sm" icon={RefreshCw} on:click={load}>Tentar de novo</Button>
    </div>
  {:else if !page?.items.length}
    <p class="text-xs text-muted">Ninguém comentou ainda. Seja a primeira pessoa a contar como rodou.</p>
  {:else}
    <ul class="divide-y divide-rule border border-rule rounded-md" aria-label="Comentários">
      {#each page.items as c (c.id)}
        <li>
          {#each [c, ...(c.replies ?? [])] as m, i (m.id)}
            <article class="p-3 space-y-1.5 {i ? 'ml-4 border-l-2 border-rule' : ''}">
              <div class="flex items-baseline justify-between gap-x-3 gap-y-0.5 flex-wrap">
                <p class="text-xs text-ink-2">
                  <strong class="font-semibold text-ink">{m.author}</strong>
                  {#if m.admin}<span class="ml-1 align-middle"><Badge variant="success" icon={ShieldCheck}>Equipe</Badge></span>{:else if m.guest}<span class="text-faint"> · visitante</span>{/if}
                  <span class="text-muted"> · {formatCommentDate(m.createdAt)}</span>
                </p>
                {#if where(m)}<p class="text-[11px] text-muted">{where(m)}</p>{/if}
              </div>
              <p class="text-xs text-ink-2 leading-relaxed whitespace-pre-line break-words">{m.body}</p>
              <div class="flex gap-3">
                <button type="button" class="inline-flex items-center gap-1 min-h-[36px] text-[11px] text-muted hover:text-ink" on:click={() => reply(m)}>
                  <CornerDownRight size={13} aria-hidden="true" />Responder
                </button>
                {#if m.mine || isAdmin}
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 min-h-[36px] text-[11px] {confirming === m.id ? 'text-danger-ink font-semibold' : 'text-muted hover:text-danger-ink'}"
                    on:click={() => remove(m)}
                    on:blur={() => confirming === m.id && (confirming = null)}
                  >
                    <Trash2 size={13} aria-hidden="true" />{confirming === m.id ? "Toque de novo para apagar" : "Apagar"}
                  </button>
                {/if}
              </div>
            </article>
          {/each}
        </li>
      {/each}
    </ul>
    {#if page.threads > page.items.length}<p class="text-[11px] text-faint">Mostrando as {page.items.length} conversas mais recentes de {page.threads}.</p>{/if}
  {/if}
</section>
