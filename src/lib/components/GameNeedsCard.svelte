<script lang="ts">
  /**
   * "O que você precisa" de um port, ANTES de instalar: tipo de arquivo, formatos aceitos,
   * região, versão, chaves/BIOS e se dá para apagar o original depois. Lido do catálogo por
   * analyzeGameNeeds; quando o projeto não diz, mostra a regra do console e avisa.
   */
  import { onMount } from "svelte";
  import { FileArchive, Globe, Tag, KeyRound, Trash2, Archive, FolderArchive, Wrench, CircleCheck, Info, TriangleAlert, Sparkles } from "lucide-svelte";
  import { Badge, Button } from "./ui";
  import type { PortItem } from "../types/ports";
  import type { KeyStatus } from "../types/keys";
  import { analyzeGameNeeds } from "../services/gameNeeds";
  import { KeysService, keyState } from "../services/keysService";
  import { isTauri } from "../services/organizerService";
  import { openTools } from "../stores/toolsNav";

  export let port: PortItem;
  export let mobile = false;

  $: needs = analyzeGameNeeds(port);
  let keyInfo: KeyStatus[] = [];

  onMount(async () => {
    if (!isTauri() || mobile) return;
    try {
      keyInfo = await KeysService.status();
    } catch {
      // cofre indisponível: mostra só o nome das chaves
    }
  });

  const KEY_NAMES: Record<string, string> = {
    "switch-prod-keys": "prod.keys do Switch",
    "switch-title-keys": "title.keys do Switch",
    "3ds-aes-keys": "aes_keys.txt do 3DS",
    "ps1-bios": "BIOS do PS1",
    "ps2-bios": "BIOS do PS2",
    "ps3-firmware": "Firmware do PS3",
    "saturn-bios": "BIOS do Saturn",
    "segacd-bios": "BIOS do Sega CD",
    "dc-boot": "BIOS do Dreamcast",
  };

  $: keepIcon = needs.keep === "discard-after-setup" ? Trash2 : needs.keep === "keep-extracted" ? FolderArchive : needs.keep === "nothing" ? Sparkles : Archive;
  $: keepTone = needs.keep === "discard-after-setup" || needs.keep === "nothing" ? "success" : needs.keep === "keep-extracted" ? "action" : "warn";
  $: console0 = needs.platforms[0] ?? null;

  function versionLabel(v: string): string {
    return /^\d/.test(v) ? `v${v}` : v;
  }
</script>

