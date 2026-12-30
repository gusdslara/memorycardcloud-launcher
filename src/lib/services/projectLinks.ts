/**
 * Links do projeto ORIGINAL de um port ou emulador: página do autor, repositório, releases e issues.
 * Puro (sem Tauri nem Svelte): usado pela janela do app e pelas páginas do site, com os mesmos dados.
 */
import type { PlatformProject, SupportedPlatform } from "../types/ports";
import type { ReleaseSource } from "../types/install";

export interface ProjectLinkSource {
  name: string;
  author: string;
  githubRepo?: string;
  websiteUrl?: string;
  release?: ReleaseSource;
  platformProjects?: Partial<Record<SupportedPlatform, PlatformProject>>;
}

export interface ProjectLinks {
  /** Projeto instalado neste sistema (pode ser outro que não o principal: platformProjects). */
  name: string;
  author: string;
  /** "GitHub", "GitLab" ou o endereço do servidor. Ausente = o projeto não publica o código. */
  hostLabel?: string;
  isGitHub: boolean;
  owner?: string;
  repo?: string;
  ownerUrl?: string;
  repoUrl?: string;
  releasesUrl?: string;
  issuesUrl?: string;
  avatarUrl?: string;
  websiteUrl?: string;
}

const REPO_RE = /^(?!\.{1,2}\/)[\w.-]+\/(?!\.{1,2}$)[\w.-]+$/;

/** "dono/repo" a partir de "dono/repo" ou de uma URL do GitHub/GitLab. */
function parseRepo(raw?: string): { host: string; repo: string } | undefined {
  if (!raw) return undefined;
  if (REPO_RE.test(raw)) return { host: "github.com", repo: raw };
  try {
    const u = new URL(raw);
    const host = u.hostname.replace(/^www\./, "");
    if (u.protocol !== "https:" || (host !== "github.com" && host !== "gitlab.com")) return undefined;
    const repo = u.pathname.split("/").filter(Boolean).slice(0, 2).join("/").replace(/\.git$/, "");
    return REPO_RE.test(repo) ? { host, repo } : undefined;
  } catch {
    return undefined;
  }
}

function httpUrl(raw?: string): string | undefined {
  return raw && /^https?:\/\//i.test(raw) ? raw : undefined;
}

export function projectLinks(item: ProjectLinkSource, platform?: SupportedPlatform): ProjectLinks {
  const other = platform ? item.platformProjects?.[platform] : undefined;
  const src = item.release;
  const gitea = !other && src?.provider === "gitea" && src.host && REPO_RE.test(src.repo) ? { host: src.host, repo: src.repo } : undefined;
  const found =
    parseRepo(other?.repo) ??
    parseRepo(item.githubRepo) ??
    gitea ??
    (src?.provider === "github" ? parseRepo(src.repo) : undefined) ??
    parseRepo(item.websiteUrl);

  const base = { name: other?.name ?? item.name, author: other?.author ?? item.author, isGitHub: false, websiteUrl: httpUrl(item.websiteUrl) };
  if (!found) return base;

  const root = `https://${found.host}`;
  const owner = found.repo.split("/")[0];
  const isGitHub = found.host === "github.com";
  const isGitLab = found.host === "gitlab.com";
  const repoUrl = `${root}/${found.repo}`;
  const sub = isGitLab ? `${repoUrl}/-` : repoUrl;
  // Alguns projetos publicam os binários em outro repositório (ex.: RPCS3): as releases são de lá
  const builds = !other && isGitHub && platform ? parseRepo(src?.platformRepos?.[platform]) : undefined;
  return {
    ...base,
    hostLabel: isGitHub ? "GitHub" : isGitLab ? "GitLab" : found.host,
    isGitHub,
    owner,
    repo: found.repo,
    ownerUrl: `${root}/${owner}`,
    repoUrl,
    releasesUrl: builds ? `https://github.com/${builds.repo}/releases` : `${sub}/releases`,
    issuesUrl: `${sub}/issues`,
    avatarUrl: isGitHub ? `https://github.com/${owner}.png?size=96` : undefined,
    websiteUrl: base.websiteUrl && base.websiteUrl.replace(/\/$/, "").toLowerCase() !== repoUrl.toLowerCase() ? base.websiteUrl : undefined,
  };
}
