<script lang="ts">
  /** Superadmin: moderação dos comentários abertos (todos os ports, mais novos primeiro). */
  import { onMount } from "svelte";
  import { api } from "../session";
  import { confirmDialog } from "$lib/confirm";
  import { formatCommentDate } from "$shared/services/communityApi.ts";

  interface Row {
    id: number;
    portId: string;
    parentId: number | null;
    author: string;
    guest: boolean;
    admin: boolean;
    body: string;
    platform: string;
    hardware: string;
    createdAt: string;
    sender: string;
  }

  let items = $state<Row[]>([]);
  let total = $state(0);
  let status = $state<"loading" | "ready" | "error">("loading");
  let error = $state("");
  let query = $state("");
  let busy = $state<number | null>(null);
  let msg = $state("");

  onMount(load);

  async function load() {
    status = "loading";
    try {
      const qs = new URLSearchParams({ limit: "100" });
      if (query.trim()) qs.set("q", query.trim());
      const r = await api<{ items: Row[]; total: number }>(`/admin/comments?${qs}`);
      items = r.items ?? [];
      total = r.total ?? 0;
      status = "ready";
    } catch (e) {
      error = (e as Error).message;
      status = "error";
    }
  }

  async function remove(c: Row) {
    const ok = await confirmDialog({
      title: "Apagar este comentário?",
      message: c.parentId ? "Não dá para desfazer." : "As respostas a ele também são apagadas. Não dá para desfazer.",
      confirmLabel: "Apagar",
      danger: true,
    });
    if (!ok) return;
    busy = c.id;
    try {
      await api(`/comments/${c.id}`, { method: "DELETE" });
      msg = `Comentário de ${c.author} apagado.`;
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = null;
    }
  }

  const sameSender = (c: Row) => items.filter((x) => x.sender && x.sender === c.sender).length;
</script>

<div class="stack">
  {#if msg}<p class="notice notice-success" role="status">{msg}</p>{/if}
  <div class="toolbar">
    <p class="muted small">{total} {total === 1 ? "comentário" : "comentários"} no site. Qualquer pessoa pode comentar; aqui você apaga o que não deve ficar.</p>
    <form class="tools" onsubmit={(e) => { e.preventDefault(); load(); }}>
      <input type="search" aria-label="Buscar comentário" placeholder="Texto, autor ou id do port" bind:value={query} />
      <button class="btn btn-quiet btn-sm" disabled={status === "loading"}>{status === "loading" ? "Carregando…" : "Buscar"}</button>
    </form>
  </div>

  {#if status === "error"}
    <p class="notice notice-danger" role="alert">Não foi possível carregar os comentários: {error}</p>
  {:else if status === "ready" && !items.length}
    <div class="card card-lg"><p class="muted">Nenhum comentário{query ? " com essa busca" : " ainda"}.</p></div>
  {:else}
    <ul class="list">
      {#each items as c (c.id)}
        <li class="row">
          <div class="meta">
            <strong>{c.author}</strong>
            {#if c.admin}<span class="badge badge-success">Equipe</span>{:else if c.guest}<span class="badge">Visitante</span>{:else}<span class="badge">Conta</span>{/if}
            <a href={`/ports/${c.portId}/`} target="_blank" rel="noopener">{c.portId} ↗</a>
            <span class="muted">{formatCommentDate(c.createdAt)}{c.parentId ? " · resposta" : ""}</span>
            {#if c.sender}<code title="Identificador anônimo de quem enviou (mesmo código = mesmo endereço)">{c.sender}{sameSender(c) > 1 ? ` ×${sameSender(c)}` : ""}</code>{/if}
          </div>
          <p class="body">{c.body}</p>
          {#if c.hardware || c.platform}<p class="muted small">{[c.platform, c.hardware].filter(Boolean).join(" · ")}</p>{/if}
          <div><button class="btn btn-danger-quiet btn-sm" disabled={busy === c.id} onclick={() => remove(c)}>{busy === c.id ? "Apagando…" : "Apagar"}</button></div>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s-3);
  }
  .tools {
    display: flex;
    gap: var(--s-2);
  }
  input[type="search"] {
    min-height: 40px;
    min-width: 220px;
    padding: 8px 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .row {
    display: grid;
    gap: var(--s-2);
    padding: var(--s-3) var(--s-4);
  }
  .row + .row {
    border-top: 1px solid var(--rule);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s-2);
    font-size: var(--fs-sm);
  }
  .meta a {
    color: var(--ink);
  }
  .body {
    margin: 0;
    white-space: pre-line;
    overflow-wrap: anywhere;
    font-size: 14px;
  }
  code {
    font-size: 12px;
    color: var(--muted);
  }
</style>
