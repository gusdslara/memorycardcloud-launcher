<script lang="ts">
  /**
   * "Projeto original": quem fez o port/emulador e onde está o código. Foto e página do autor, repositório,
   * releases (para baixar por lá) e problemas conhecidos. Compartilhado pela janela do app e pelo site:
   * só tokens de src/lib/styles/tokens.css, sem Tailwind.
   */
  import { ArrowUpRight, Bug, Code, Download, Globe, Star, UserRound } from "lucide-svelte";
  import type { ProjectLinks } from "../services/projectLinks";

  interface Props {
    links: ProjectLinks;
    stars?: number;
    version?: string;
    publishedAt?: string;
    /** Página exata da versão mais recente, quando o servidor já sabe. */
    releasePage?: string;
    /** App: abre no navegador do sistema (no site o link comum basta). */
    onopen?: (url: string) => void;
    headingLevel?: 2 | 3;
  }
  let { links, stars, version, publishedAt, releasePage, onopen, headingLevel = 3 }: Props = $props();

  let avatarFailed = $state<string>();
  const showAvatar = $derived(!!links.avatarUrl && avatarFailed !== links.avatarUrl);
  const released = $derived.by(() => {
    const d = publishedAt ? new Date(publishedAt) : null;
    return d && !Number.isNaN(d.getTime()) ? d.toLocaleDateString("pt-BR", { day: "2-digit", month: "short", year: "numeric" }) : "";
  });
  const releasesUrl = $derived(releasePage?.startsWith("https://") ? releasePage : links.releasesUrl);

  const ext = { target: "_blank", rel: "noopener noreferrer" };
  function go(e: MouseEvent, url: string) {
    if (!onopen) return;
    e.preventDefault();
    onopen(url);
  }
  /** Imagem que falhou antes da hidratação (site pré-renderizado) não dispara onerror. */
  function checkAvatar(img: HTMLImageElement) {
    if (img.complete && !img.naturalWidth) avatarFailed = links.avatarUrl;
  }
</script>

<section class="source" aria-label="Projeto original">
  <svelte:element this={`h${headingLevel}`} class="heading">Projeto original{links.hostLabel ? ` no ${links.hostLabel}` : ""}</svelte:element>

  <div class="who">
    <span class="avatar" aria-hidden="true">
      {#if showAvatar}
        <img src={links.avatarUrl} alt="" width="48" height="48" loading="lazy" use:checkAvatar onerror={() => (avatarFailed = links.avatarUrl)} />
      {:else}
        <UserRound size={22} />
      {/if}
    </span>
    <div class="names">
      <strong>{links.name}</strong>
      {#if links.ownerUrl}
        <a class="person" href={links.ownerUrl} title={links.ownerUrl} aria-label={`Abrir a página de ${links.author} no ${links.hostLabel}`} {...ext} onclick={(e) => go(e, links.ownerUrl!)}>por {links.author}{#if links.owner && links.owner.toLowerCase() !== links.author.toLowerCase()}<span class="handle">@{links.owner}</span>{/if}</a>
      {:else}
        <span class="person plain">por {links.author}</span>
      {/if}
    </div>
  </div>

  {#if links.repoUrl}
    <a class="repo" href={links.repoUrl} title={links.repoUrl} aria-label={`Abrir o repositório ${links.repo} no ${links.hostLabel}`} {...ext} onclick={(e) => go(e, links.repoUrl!)}><Code size={18} aria-hidden="true" /><span class="repo-name">{links.repo}</span><ArrowUpRight size={16} aria-hidden="true" /></a>
  {:else}
    <p class="closed">Este projeto não publica o código-fonte.</p>
  {/if}

  {#if stars || version}
    <p class="facts">
      {#if stars}<span><Star size={14} aria-hidden="true" />{stars.toLocaleString("pt-BR")} estrelas</span>{/if}
      {#if version}<span>Versão {version.replace(/^v(?=\d)/i, "")}{released ? `, de ${released}` : ""}</span>{/if}
    </p>
  {/if}

  {#if links.repoUrl || links.websiteUrl}
    <div class="more">
      {#if releasesUrl}
        <a class="link" href={releasesUrl} title={releasesUrl} aria-label={`Abrir os downloads oficiais no ${links.hostLabel}`} {...ext} onclick={(e) => go(e, releasesUrl!)}><Download size={15} aria-hidden="true" />Baixar no {links.hostLabel}</a>
      {/if}
      {#if links.issuesUrl}
        <a class="link" href={links.issuesUrl} title={links.issuesUrl} aria-label="Abrir a lista de problemas conhecidos" {...ext} onclick={(e) => go(e, links.issuesUrl!)}><Bug size={15} aria-hidden="true" />Problemas</a>
      {/if}
      {#if links.websiteUrl}
        <a class="link" href={links.websiteUrl} title={links.websiteUrl} aria-label="Abrir o site do projeto" {...ext} onclick={(e) => go(e, links.websiteUrl!)}><Globe size={15} aria-hidden="true" />Site</a>
      {/if}
    </div>
  {/if}
</section>

<style>
  .source {
    display: grid;
    gap: var(--s-3);
    align-content: start;
    min-width: 0;
    padding: var(--s-4);
    border: 1px solid var(--rule-strong);
    border-radius: var(--r-md);
    background: var(--panel-2);
    font-family: var(--body);
    color: var(--ink-2);
  }
  .heading {
    margin: 0;
    font: 600 var(--fs-sm) / 1.3 var(--body);
    letter-spacing: 0;
    color: var(--muted);
  }
  .who {
    display: flex;
    align-items: center;
    gap: var(--s-3);
    min-width: 0;
  }
  .avatar {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    overflow: hidden;
    border-radius: 50%;
    border: 1px solid var(--rule-strong);
    background: var(--panel-3);
    color: var(--muted);
  }
  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .names {
    min-width: 0;
    display: grid;
  }
  .names strong {
    font: 600 var(--fs-md) / 1.3 var(--body);
    color: var(--ink);
    overflow-wrap: anywhere;
  }
  a {
    color: inherit;
    text-decoration: none;
  }
  .person {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    column-gap: 6px;
    min-height: 28px;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  .handle {
    color: var(--muted);
  }
  a.person {
    text-decoration: underline;
    text-decoration-color: var(--rule-strong);
    text-underline-offset: 3px;
  }
  a.person:hover {
    color: var(--ink);
    text-decoration-color: currentColor;
  }
  .repo {
    display: flex;
    align-items: center;
    gap: var(--s-2);
    min-height: 44px;
    padding: var(--s-2) var(--s-3);
    border: 1px solid var(--action-border);
    border-radius: var(--r-sm);
    background: var(--action-bg);
    color: var(--ink);
    font-size: var(--fs-sm);
    font-weight: 600;
    transition: border-color 0.15s ease;
  }
  .repo:hover {
    border-color: var(--action-hover);
  }
  .repo :global(svg) {
    flex: none;
  }
  .repo-name {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .facts {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--s-4);
    font-size: var(--fs-xs);
    color: var(--muted);
  }
  .facts span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    overflow-wrap: anywhere;
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--s-4);
    margin-block: calc(-1 * var(--s-1)) calc(-1 * var(--s-2));
  }
  .link {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 44px;
    font-size: var(--fs-sm);
  }
  .link:hover {
    color: var(--ink);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .closed {
    margin: 0;
    font-size: var(--fs-sm);
    color: var(--muted);
  }
  a:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
    border-radius: var(--r-sm);
  }
  @media (prefers-reduced-motion: reduce) {
    .repo {
      transition: none;
    }
  }
</style>
