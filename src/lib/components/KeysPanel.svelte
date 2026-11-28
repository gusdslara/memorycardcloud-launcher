<script lang="ts">
  /**
   * Chaves, BIOS e firmware: um lugar só no app para os arquivos tirados do console do jogador.
   * Importa (com validação), guarda em <dados do app>/keys e aplica nos emuladores instalados
   * pelo app e nas pastas das ferramentas (~/.switch, ~/.3ds). Nada disso vai para a nuvem.
   */
  import { onMount } from "svelte";
  import { open } from "@tauri-apps/plugin-dialog";
  import { KeyRound, Cpu, HardDriveDownload, Search, FolderOpen, Trash2, Check, TriangleAlert, Upload, RefreshCw, ShieldCheck, Info } from "lucide-svelte";
  import { Button, Badge, Skeleton, EmptyState } from "./ui";
  import { KeysService, keyState, openFolder } from "../services/keysService";
  import { platformLabel } from "../data/romPlatforms";
  import { formatBytes } from "../services/organizerService";
  import type { FoundKey, KeyStatus } from "../types/keys";

  /** rom_identify platform id to show only that console ("" = all) */
  export let consoleFilter = "";
  /** Only these key ids (port page asks for its own) */
  export let only: string[] | null = null;
  export let compact = false;
  export let mobile = false;

  let keys: KeyStatus[] = [];
  let loading = true;
  let loadError = "";
  let busy: Record<string, boolean> = {};
  let errors: Record<string, string> = {};
  let scanning = false;
  let found: FoundKey[] | null = null;
  let scanError = "";
  let message = "";

  onMount(refresh);

  async function refresh() {
    loading = true;
    loadError = "";
    try {
      keys = await KeysService.status();
    } catch (e) {
      loadError = String(e);
    } finally {
      loading = false;
    }
  }

  $: visible = keys.filter((k) => (only ? only.includes(k.id) : !consoleFilter || k.console === consoleFilter));
  $: byId = new Map(keys.map((k) => [k.id, k]));

  function replace(k: KeyStatus) {
    keys = keys.map((x) => (x.id === k.id ? k : x));
  }

  async function importFor(k: KeyStatus) {
    const picked = await open({ multiple: false, directory: false, title: `Escolha: ${k.name}` });
    const path = Array.isArray(picked) ? picked[0] : picked;
    if (!path) return;
    busy = { ...busy, [k.id]: true };
    errors = { ...errors, [k.id]: "" };
    try {
      replace(await KeysService.import(k.id, path));
      message = `${k.name} guardado e aplicado.`;
    } catch (e) {
      errors = { ...errors, [k.id]: String(e) };
    } finally {
      busy = { ...busy, [k.id]: false };
    }
  }

  async function importAny() {
    const picked = await open({ multiple: true, directory: false, title: "Escolha chaves, BIOS ou firmware" });
    const paths = Array.isArray(picked) ? picked : picked ? [picked] : [];
    if (!paths.length) return;
    const ok: string[] = [];
    const bad: string[] = [];
    for (const p of paths) {
      try {
        const k = await KeysService.importAuto(p);
        replace(k);
        ok.push(k.name);
      } catch (e) {
        bad.push(`${p.split(/[\\/]/).pop()}: ${e}`);
      }
    }
    message = [ok.length ? `Guardado: ${ok.join(", ")}.` : "", bad.length ? `Não reconhecido: ${bad.join(" · ")}` : ""].filter(Boolean).join(" ");
  }

  async function scan() {
    scanning = true;
    scanError = "";
    try {
      found = await KeysService.scan();
      if (only) found = found.filter((f) => only!.includes(f.id));
      else if (consoleFilter) found = found.filter((f) => byId.get(f.id)?.console === consoleFilter);
    } catch (e) {
      scanError = String(e);
    } finally {
      scanning = false;
    }
  }

  async function importFound(f: FoundKey) {
    busy = { ...busy, [f.path]: true };
    try {
      replace(await KeysService.import(f.id, f.path));
      found = (found ?? []).filter((x) => x.path !== f.path);
    } catch (e) {
      errors = { ...errors, [f.id]: String(e) };
    } finally {
      busy = { ...busy, [f.path]: false };
    }
  }

  async function remove(k: KeyStatus, name: string) {
    try {
      replace(await KeysService.remove(k.id, k.multi ? name : null));
    } catch (e) {
      errors = { ...errors, [k.id]: String(e) };
    }
  }

  async function apply(k: KeyStatus | null, force: boolean) {
    const id = k?.id ?? "all";
    busy = { ...busy, [id]: true };
    try {
      keys = await KeysService.apply(k?.id ?? null, force);
      message = force ? "Arquivos substituídos nos emuladores." : "Aplicado nos emuladores e ferramentas.";
    } catch (e) {
      if (k) errors = { ...errors, [k.id]: String(e) };
      else message = String(e);
    } finally {
      busy = { ...busy, [id]: false };
    }
  }

  async function openVault() {
    try {
      await openFolder(await KeysService.vaultDir());
    } catch {
      // sem permissão para abrir o explorador
    }
  }

  const KIND_ICON = { keys: KeyRound, bios: Cpu, firmware: HardDriveDownload } as const;
  const KIND_LABEL = { keys: "Chaves", bios: "BIOS", firmware: "Firmware" } as const;
