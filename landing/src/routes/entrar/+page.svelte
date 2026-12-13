<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { login, register, restore, session, ERROR_TEXT } from "$lib/session";
  import Modal from "$lib/components/Modal.svelte";
  import TermsContent, { TERMS_UPDATED } from "$lib/components/TermsContent.svelte";
  import ScrollText from "lucide-svelte/icons/scroll-text";
  import ArrowDown from "lucide-svelte/icons/arrow-down";
  import Check from "lucide-svelte/icons/check";

  let mode = $state<"entrar" | "cadastro">("entrar");
  let name = $state("");
  let email = $state("");
  let password = $state("");
  /** Cadastro: os termos abrem num modal obrigatório e só dá para aceitar depois de rolar até o fim. */
  let termsOpen = $state(false);
  let readToEnd = $state(false);
  let termsEnd = $state<HTMLElement>();
  let busy = $state(false);
  let error = $state("");
  let next = "/conta/";

  onMount(async () => {
    const q = new URLSearchParams(location.search);
    if (q.get("modo") === "cadastro") mode = "cadastro";
    const n = q.get("next");
    if (n && n.startsWith("/") && !n.startsWith("//")) next = n;
    await restore();
    if ($session.status === "user") goto(next);
  });

  // O fim do texto entrou na área visível do modal (o observador considera o recorte da rolagem).
  $effect(() => {
    if (!termsOpen || !termsEnd) return;
    const io = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) readToEnd = true;
    });
    io.observe(termsEnd);
    return () => io.disconnect();
  });

  function scrollToEnd() {
    termsEnd?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "end" });
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    if (mode === "cadastro") {
      readToEnd = false;
      termsOpen = true;
      return;
    }
    await run(() => login(email.trim(), password));
  }

  async function acceptAndCreate() {
    if (!readToEnd) return;
    await run(() => register({ name: name.trim(), email: email.trim(), password }));
  }

  async function run(action: () => Promise<unknown>) {
    busy = true;
    try {
      await action();
      termsOpen = false;
      goto(next);
    } catch (err) {
      const m = (err as Error).message;
      error = ERROR_TEXT[m] ?? m;
      termsOpen = false;
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head>
  <title>{mode === "entrar" ? "Entrar" : "Criar conta"} | MemoryCard.cloud</title>
  <meta name="robots" content="noindex" />
</svelte:head>

<div class="wrap page">
  <section class="card card-lg box" aria-labelledby="auth-title">
    <div class="segmented tabs" role="tablist" aria-label="Acesso">
      <button class="chip" role="tab" aria-selected={mode === "entrar"} onclick={() => ((mode = "entrar"), (error = ""))}>Entrar</button>
      <button class="chip" role="tab" aria-selected={mode === "cadastro"} onclick={() => ((mode = "cadastro"), (error = ""))}>Criar conta</button>
    </div>
    <h1 id="auth-title">{mode === "entrar" ? "Entrar na sua conta" : "Criar conta grátis"}</h1>
    <p class="muted small">A mesma conta do app: saves na nuvem, plano e aparelhos conectados.</p>

    <form class="stack" onsubmit={submit}>
      {#if mode === "cadastro"}
        <label class="field">
          <span>Nome</span>
          <input autocomplete="name" required bind:value={name} />
        </label>
      {/if}
      <label class="field">
        <span>E-mail</span>
        <input type="email" autocomplete="email" required bind:value={email} />
      </label>
      <label class="field">
        <span>Senha</span>
        <input type="password" autocomplete={mode === "entrar" ? "current-password" : "new-password"} minlength={mode === "cadastro" ? 8 : undefined} required bind:value={password} />
      </label>
      {#if mode === "cadastro"}
        <p class="check-note">
          <ScrollText size={16} aria-hidden="true" />
          <span>Antes de criar a conta, você lê e aceita os <a href="/termos/" target="_blank" rel="noopener">Termos de uso</a> e a
            <a href="/privacidade/" target="_blank" rel="noopener">Política de privacidade</a>.</span>
        </p>
      {/if}
      {#if error}<p class="notice notice-warn" role="alert">{error}</p>{/if}
      <button class="btn btn-primary btn-block" type="submit" disabled={busy}>
        {busy ? "Aguarde…" : mode === "entrar" ? "Entrar" : "Criar conta"}
      </button>
    </form>
  </section>
</div>

<Modal bind:open={termsOpen} title="Termos de uso" size="sm" dismissible={!busy}>
  <p class="terms-meta muted small">Atualizado em {TERMS_UPDATED}. Leia até o final para aceitar.</p>
  <TermsContent level={3} newTab />
  <p class="terms-meta small">
    Ao aceitar, você também concorda com a <a href="/privacidade/" target="_blank" rel="noopener">Política de privacidade</a>.
  </p>
  <span class="terms-end" bind:this={termsEnd} aria-hidden="true"></span>
  {#snippet actions()}
    <div class="terms-actions">
      <p class="terms-status small" aria-live="polite">
        {#if readToEnd}
          <Check size={16} aria-hidden="true" /> Você chegou ao final.
        {:else}
          Role até o final dos termos para liberar o aceite.
        {/if}
      </p>
      <div class="terms-buttons">
        <button type="button" class="btn btn-quiet" onclick={() => (termsOpen = false)} disabled={busy}>Cancelar</button>
        {#if readToEnd}
          <button type="button" class="btn btn-primary" onclick={acceptAndCreate} disabled={busy}>
            {busy ? "Criando conta…" : "Aceitar e criar conta"}
          </button>
        {:else}
          <button type="button" class="btn btn-quiet" onclick={scrollToEnd}><ArrowDown size={16} aria-hidden="true" /> Ir para o final</button>
          <button type="button" class="btn btn-primary" disabled aria-disabled="true" title="Role até o final dos termos">Aceitar e criar conta</button>
        {/if}
      </div>
    </div>
  {/snippet}
</Modal>

<style>
  .page {
    padding-top: var(--s-10);
    display: grid;
    justify-items: center;
  }
  .box {
    width: min(440px, 100%);
    display: grid;
    gap: var(--s-3);
  }
  .tabs {
    justify-self: start;
    margin-bottom: var(--s-2);
  }
  h1 {
    font-size: 26px;
  }
  form {
    margin-top: var(--s-3);
  }
  .field {
    display: grid;
    gap: 6px;
    font-size: 14px;
    color: var(--ink-2);
  }
  .field input {
    height: 44px;
    padding: 0 var(--s-3);
    border-radius: var(--r-md);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
  }
  .field input:focus {
    outline: none;
    border-color: var(--action);
  }
  .check-note {
    display: grid;
    grid-template-columns: 16px 1fr;
    gap: var(--s-2);
    margin: 0;
    font-size: var(--fs-sm);
    color: var(--muted);
  }
  .check-note :global(svg) {
    margin-top: 3px;
  }
  .check-note a,
  .terms-meta a {
    color: var(--ink-2);
  }
  .terms-meta {
    margin: 0;
  }
  .terms-end {
    display: block;
    height: 1px;
  }
  .terms-actions {
    display: grid;
    gap: var(--s-3);
    width: 100%;
  }
  .terms-status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    color: var(--muted);
  }
  .terms-buttons {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--s-2);
  }
  .terms-buttons .btn[disabled] {
    cursor: not-allowed;
  }
  form button[disabled] {
    opacity: 0.6;
    cursor: progress;
  }
</style>
