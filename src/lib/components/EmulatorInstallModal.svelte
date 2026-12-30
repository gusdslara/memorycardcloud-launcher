<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { fade, slide } from "svelte/transition";
  import {
    X,
    Download,
    Play,
    Folder,
    FolderOpen,
    CheckCircle2,
    AlertCircle,
    Info,
    HardDrive,
    ExternalLink,
    Key,
  } from "lucide-svelte";
  import type { EmulatorItem, InstalledEmulator } from "../types/emulators";
  import type { SupportedPlatform } from "../types/ports";
  import { EmulatorsService } from "../services/emulatorsService";
  import { InstallService, type SideloadTarget } from "../services/installService";
  import { actionLabel, getInstallPlan } from "../services/installPlanner";
  import type { InstallProgress } from "../types/install";
  import { games as gamesStore } from "../stores/games";
  import { KeysService } from "../services/keysService";
  import ItemArt from "./ItemArt.svelte";
  import ProjectSource from "./ProjectSource.svelte";
  import { logoArt } from "../art";
  import { liveCatalog } from "../services/catalogApi";
  import { projectLinks } from "../services/projectLinks";
  import InstallProgressBar from "./InstallProgressBar.svelte";
  import { Button, IconButton, Badge } from "./ui";

  export let emulator: EmulatorItem;
  export let currentPlatform: SupportedPlatform = "windows";
  /** kept for backwards compatibility; installs always target the current device */
  export let targetPlatform: SupportedPlatform = currentPlatform;
  export let updateVersion: string | null = null;
  export let installedInfo: InstalledEmulator | null = null;

  const dispatch = createEventDispatcher<{
    close: void;
    installed: InstalledEmulator;
  }>();

  let isInstalling = false;
  let installProgressMessage = "";
  let errorMessage = "";
  let autoBackupConfigured = false;
  let configuredSavePath = "";

  let progress: InstallProgress | null = null;
  let openedMessage = "";
  $: plan = getInstallPlan(emulator, currentPlatform);
  $: void targetPlatform;
  $: livePlat = $liveCatalog[emulator.id]?.platforms?.[currentPlatform];
  async function openLink(url: string) {
    try {
      await InstallService.openUrl(url);
    } catch (e: any) {
      errorMessage = typeof e === "string" ? e : e?.message || "Não foi possível abrir o navegador.";
    }
  }

  async function handleInstall(sideload?: SideloadTarget) {
    isInstalling = true;
    errorMessage = "";
    openedMessage = "";
    progress = { id: emulator.id, stage: "resolving", downloaded: 0, total: 0, speed: 0, message: "" };
    try {
      const outcome = await InstallService.install("emulator", emulator, currentPlatform, {
        sideload,
        onProgress: (p) => (progress = p),
      });
      if (outcome.result !== "installed") {
        openedMessage = outcome.message;
        return;
      }
      const result = outcome.installed as InstalledEmulator;
      installedInfo = result;
      updateVersion = null;
      try {
        gamesStore.registerInstalledEmulator(emulator, result);
        await gamesStore.autoSyncRecompsAndEmulators();
        autoBackupConfigured = true;
        configuredSavePath = result.save_dirs[0] || result.install_dir;
      } catch (syncErr) {
        console.warn("Auto-sync error after install:", syncErr);
      }
      // chaves e BIOS já guardados no app vão para o emulador recém-instalado (sem sobrescrever nada)
      KeysService.apply(null, false).catch((e) => console.warn("Keys apply after install:", e));
      dispatch("installed", result);
    } catch (e: any) {
      const msg = typeof e === "string" ? e : e?.message || "Falha ao instalar emulador.";
      errorMessage = msg.includes("cancelada") ? "" : msg;
    } finally {
      isInstalling = false;
      progress = null;
    }
  }

  async function handleLaunch() {
    if (!installedInfo) return;
    try {
      await EmulatorsService.launchEmulator(
        emulator.id,
        installedInfo.executable_name
      );
      dispatch("close");
    } catch (e: any) {
      errorMessage =
        typeof e === "string" ? e : e?.message || "Falha ao iniciar emulador.";
    }
  }

  async function handleOpenFolder() {
    try {
      await EmulatorsService.openEmulatorFolder(emulator.id);
    } catch (e: any) {
      errorMessage =
        typeof e === "string" ? e : e?.message || "Falha ao abrir pasta.";
    }
  }

  async function handleOpenBiosFolder() {
    try {
      await EmulatorsService.openBiosFolder(emulator.id);
    } catch (e: any) {
      errorMessage =
        typeof e === "string" ? e : e?.message || "Falha ao abrir pasta de BIOS.";
    }
  }

  function close() {
    dispatch("close");
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === "Escape" && !isInstalling) close();
  }