</script>

<section class="space-y-3" aria-labelledby="keys-title">
  <div class="flex flex-wrap items-start justify-between gap-2">
    <div class="min-w-0">
      <h2 id="keys-title" class="font-display font-bold text-ink flex items-center gap-2">
        <KeyRound size={18} aria-hidden="true" /> Chaves, BIOS e firmware
      </h2>
      {#if !compact}
        <p class="text-xs text-muted mt-1 max-w-2xl flex items-start gap-1.5">
          <ShieldCheck size={14} class="shrink-0 mt-0.5 text-success-ink" aria-hidden="true" />
          Guarde aqui os arquivos tirados do seu console. O app confere cada um e copia para os emuladores instalados por ele e para as
          ferramentas. Ficam só neste aparelho: não vão para a nuvem nem para os backups.
        </p>
      {/if}
    </div>
    <div class="flex flex-wrap gap-2">
      <Button size="sm" icon={Upload} on:click={importAny} disabled={mobile}>Importar arquivos</Button>
      <Button size="sm" variant="ghost" icon={Search} loading={scanning} on:click={scan} disabled={mobile}>Procurar no computador</Button>
      {#if !compact}
        <Button size="sm" variant="ghost" icon={RefreshCw} loading={busy.all} on:click={() => apply(null, false)} disabled={mobile}>Aplicar de novo</Button>
        <Button size="sm" variant="ghost" icon={FolderOpen} on:click={openVault} disabled={mobile}>Abrir pasta</Button>
      {/if}
    </div>
  </div>

  {#if mobile}
    <p class="notice notice-warn"><Info size={16} class="shrink-0 mt-0.5" />No Android cada emulador guarda as chaves e a BIOS dentro do próprio app: importe pelo menu do emulador (ex.: Eden → Configurações → Instalar chaves).</p>
  {/if}

  {#if message}
    <p class="notice notice-success" role="status">{message}</p>
  {/if}

  {#if found}
    <div class="rounded-md border border-rule p-3 space-y-2" aria-live="polite">
      <p class="text-sm font-semibold text-ink">{found.length ? `Encontrados ${found.length} arquivos` : `Nada novo${consoleFilter ? ` de ${platformLabel(consoleFilter)}` : ""} nas pastas de sempre (Downloads, Desktop, Documentos e pastas dos emuladores).`}</p>
      {#if found.length}
        <ul class="space-y-1.5">
          {#each found as f (f.path)}
            <li class="flex flex-wrap items-center gap-2 text-xs min-w-0">
              <Badge>{byId.get(f.id)?.name ?? f.id}</Badge>
              <span class="font-mono text-ink-2 truncate min-w-0 flex-1" title={f.path}>{f.path}</span>
              <span class="text-faint">{formatBytes(f.size)}</span>
              <Button size="sm" variant="ghost" icon={Upload} loading={busy[f.path]} on:click={() => importFound(f)}>Guardar</Button>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
  {#if scanError}<p class="notice notice-danger" role="alert">{scanError}</p>{/if}

  {#if loading}
    <div class="grid gap-2 sm:grid-cols-2">{#each Array(compact ? 1 : 4) as _}<Skeleton class="h-28" />{/each}</div>
  {:else if loadError}
    <EmptyState icon={TriangleAlert} title="Não foi possível ler o cofre de chaves" description={loadError}>
      <Button size="sm" variant="quiet" on:click={refresh}>Tentar de novo</Button>
    </EmptyState>
  {:else if !visible.length}
    <p class="text-sm text-muted">Este console não precisa de chaves, BIOS ou firmware.</p>
  {:else}
    <ul class="grid gap-2 {compact ? '' : 'sm:grid-cols-2'}">
      {#each visible as k (k.id)}
        {@const st = keyState(k)}
        {@const different = k.targets.filter((t) => t.state === "different")}
        <li class="card flex flex-col gap-2 min-w-0">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <p class="font-semibold text-ink flex items-center gap-1.5">
                <svelte:component this={KIND_ICON[k.kind]} size={15} class="text-muted shrink-0" aria-hidden="true" />{k.name}
              </p>
              <p class="text-xs text-faint">{KIND_LABEL[k.kind]} · {platformLabel(k.console)}</p>
            </div>
            {#if st === "ready"}
              <Badge variant="success" icon={Check}>Pronto</Badge>
            {:else if st === "attention"}
              <Badge variant="warn" icon={TriangleAlert}>Atenção</Badge>
            {:else}
              <Badge>Falta</Badge>
            {/if}
          </div>
          <p class="text-xs text-muted leading-relaxed">{k.description}</p>

          {#if k.stored.length}
            <ul class="space-y-1">
              {#each k.stored as f (f.name)}
                <li class="flex items-center gap-2 text-xs min-w-0">
                  <span class="font-mono text-ink-2 truncate min-w-0 flex-1" title={f.path}>{f.name}</span>
                  <span class="text-faint shrink-0">{formatBytes(f.size)}</span>
                  <button type="button" class="icon-btn-sm" aria-label="Remover {f.name} do cofre" title="Remover do cofre" on:click={() => remove(k, f.name)}>
                    <Trash2 size={14} />
                  </button>
                </li>
                {#if f.problem}<li class="text-xs text-danger-ink">{f.problem}</li>{/if}
              {/each}
            </ul>
          {:else}
            <p class="text-xs text-ink-2"><span class="font-semibold">Como conseguir:</span> {k.howTo}</p>
          {/if}

          {#if k.targets.length}
            <ul class="text-xs space-y-0.5" aria-label="Onde foi aplicado">
              {#each k.targets as t (t.path)}
                <li class="flex items-center gap-1.5 min-w-0" title={t.path}>
                  {#if t.state === "ok"}<Check size={13} class="text-success-ink shrink-0" aria-hidden="true" />{:else}<TriangleAlert size={13} class="text-warn-ink shrink-0" aria-hidden="true" />{/if}
                  <span class="text-ink-2 shrink-0">{t.label}</span>
                  <span class="text-faint truncate">{t.state === "ok" ? "aplicado" : t.state === "missing" ? "ainda não copiado" : "tem um arquivo diferente"}</span>
                </li>
              {/each}
            </ul>
          {/if}
          {#if k.stored.length && k.pendingEmulators.length && !compact}
            <p class="text-xs text-faint">Também vai para {k.pendingEmulators.join(", ")} quando instalar pelo app.</p>
          {/if}
          {#if k.stored.length && k.manualStep}
            <p class="text-xs text-ink-2"><span class="font-semibold">Último passo:</span> {k.manualStep}</p>
          {/if}
          {#if errors[k.id]}<p class="text-xs text-danger-ink break-words" role="alert">{errors[k.id]}</p>{/if}

          <div class="flex flex-wrap gap-2 mt-auto pt-1">
            <Button size="sm" variant={k.stored.length ? "ghost" : "primary"} icon={Upload} loading={busy[k.id]} on:click={() => importFor(k)} disabled={mobile}>
              {k.stored.length ? (k.multi ? "Adicionar outro" : "Trocar") : "Importar"}
            </Button>
            {#if different.length}
              <Button size="sm" variant="ghost" icon={RefreshCw} on:click={() => apply(k, true)}>Substituir nos emuladores</Button>
            {:else if k.targets.some((t) => t.state === "missing")}
              <Button size="sm" variant="ghost" icon={RefreshCw} on:click={() => apply(k, false)}>Aplicar</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .icon-btn-sm {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 32px;
    min-height: 32px;
    border-radius: 6px;
    color: var(--muted);
  }
  .icon-btn-sm:hover {
    color: var(--danger-ink, var(--ink));
    background: var(--panel-2);
  }
  .icon-btn-sm:focus-visible {
    outline: 2px solid var(--action);
    outline-offset: 1px;
  }
</style>
