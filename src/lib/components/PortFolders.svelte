<script lang="ts">
  /**
   * Onde o port guarda as coisas: pasta de instalação, arquivo do jogo e pastas de save
   * (procuradas na pasta do port e em AppData / ~/.local/share / Documentos). Liga a pasta de
   * save certa ao backup automático, corrigindo o palpite "<instalação>/saves" quando os saves
   * estão em outro lugar.
   */
  import { onMount } from "svelte";
  import { invoke } from "@tauri-apps/api/core";
  import { FolderOpen, HardDrive, Gamepad, Save, ShieldCheck, RefreshCw, Smartphone, Info } from "lucide-svelte";
  import { Button, Badge, Skeleton } from "./ui";
  import type { InstalledPort, PortItem, SupportedPlatform } from "../types/ports";
  import { allGames, games as gamesStore, normalizePath } from "../stores/games";
  import { openFolder } from "../services/keysService";
  import { formatBytes } from "../services/organizerService";

  export let port: PortItem;
  export let installed: InstalledPort;
  export let platform: SupportedPlatform;
  export let apkPackage: string | null = null;

  interface SaveCandidate {
    path: string;
    origin: "install" | "appdata" | "documents" | "home";
    files: number;
    bytes: number;
    modified: number | null;
  }

  let candidates: SaveCandidate[] = [];
  let loading = true;
  let error = "";
  let message = "";

  $: mobile = platform === "android" || platform === "ios";
  $: displayName = port.projectName || port.name;
  $: backup = $allGames.find((g) => g.name.toLowerCase() === displayName.toLowerCase() || g.name.toLowerCase() === port.name.toLowerCase()) ?? null;
  $: backedUp = (p: string) => !!backup && normalizePath(backup.path) === normalizePath(p);
  $: backupPointsElsewhere = !!backup && candidates.length > 0 && !candidates.some((c) => backedUp(c.path));
  $: best = [...candidates].filter((c) => c.files > 0).sort((a, b) => (b.modified ?? 0) - (a.modified ?? 0))[0] ?? null;

  function names(): string[] {
    const exe = Object.values(port.executableNames ?? {}).map((e) => (e ?? "").replace(/\.(exe|x86_64|appimage|sh|app)$/i, ""));
    const repo = port.githubRepo?.split("/")[1] ?? "";
    const base = [port.name, port.projectName, port.id, repo, installed.executable_name.replace(/\.(exe|x86_64|appimage|sh|app)$/i, ""), ...exe];
    // "Ship of Harkinian (SoH)" → também "Ship of Harkinian" e "SoH"
    const variants = base.flatMap((n) => [n, n.replace(/\s*\([^)]*\)/g, "").trim(), ...[...n.matchAll(/\(([^)]+)\)/g)].map((m) => m[1])]);
    return [...new Set(variants.filter((n) => n && n.length >= 3))];
  }

  async function load() {
    if (mobile) {
      loading = false;
      return;
    }
    loading = true;
    error = "";
    try {
      candidates = await invoke<SaveCandidate[]>("port_save_candidates_cmd", { installDir: installed.install_dir || null, names: names() });
      autoFixGuess();
    } catch (e) {
      error = String(e);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  /**
   * Ao instalar, o backup é registrado com o palpite "<instalação>/saves". Se essa pasta não
   * existe e os saves de verdade apareceram em outro lugar, corrige sozinho (só o palpite do app;
   * uma pasta escolhida pelo jogador nunca é trocada sem ele pedir).
   */
  function autoFixGuess() {
    if (!backup || !installed.install_dir) return;
    const guess = normalizePath(`${installed.install_dir.replace(/\\/g, "/")}/saves`);
    if (normalizePath(backup.path) !== guess || candidates.some((c) => normalizePath(c.path) === guess)) return;
    const real = [...candidates].filter((c) => c.files > 0).sort((a, b) => (b.modified ?? 0) - (a.modified ?? 0))[0];
    if (real) useForBackup(real);
  }

  function useForBackup(c: SaveCandidate) {
    const item = {
      name: displayName,
      path: c.path,
      platform: "PC" as const,
      itemType: "recomp" as const,
      description: port.description || `Saves do port ${displayName}`,
      coverUrl: port.coverUrl || port.images?.cover || undefined,
      autoBackup: true,
    };
    if (backup) gamesStore.updateGame(backup, { ...backup, ...item });
    else gamesStore.addCustomGame(item);
    message = `Backup automático agora usa ${c.path}.`;
  }

  const ORIGIN: Record<SaveCandidate["origin"], string> = {
    install: "na pasta do port",
    appdata: "na pasta de dados do usuário",
    documents: "em Documentos",
    home: "na pasta pessoal",
  };

  function when(t: number | null): string {
    if (!t) return "";
    return new Date(t * 1000).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" });
  }

  function open(p: string | null | undefined) {
    if (p) openFolder(p).catch((e) => (error = String(e)));
  }
</script>

<section class="card space-y-3" aria-labelledby="folders-{port.id}">
  <div class="flex items-center justify-between gap-2">
    <h3 id="folders-{port.id}" class="text-sm font-display font-bold text-ink flex items-center gap-2"><FolderOpen size={16} class="text-action" aria-hidden="true" />Pastas do port</h3>
    {#if !mobile}<Button size="sm" variant="ghost" icon={RefreshCw} loading={loading} on:click={load}>Procurar de novo</Button>{/if}
  </div>

  {#if mobile}
    <div class="text-xs text-ink-2 space-y-2">
      <p class="flex items-start gap-1.5"><Smartphone size={14} class="shrink-0 mt-0.5 text-muted" aria-hidden="true" />
        O port é um app separado{apkPackage ? ` (${apkPackage})` : ""}. Os saves ficam em Android/data/{apkPackage ?? "<pacote do port>"}, pasta que o Android não deixa outros apps lerem.
      </p>
      <p>Para não perder o progresso, use a exportação de saves do próprio port (quando houver) e salve o arquivo em Downloads: o MemoryCard faz backup de pastas comuns.</p>
    </div>
  {:else}
    <dl class="grid gap-3 text-xs">
      <div class="row">
        <dt class="text-muted flex items-center gap-1.5"><HardDrive size={13} aria-hidden="true" />Instalação</dt>
        <dd class="font-mono text-ink-2 truncate min-w-0" title={installed.install_dir}>{installed.install_dir || "—"}</dd>
        <dd>{#if installed.install_dir}<Button size="sm" variant="ghost" icon={FolderOpen} on:click={() => open(installed.install_dir)}>Abrir</Button>{/if}</dd>
      </div>
      <div class="row">
        <dt class="text-muted flex items-center gap-1.5"><Gamepad size={13} aria-hidden="true" />Arquivo do jogo</dt>
        <dd class="font-mono text-ink-2 truncate min-w-0" title={installed.rom_path ?? ""}>
          {installed.rom_path ?? (port.romRequirements.handledInApp ? "o port guarda na pasta dele" : "não instalado")}
        </dd>
        <dd>{#if installed.rom_path}<Button size="sm" variant="ghost" icon={FolderOpen} on:click={() => open(installed.rom_path)}>Abrir</Button>{/if}</dd>
      </div>
    </dl>

    <div class="space-y-2">
      <p class="text-xs text-muted flex items-center gap-1.5"><Save size={13} aria-hidden="true" />Saves</p>
      {#if loading}
        <Skeleton class="h-14" />
      {:else if error}
        <p class="text-xs text-danger-ink" role="alert">{error}</p>
      {:else if !candidates.length}
        <p class="text-xs text-ink-2 flex items-start gap-1.5"><Info size={13} class="shrink-0 mt-0.5 text-muted" aria-hidden="true" />Nenhuma pasta de save ainda. Ela aparece depois que você jogar e salvar a primeira vez; volte aqui e toque em "Procurar de novo".</p>
      {:else}
        {#if backupPointsElsewhere && best}
          <p class="notice notice-warn text-xs" role="status">O backup aponta para <span class="font-mono break-all">{backup?.path}</span>, mas os saves mais recentes estão em outra pasta.</p>
        {/if}
        <ul class="space-y-1.5">
          {#each candidates as c (c.path)}
            <li class="rounded-md border border-rule px-3 py-2 flex flex-wrap items-center gap-2 min-w-0">
              <div class="min-w-0 flex-1">
                <p class="font-mono text-xs text-ink-2 truncate" title={c.path}>{c.path}</p>
                <p class="text-[11px] text-faint">{ORIGIN[c.origin]} · {c.files} {c.files === 1 ? "arquivo" : "arquivos"} · {formatBytes(c.bytes)}{c.modified ? ` · alterado ${when(c.modified)}` : ""}</p>
              </div>
              {#if backedUp(c.path)}
                <Badge variant="success" icon={ShieldCheck}>No backup</Badge>
              {:else}
                <Button size="sm" variant={c === best ? "primary" : "ghost"} icon={ShieldCheck} on:click={() => useForBackup(c)}>{backup ? "Usar no backup" : "Fazer backup"}</Button>
              {/if}
              <Button size="sm" variant="ghost" icon={FolderOpen} on:click={() => open(c.path)}>Abrir</Button>
            </li>
          {/each}
        </ul>
      {/if}
      {#if message}<p class="text-xs text-success-ink" role="status">{message}</p>{/if}
    </div>
  {/if}
</section>

<style>
  .row {
    display: grid;
    grid-template-columns: 8.5rem minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.5rem;
  }
  @media (max-width: 480px) {
    .row {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .row dt {
      grid-column: 1 / -1;
    }
  }
</style>