</script>

<svelte:window on:keydown={onKey} />

<div
  class="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-night/80 backdrop-blur-sm p-0 sm:p-4"
  transition:fade={{ duration: 150 }}
  on:click|self={close}
  role="presentation"
>
  <div
    class="relative z-10 w-full sm:max-w-2xl max-h-[92dvh] sm:max-h-[88dvh] flex flex-col bg-panel border-t sm:border border-rule-strong rounded-t-lg sm:rounded-lg shadow-2xl overflow-hidden"
    style="padding-bottom: env(safe-area-inset-bottom, 0px);"
    role="dialog"
    aria-modal="true"
    aria-labelledby="emulator-modal-title"
  >
    <header class="shrink-0 flex items-center gap-3 pl-5 pr-2 sm:pr-3 py-3 border-b border-rule bg-panel">
      <ItemArt shape="logo" size={48} title={emulator.name} seed={emulator.system} sources={logoArt(emulator.id, $liveCatalog[emulator.id]?.images?.logo ?? emulator.images?.logo)} />
      <div class="min-w-0 flex-1">
        <h2 id="emulator-modal-title" class="text-lg font-display font-bold text-ink leading-tight [overflow-wrap:anywhere]">{emulator.name}</h2>
        <p class="text-xs text-muted mt-0.5">{emulator.system}{installedInfo?.is_installed ? ` · Instalado${installedInfo.version ? ` (${installedInfo.version})` : ""}` : ""}</p>
      </div>
      <IconButton label="Fechar" variant="ghost" icon={X} on:click={close} />
    </header>

    <!-- Modal Content -->
    <div class="p-5 space-y-5 overflow-y-auto flex-1 overscroll-contain text-sm text-ink-2">
      <ProjectSource
        links={projectLinks(emulator, currentPlatform)}
        version={livePlat?.version}
        publishedAt={livePlat?.publishedAt}
        releasePage={livePlat?.releasePage}
        onopen={openLink}
      />

      <div class="space-y-2">
        <p class="text-ink leading-relaxed">{emulator.description}</p>
        {#if emulator.longDescription}<p class="text-xs text-muted leading-relaxed">{emulator.longDescription}</p>{/if}
      </div>

      <!-- Feature Tags -->
      {#if emulator.tags && emulator.tags.length > 0}
        <div class="flex flex-wrap gap-1.5">
          {#each emulator.tags as tag}
            <span class="tag">#{tag}</span>
          {/each}
        </div>
      {/if}

      <!-- BIOS & Firmware Requirements Section -->
      {#if emulator.biosRequirements && emulator.biosRequirements.length > 0}
        {@const hasRequiredBios = emulator.biosRequirements.some((b) => b.isRequired)}
        {@const isInstalled = !!installedInfo?.is_installed}
        {@const biosReady = isInstalled && installedInfo?.has_bios}

        <div
          class="card space-y-3.5 transition-all {hasRequiredBios
            ? biosReady
              ? 'border-success/40 bg-success-bg'
              : 'border-warn/40 bg-warn-bg'
            : 'bg-panel-2 border-rule'}"
        >
          <div class="flex items-start justify-between gap-3 flex-wrap sm:flex-nowrap">
            <div class="flex items-start gap-3">
              <div
                class="p-2.5 rounded-md border shrink-0 mt-0.5 {hasRequiredBios
                  ? biosReady
                    ? 'bg-success-bg text-success border-success/30'
                    : 'bg-warn-bg text-warn border-warn/30'
                  : 'bg-action-bg text-action border-action-border'}"
              >
                <Key class="w-5 h-5" />
              </div>
              <div class="space-y-1">
                <div class="flex items-center gap-2 flex-wrap">
                  <h3 class="font-display font-bold text-ink text-sm">
                    BIOS, firmware e chaves
                  </h3>
                  <Badge variant={hasRequiredBios ? (biosReady ? "success" : "warn") : "action"}>
                    {#if hasRequiredBios}
                      {biosReady ? "BIOS pronta" : "Precisa de arquivos seus"}
                    {:else}
                      Opcional
                    {/if}
                  </Badge>
                </div>
                <p class="text-xs text-ink-2 leading-relaxed">
                  {#if hasRequiredBios}
                    Para abrir jogos comerciais, este emulador precisa da BIOS ou das chaves tiradas do seu próprio console.
                  {:else}
                    O emulador já traz uma BIOS aberta. A oficial, do seu console, melhora a compatibilidade com alguns jogos.
                  {/if}
                </p>
              </div>
            </div>

            {#if isInstalled}
              <Button
                variant="quiet"
                size="sm"
                icon={FolderOpen}
                on:click={handleOpenBiosFolder}
                title="Abrir pasta onde as BIOS devem ser colocadas"
              >
                Pasta de BIOS
              </Button>
            {/if}
          </div>

          <!-- Requirements list -->
          <div class="space-y-2.5 pt-1">
            {#each emulator.biosRequirements as req}
              <div class="bg-night border border-rule rounded-md p-3 space-y-1.5">
                <div class="flex items-center justify-between gap-2 flex-wrap">
                  <div class="flex items-center gap-2">
                    <span class="font-bold text-ink text-xs">{req.name}</span>
                    {#if req.typicalSize}
                      <span class="text-xs text-muted font-mono">({req.typicalSize})</span>
                    {/if}
                  </div>
                  <Badge variant={req.isRequired ? "danger" : "action"}>
                    {req.isRequired ? "Obrigatório" : "Opcional"}
                  </Badge>
                </div>

                <p class="text-xs text-muted leading-snug">
                  {req.description}
                </p>

                <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2 pt-1 text-xs">
                  <div class="font-mono text-ink-2">
                    <span class="text-muted">Nomes aceitos:</span>{" "}
                    <span class="text-warn-ink font-semibold">{req.filenames.join(", ")}</span>
                  </div>
                  <div class="tag">
                    Pasta destino: <span class="text-ink">{req.targetSubpath}</span>
                  </div>
                </div>

                {#if req.howToObtain}
                  <div class="notice mt-1">
                    <Info class="w-3.5 h-3.5 text-action shrink-0 mt-0.5" />
                    <span>Como obter: {req.howToObtain}</span>
                  </div>
                {/if}
              </div>
            {/each}
          </div>

          {#if isInstalled && installedInfo?.installed_bios && installedInfo.installed_bios.length > 0}
            <div class="notice notice-success">
              <CheckCircle2 class="w-4 h-4 shrink-0 mt-0.5" />
              <span>
                BIOS detectadas na pasta: <strong class="text-ink">{installedInfo.installed_bios.join(", ")}</strong>
              </span>
            </div>
          {:else if isInstalled && hasRequiredBios}
            <div class="notice notice-warn items-center justify-between flex-wrap">
              <div class="flex items-center gap-2">
                <AlertCircle class="w-4 h-4 shrink-0" />
                <span>Nenhuma BIOS encontrada na pasta. Copie os arquivos acima para a pasta de BIOS antes de jogar.</span>
              </div>
              <Button variant="ghost" size="sm" on:click={handleOpenBiosFolder}>
                Abrir pasta de BIOS
              </Button>
            </div>
          {/if}
        </div>
      {/if}

      <!-- Saves: o que o app faz sozinho -->
      <div class="flex items-start gap-3">
        <HardDrive class="w-5 h-5 text-action shrink-0 mt-0.5" />
        <div class="min-w-0">
          <h3 class="font-display font-bold text-ink text-sm">Saves no backup automático</h3>
          <p class="text-xs leading-relaxed mt-1">O app configura a pasta de saves e já a coloca no backup. {emulator.saveSubpathDescription}</p>
        </div>
      </div>

      <!-- Where it runs + how it installs here -->
      <div class="space-y-2.5">
        <p class="text-xs text-ink-2 leading-relaxed">
          <span class="font-semibold text-ink">Neste {currentPlatform === "android" || currentPlatform === "ios" ? "aparelho" : "computador"}:</span>
          {plan.detail}
        </p>
        {#if emulator.platformNotes?.[currentPlatform] ?? emulator.compatibilityNote}
          <div class="notice notice-warn">
            <Info class="w-4 h-4 shrink-0 mt-0.5" />
            <span>{emulator.platformNotes?.[currentPlatform] ?? emulator.compatibilityNote}</span>
          </div>
        {/if}
        {#if isInstalling && progress}
          <InstallProgressBar {progress} cancellable={plan.mode === "auto" || plan.mode === "installer"} on:cancel={() => InstallService.cancel(emulator.id)} />
        {/if}
        {#if openedMessage}
          <div class="notice notice-success" role="status">
            <CheckCircle2 class="w-4 h-4 shrink-0 mt-0.5" />
            <span>{openedMessage}</span>
          </div>
        {/if}
      </div>

      <!-- Success Card when installed -->
      {#if installedInfo?.is_installed || autoBackupConfigured}
        <div class="notice notice-success flex-col gap-2" transition:slide>
          <div class="flex items-center gap-2 font-bold text-sm">
            <CheckCircle2 class="w-4 h-4 shrink-0" />
            <span>Instalado, com backup ligado</span>
          </div>
          <p class="text-xs">
            Pode abrir: os saves e memory cards já entram no backup automático.
          </p>
          {#if configuredSavePath}
            <div class="tag break-all">
              Pasta no backup: {configuredSavePath}
            </div>
          {/if}
        </div>
      {/if}

      <!-- Error Message -->
      {#if errorMessage}
        <div class="notice notice-danger" transition:slide role="alert">
          <AlertCircle class="w-5 h-5 shrink-0 mt-0.5" />
          <div class="space-y-1">
            <p class="font-bold text-sm">Não deu certo</p>
            <p class="text-xs">{errorMessage}</p>
          </div>
        </div>
      {/if}
    </div>

    <!-- Modal Footer Actions -->
    <footer class="px-5 py-3.5 border-t border-rule bg-night/60 flex items-center justify-between gap-2.5 shrink-0 flex-wrap">
      <div class="flex items-center gap-2 ml-auto flex-wrap justify-end">
        {#if installedInfo?.is_installed && !updateVersion}
          {#if emulator.biosRequirements && emulator.biosRequirements.length > 0}
            <Button
              variant="quiet"
              size="sm"
              icon={Key}
              on:click={handleOpenBiosFolder}
              title="Abrir pasta de BIOS"
            >
              Pasta BIOS
            </Button>
          {/if}
          <Button variant="quiet" size="sm" icon={Folder} on:click={handleOpenFolder}>
            Abrir pasta
          </Button>
          <Button variant="primary" size="sm" icon={Play} on:click={handleLaunch}>
            Abrir emulador
          </Button>
        {:else}
          <Button variant="ghost" size="sm" on:click={close} disabled={isInstalling}>
            Cancelar
          </Button>

          {#if plan.mode === "sideload"}
            <Button variant="quiet" size="sm" disabled={isInstalling} on:click={() => handleInstall("download")}>
              Baixar IPA
            </Button>
            <Button variant="quiet" size="sm" disabled={isInstalling} on:click={() => handleInstall("sidestore")}>
              SideStore
            </Button>
          {/if}
          {#if plan.mode !== "unavailable"}
            <Button
              variant="primary"
              size="sm"
              loading={isInstalling}
              disabled={isInstalling}
              icon={plan.mode === "store" || plan.mode === "browser" ? ExternalLink : Download}
              on:click={() => handleInstall(plan.mode === "sideload" ? "altstore" : undefined)}
            >
              {#if isInstalling}
                Instalando…
              {:else if plan.mode === "store" || plan.mode === "browser"}
                {actionLabel(plan)}
              {:else}
                {updateVersion ? `Atualizar para ${updateVersion}` : actionLabel(plan)}
              {/if}
            </Button>
          {:else}
            <span class="text-xs text-muted">Sem build oficial para este sistema</span>
          {/if}
        {/if}
      </div>
    </footer>
  </div>
</div>