<section class="needs card space-y-3" aria-labelledby="needs-title-{port.id}">
  <h3 id="needs-title-{port.id}" class="text-sm font-display font-bold text-ink flex items-center gap-2">
    <FileArchive size={16} class="text-action" aria-hidden="true" />O que você precisa ter
  </h3>

  <dl class="grid gap-x-4 gap-y-3 sm:grid-cols-2 text-xs">
    <div class="min-w-0">
      <dt class="text-muted mb-1">Arquivo do jogo</dt>
      <dd class="text-ink font-semibold">{needs.kindLabel}</dd>
      {#if needs.kind !== "none" && needs.formats.length}
        <dd class="flex flex-wrap gap-1 mt-1.5" aria-label="Formatos aceitos">
          {#each needs.formats as f (f)}<code class="tag">{f}</code>{/each}
          {#each needs.unsupported as f (f)}<code class="tag line-through opacity-70" title="O projeto diz que não funciona">{f}</code>{/each}
        </dd>
      {/if}
      {#if port.romRequirements.targetFilename}
        <dd class="text-faint mt-1">O app instala como <span class="font-mono text-ink-2">{port.romRequirements.targetFilename}</span>.</dd>
      {/if}
    </div>

    {#if needs.kind !== "none"}
      <div class="min-w-0">
        <dt class="text-muted mb-1 flex items-center gap-1"><Globe size={13} aria-hidden="true" />Região</dt>
        <dd class="flex flex-wrap items-center gap-1.5">
          <Badge variant={needs.regionFree || needs.anyRegion ? "success" : needs.regions.length && !needs.regionGuess ? "action" : "default"}>{needs.regionLabel}</Badge>
          {#each needs.excludedRegions as r (r)}<Badge variant="danger">{r === "USA" ? "EUA" : r === "Europe" ? "Europa" : r === "Japan" ? "Japão" : r} não funciona</Badge>{/each}
        </dd>
        {#if needs.regionGuess}
          <dd class="text-faint mt-1">Ports de N64 costumam pedir a versão americana; o projeto não especifica.</dd>
        {:else if !needs.regions.length && !needs.regionFree && !needs.anyRegion}
          <dd class="text-faint mt-1">Na dúvida, use a versão americana (NTSC-U), a mais testada pelos projetos.</dd>
        {/if}
      </div>
    {/if}

    {#if needs.version || needs.serials.length}
      <div class="min-w-0">
        <dt class="text-muted mb-1 flex items-center gap-1"><Tag size={13} aria-hidden="true" />Versão do jogo</dt>
        <dd class="flex flex-wrap gap-1.5">
          {#if needs.version}<Badge>{versionLabel(needs.version)}</Badge>{/if}
          {#each needs.serials as s (s)}<span class="tag font-mono">{s}</span>{/each}
        </dd>
      </div>
    {/if}

    {#if needs.keys.length}
      <div class="min-w-0">
        <dt class="text-muted mb-1 flex items-center gap-1"><KeyRound size={13} aria-hidden="true" />Chaves e BIOS</dt>
        {#each needs.keys as id (id)}
          {@const k = keyInfo.find((x) => x.id === id)}
          {@const st = keyState(k)}
          <dd class="flex items-center gap-1.5 text-ink-2">
            {#if st === "ready"}<CircleCheck size={13} class="text-success-ink shrink-0" aria-hidden="true" />{:else}<TriangleAlert size={13} class="text-warn-ink shrink-0" aria-hidden="true" />{/if}
            <span>{KEY_NAMES[id] ?? k?.name ?? id}</span>
            <span class="text-faint">{k ? (st === "ready" ? "· guardado no app" : st === "attention" ? "· confira" : "· falta") : ""}</span>
          </dd>
        {/each}
        {#if !mobile}
          <dd class="mt-1.5"><Button size="sm" variant="ghost" icon={KeyRound} on:click={() => openTools(console0, "keys")}>Gerenciar chaves</Button></dd>
        {/if}
      </div>
    {/if}
  </dl>

  <div class="keep keep-{keepTone}" role="note">
    <svelte:component this={keepIcon} size={18} class="shrink-0 mt-0.5" aria-hidden="true" />
    <div class="min-w-0">
      <p class="font-semibold text-ink text-sm">{needs.keepTitle}</p>
      <p class="text-xs text-ink-2 leading-relaxed mt-0.5">{needs.keepDetail}</p>
    </div>
  </div>

  {#if needs.notes.length}
    <ul class="space-y-1">
      {#each needs.notes as n (n)}<li class="text-xs text-ink-2 flex items-start gap-1.5"><Info size={13} class="shrink-0 mt-0.5 text-muted" aria-hidden="true" />{n}</li>{/each}
    </ul>
  {/if}

  {#if needs.prep.length && !mobile}
    <div class="flex flex-wrap items-center gap-2 pt-1 border-t border-rule">
      <span class="text-xs text-muted pt-2">Preparar o arquivo:</span>
      {#each needs.prep.slice(0, 3) as p (p.label)}<span class="tag text-[11px] mt-2">{p.label}</span>{/each}
      <Button size="sm" variant="ghost" icon={Wrench} class="mt-2" on:click={() => openTools(console0, "convert")}>Abrir Ferramentas</Button>
    </div>
  {/if}
</section>

<style>
  .keep {
    display: flex;
    gap: 0.75rem;
    padding: 0.75rem;
    border-radius: 0.5rem;
    border: 1px solid var(--rule);
    background: var(--panel-2);
  }
  .keep-success {
    border-color: color-mix(in oklab, var(--success) 45%, var(--rule));
    background: var(--success-bg);
    color: var(--success-ink);
  }
  .keep-warn {
    border-color: color-mix(in oklab, var(--warn) 45%, var(--rule));
    background: var(--warn-bg);
    color: var(--warn-ink);
  }
  .keep-action {
    border-color: var(--action-border);
    background: var(--action-bg);
    color: var(--action);
  }
</style>
