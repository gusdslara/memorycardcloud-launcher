<script lang="ts">
  /**
   * "Versões" de um port no app: todas as releases do projeto (GET /api/catalog/items/:id/versions,
   * go-backend/internal/catalog/versions.go). O app instala a mais recente; aqui o jogador volta para uma
   * versão que rodava melhor no aparelho ou testa um pré-lançamento. Se a release só tem um .zip com o
   * APK dentro, o servidor avisa e o app extrai sozinho (installer.rs download_apk).
   */
  import { History, ChevronDown, ExternalLink, PackageOpen } from "lucide-svelte";
  import { API_BASE_URL } from "../config";
  import type { PortItem, SupportedPlatform } from "../types/ports";
  import type { ResolvedAsset } from "../types/install";
  import { Badge, Button, Skeleton } from "./ui";

  interface VersionFile {
    name: string;
    url: string;
    size?: number;
    inner?: string;
  }
  interface Version {
    repo: string;
    tag: string;
    name?: string;
    publishedAt?: string;
    prerelease?: boolean;
    latest?: boolean;
    page: string;
    platforms: Partial<Record<SupportedPlatform, VersionFile>>;
  }

  let {
    port,
    platform,
    installedVersion = null,
    busy = false,
    oninstall,
  }: {
    port: PortItem;
    platform: SupportedPlatform;
    installedVersion?: string | null;
    busy?: boolean;
    oninstall: (asset: ResolvedAsset) => void;
  } = $props();

  let open = $state(false);
  let status = $state<"idle" | "loading" | "ready" | "none" | "offline">("idle");
  let versions = $state<Version[]>([]);
  let shown = $state(8);

  async function load() {
    status = "loading";
    try {
      const r = await fetch(`${API_BASE_URL}/catalog/items/${encodeURIComponent(port.id)}/versions`);
      if (r.status === 404) {
        status = "none";
        return;
      }
      const body = await r.json();
      versions = body?.versions ?? [];
      status = versions.length ? "ready" : r.ok ? "none" : "offline";
    } catch {
      status = "offline";
    }
  }
  function toggle() {
    open = !open;
    if (open && status === "idle") load();
  }

  const list = $derived(versions.filter((v) => v.platforms[platform]));
  const fmtDate = (s?: string) => (s ? new Date(s).toLocaleDateString("pt-BR", { day: "2-digit", month: "short", year: "numeric" }) : "");
  const mb = (n?: number) => (n ? `${(n / 1048576).toFixed(n > 104857600 ? 0 : 1)} MB` : "");
  const same = (a?: string | null, b?: string) => !!a && !!b && a.replace(/^v/i, "") === b.replace(/^v/i, "");

  function pick(v: Version) {
    const f = v.platforms[platform]!;
    oninstall({ url: f.url, name: f.name, version: v.tag, size: f.size ?? 0, page: v.page });
  }
</script>

{#if port.release && status !== "none"}
  <div class="rounded-md border border-rule">
    <button
      type="button"
      class="w-full flex items-center justify-between gap-2 px-3 py-3 text-xs font-semibold text-ink hover:bg-panel-2 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-action"
      aria-expanded={open}
      onclick={toggle}
    >
      <span class="flex items-center gap-2"><History class="w-4 h-4 text-muted" />Outras versões</span>
      <ChevronDown class="w-4 h-4 text-muted transition-transform motion-reduce:transition-none {open ? 'rotate-180' : ''}" />
    </button>
    {#if open}
      <div class="px-3 pb-3 space-y-2 text-xs">
        <p class="text-muted leading-relaxed">O app instala a mais recente. Se uma atualização piorou no seu aparelho, instale uma anterior aqui; seus saves continuam.</p>
        {#if status === "loading"}
          <Skeleton class="h-16" />
        {:else if status === "offline"}
          <p class="text-muted">Não deu para carregar as versões agora. <button class="underline" onclick={load}>Tentar de novo</button></p>
        {:else if !list.length}
          <p class="text-muted">Nenhuma versão com build para este sistema.</p>
        {:else}
          <ul class="divide-y divide-rule rounded-md border border-rule">
            {#each list.slice(0, shown) as v (v.repo + v.tag)}
              {@const f = v.platforms[platform]!}
              <li class="flex flex-wrap items-center gap-x-3 gap-y-1.5 p-2.5">
                <div class="min-w-0 flex-1">
                  <p class="flex flex-wrap items-center gap-1.5">
                    <span class="font-mono font-semibold text-ink break-all">{v.tag}</span>
                    {#if same(installedVersion, v.tag)}<Badge variant="success">Instalada</Badge>{:else if v.latest}<Badge>Mais recente</Badge>{/if}
                    {#if v.prerelease}<Badge variant="warn">Pré-lançamento</Badge>{/if}
                  </p>
                  <p class="text-faint mt-0.5 break-all">{fmtDate(v.publishedAt)}{f.size ? ` · ${mb(f.size)}` : ""} · {f.name}</p>
                  {#if f.inner}
                    <p class="text-faint mt-0.5 flex items-center gap-1"><PackageOpen class="w-3.5 h-3.5" />APK dentro do arquivo: o app extrai sozinho.</p>
                  {/if}
                </div>
                <div class="flex items-center gap-1.5">
                  <a class="btn btn-ghost btn-sm" href={v.page} target="_blank" rel="noreferrer" aria-label={`Notas da versão ${v.tag}`}><ExternalLink class="w-4 h-4" /></a>
                  <Button size="sm" variant="quiet" disabled={busy || same(installedVersion, v.tag)} on:click={() => pick(v)}>
                    {same(installedVersion, v.tag) ? "Instalada" : "Instalar esta"}
                  </Button>
                </div>
              </li>
            {/each}
          </ul>
          {#if list.length > shown}
            <button class="text-muted underline underline-offset-2" onclick={() => (shown += 10)}>Ver mais {Math.min(10, list.length - shown)}</button>
          {/if}
        {/if}
      </div>
    {/if}
  </div>
{/if}
