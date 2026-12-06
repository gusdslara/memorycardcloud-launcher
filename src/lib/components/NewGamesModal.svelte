<script lang="ts">
  /**
   * "Novidades": jogos que acabaram de chegar e rodam neste aparelho, com capa, console,
   * plataformas e o espaço estimado depois de instalado (port + arquivos do jogo).
   * Abre sozinho quando chega algo novo com o app em primeiro plano; fora dele vira notificação.
   */
  import { createEventDispatcher } from "svelte";
  import { Bell, BellOff, Download, Sparkles } from "lucide-svelte";
  import { Modal, Button, Badge, EmptyState } from "./ui";
  import ItemArt from "./ItemArt.svelte";
  import { coverArt } from "../art";
  import { news, closeNews, setNewsNotify, newsSize, PLATFORM_LABEL, type NewsEntry } from "../services/newsService";
  import { formatApproxBytes } from "../data/installSize";
  import type { PortItem } from "../types/ports";

  /** Catálogo que o app já conhece: estimativa melhor quando o port está nele. */
  export let ports: PortItem[] = [];

  const dispatch = createEventDispatcher<{ view: string }>();

  $: st = $news;
  $: platform = st.platform ?? "windows";

  const SOURCE: Record<NewsEntry["source"], string> = {
    hunter: "Achado pelo robô",
    submission: "Enviado por jogador",
    catalog: "Catálogo oficial",
  };

  function ago(iso: string): string {
    const d = (Date.now() - new Date(iso).getTime()) / 86400000;
    if (d < 1) return "hoje";
    if (d < 2) return "ontem";
    if (d < 30) return `há ${Math.floor(d)} dias`;
    return new Date(iso).toLocaleDateString("pt-BR");
  }

  function sizeOf(n: NewsEntry) {
    return newsSize(n, platform, ports.find((p) => p.id === n.portId));
  }

  function view(n: NewsEntry) {
    closeNews();
    dispatch("view", n.portId);
  }
</script>

<Modal
  isOpen={st.open}
  title="Novidades"
  subtitle={st.recent.length ? `Jogos novos para ${PLATFORM_LABEL[platform]} nos últimos 90 dias` : ""}
  maxWidth="xl"
  on:close={closeNews}
>
  {#if !st.recent.length}
    <EmptyState icon={Sparkles} title="Nada novo por aqui ainda" description="Quando um jogo novo chegar ao catálogo para {PLATFORM_LABEL[platform]}, ele aparece aqui e você recebe um aviso." />
  {:else}
    <ul class="grid gap-3" aria-label="Jogos novos">
      {#each st.recent as n (n.id)}
        {@const est = sizeOf(n)}
        {@const isNew = n.id > st.seenId}
        <li>
          <button
            type="button"
            class="w-full text-left flex gap-4 p-4 rounded-md border transition-colors cursor-pointer {isNew ? 'border-action-border bg-action-bg hover:bg-panel-3' : 'border-rule bg-panel-2 hover:bg-panel-3'}"
            on:click={() => view(n)}
          >
            <div class="w-14 shrink-0">
              <ItemArt sources={n.coverUrl ? [{ url: n.coverUrl, fit: "cover" }, ...coverArt(n.game)] : coverArt(n.game)} title={n.game || n.name} label={n.console} shape="cover" fluid />
            </div>
            <div class="min-w-0 flex-1 grid gap-1">
              <div class="flex items-start justify-between gap-2">
                <p class="font-semibold text-ink leading-tight line-clamp-2">{n.game || n.name}</p>
                {#if isNew}<Badge variant="action">Novo</Badge>{/if}
              </div>
              <p class="text-sm text-muted break-words">{n.name !== n.game ? n.name : ""}{n.name !== n.game && n.console ? " · " : ""}{n.console && n.console !== "Outros" ? `de ${n.console}` : ""}</p>
              <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-2">
                <span class="inline-flex items-center gap-1" title="Espaço estimado depois de instalado: port {formatApproxBytes(est.portBytes)} + jogo {formatApproxBytes(est.gameBytes)} ({est.gameNote.toLowerCase()})">
                  <Download size={14} strokeWidth={2} class="text-muted" />
                  {formatApproxBytes(est.totalBytes)}
                </span>
                <span>{n.platforms.map((p) => PLATFORM_LABEL[p]).join(" · ")}</span>
                <span class="text-muted">{SOURCE[n.source] ?? ""} · {ago(n.createdAt)}</span>
              </div>
            </div>
          </button>
        </li>
      {/each}
    </ul>
    <p class="mt-3 text-xs text-muted">Tamanhos são estimativas: port + arquivos do jogo (ROM, ISO ou pasta), que variam por região e edição.</p>
  {/if}

  <svelte:fragment slot="footer">
    <div class="flex flex-wrap items-center justify-between gap-2 w-full">
      <Button variant="ghost" size="sm" icon={st.notify ? Bell : BellOff} on:click={() => setNewsNotify(!st.notify)}>
        {st.notify ? "Avisos ligados" : "Avisos desligados"}
      </Button>
      <Button variant="primary" size="sm" on:click={closeNews}>Fechar</Button>
    </div>
  </svelte:fragment>
</Modal>
