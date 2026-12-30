<script lang="ts">
  /**
   * Aba "Ports" (a tela inicial do app). Os jogos nativos não têm aba: a tela deles só abre
   * pelo link memorycard://install/native/<id> do site.
   */
  import { onDestroy, onMount } from "svelte";
  import { ArrowLeft, LayoutGrid, List, Plus, RefreshCw } from "lucide-svelte";
  import type { SupportedPlatform } from "../types/ports";
  import { PortsService } from "../services/portsService";
  import PortsView from "./PortsView.svelte";
  import NativeGamesView from "./NativeGamesView.svelte";
  import { Button, IconButton, SearchInput } from "./ui";

  export let tab: "ports" | "native" = "ports";

  let platform: SupportedPlatform = "windows";
  let ready = false;
  onMount(async () => {
    platform = await PortsService.detectPlatform();
    ready = true;
  });

  // ---- busca (com um respiro para não refiltrar 1.500 jogos a cada tecla)
  let searchInput = "";
  let query = "";
  let debounce: ReturnType<typeof setTimeout>;
  $: {
    clearTimeout(debounce);
    const v = searchInput;
    debounce = setTimeout(() => (query = v), 140);
  }
  onDestroy(() => clearTimeout(debounce));

  // ---- grade ou lista (lembrado neste aparelho)
  const VIEW_KEY = "mc_games_view";
  let viewMode: "grid" | "list" = "grid";
  try {
    viewMode = localStorage.getItem(VIEW_KEY) === "list" ? "list" : "grid";
  } catch {
    // sem storage: fica a grade
  }
  function setView(v: "grid" | "list") {
    viewMode = v;
    try {
      localStorage.setItem(VIEW_KEY, v);
    } catch {
      // ignora
    }
  }

  let portsView: PortsView;
  let nativeView: NativeGamesView;
  let reloading = false;
  async function reload() {
    reloading = true;
    try {
      await (tab === "ports" ? portsView?.reload() : nativeView?.reload());
    } finally {
      reloading = false;
    }
  }
</script>

<div class="space-y-3">
  {#if tab === "native"}
    <!-- Só chega aqui pelo botão "instalar pelo app" de um jogo nativo do site -->
    <div class="flex items-center gap-1.5">
      <Button size="sm" variant="quiet" icon={ArrowLeft} on:click={() => (tab = "ports")}>Voltar para Ports</Button>
      <div class="ml-auto">
        <IconButton size="sm" variant="ghost" label="Recarregar" icon={RefreshCw} loading={reloading} on:click={reload} />
      </div>
    </div>
    {#if ready}
      <NativeGamesView bind:this={nativeView} {platform} externalQuery="" />
    {/if}
  {:else}
    <div class="flex items-center gap-1">
      <SearchInput class="flex-1 min-w-0 mr-1" bind:value={searchInput} placeholder="Buscar port ou autor…" ariaLabel="Buscar ports" />
      <!-- Um botão só: mostra o ícone do modo para onde vai -->
      <IconButton
        size="sm"
        variant="ghost"
        label={viewMode === "grid" ? "Ver em lista" : "Ver em grade"}
        icon={viewMode === "grid" ? List : LayoutGrid}
        on:click={() => setView(viewMode === "grid" ? "list" : "grid")}
      />
      <IconButton size="sm" variant="ghost" label="Adicionar port" icon={Plus} on:click={() => portsView?.openAddCustom()} />
      <IconButton size="sm" variant="ghost" label="Recarregar" icon={RefreshCw} loading={reloading} on:click={reload} />
    </div>
  {/if}

  <!-- Continua montada (só escondida) para não perder filtros e rolagem -->
  <div class:hidden={tab !== "ports"}>
    <PortsView bind:this={portsView} embedded {query} {viewMode} />
  </div>
</div>
