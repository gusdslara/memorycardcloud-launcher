<script lang="ts">
  /**
   * Página "Ferramentas": escolha o console e veja o que os jogos dele precisam (formatos,
   * conversões, programas e chaves/BIOS), com o conversor e o cofre de chaves na mesma tela.
   * Outras telas abrem esta já no console certo via `openTools()` (stores/toolsNav).
   */
  import { onDestroy, onMount, tick } from "svelte";
  import { Wrench, ArrowRightLeft, KeyRound, ListChecks, Package, LayoutGrid } from "lucide-svelte";
  import { Chip, EmptyState } from "./ui";
  import OrganizerToolsPanel from "./OrganizerToolsPanel.svelte";
  import KeysPanel from "./KeysPanel.svelte";
  import { CONSOLE_GUIDES, TOOL_CONSOLES } from "../data/consoleTools";
  import { platformLabel } from "../data/romPlatforms";
  import { isTauri } from "../services/organizerService";
  import { PortsService } from "../services/portsService";
  import { toolsNav } from "../stores/toolsNav";

  const desktopApp = isTauri();
  let platform = "windows";
  let consoleId = "";
  let lastNav = 0;

  $: mobile = platform === "android" || platform === "ios";
  $: guide = consoleId ? CONSOLE_GUIDES[consoleId] : null;

  const sections = [
    { id: "tools-convert-section", label: "Converter", icon: ArrowRightLeft },
    { id: "tools-keys-section", label: "Chaves e BIOS", icon: KeyRound },
    { id: "tools-list", label: "Programas", icon: Package },
  ];

  const unsub = toolsNav.subscribe(async (req) => {
    if (!req || req.at === lastNav) return;
    lastNav = req.at;
    if (req.console !== null) consoleId = TOOL_CONSOLES.includes(req.console) ? req.console : "";
    await tick();
    const target = req.section === "keys" ? "tools-keys-section" : req.section === "tools" ? "tools-list" : req.section === "convert" ? "tools-convert-section" : null;
    if (target) document.getElementById(target)?.scrollIntoView({ behavior: "smooth", block: "start" });
  });
  onDestroy(unsub);

  onMount(async () => {
    if (!desktopApp) return;
    try {
      platform = await PortsService.detectPlatform();
    } catch {
      // mantém "windows"
    }
  });

  function jump(id: string) {
    const el = document.getElementById(id);
    if (!el) return;
    el.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
    el.focus({ preventScroll: true });
  }
</script>

<div class="space-y-5">
  <header class="min-w-0">
    <h1 class="font-display text-xl sm:text-2xl font-bold text-ink flex items-center gap-2"><Wrench size={22} aria-hidden="true" />Ferramentas</h1>
    <p class="text-sm text-muted mt-1 max-w-2xl">
      Prepare seus jogos para ports e emuladores: converta formatos, extraia ROMFS/EXEFS, ISO, GOD e PKG e guarde as chaves e BIOS
      do seu console em um lugar só.
    </p>
  </header>

  <div class="console-picker" role="group" aria-label="Console">
    <Chip active={!consoleId} icon={LayoutGrid} on:click={() => (consoleId = "")}>Todos</Chip>
    {#each TOOL_CONSOLES as c (c)}
      <Chip active={consoleId === c} on:click={() => (consoleId = consoleId === c ? "" : c)}>{platformLabel(c)}</Chip>
    {/each}
  </div>

  {#if !desktopApp}
    <EmptyState
      icon={Wrench}
      title="Disponível no app"
      description="As ferramentas leem e gravam arquivos no seu aparelho, por isso só funcionam no app MemoryCard para Windows, Linux, macOS e Android."
    />
  {:else}
    {#if guide}
      <section class="card space-y-4" aria-labelledby="guide-title">
        <div>
          <h2 id="guide-title" class="font-display font-bold text-ink">{platformLabel(consoleId)}</h2>
          <p class="text-sm text-ink-2 mt-1 leading-relaxed">{guide.summary}</p>
        </div>
        <div class="grid gap-4 md:grid-cols-2">
          <div class="min-w-0">
            <h3 class="text-xs font-semibold uppercase tracking-wide text-muted mb-2">Formatos</h3>
            <dl class="space-y-2">
              {#each guide.formats as f (f.format)}
                <div class="flex gap-3 items-baseline min-w-0">
                  <dt class="shrink-0"><code class="tag">{f.format}</code></dt>
                  <dd class="text-xs text-ink-2 leading-relaxed min-w-0">{f.note}</dd>
                </div>
              {/each}
            </dl>
          </div>
          {#if guide.steps.length}
            <div class="min-w-0">
              <h3 class="text-xs font-semibold uppercase tracking-wide text-muted mb-2 flex items-center gap-1.5"><ListChecks size={14} aria-hidden="true" />Passo a passo</h3>
              <ol class="steps">
                {#each guide.steps as s, i (i)}<li class="text-xs text-ink-2 leading-relaxed">{s}</li>{/each}
              </ol>
            </div>
          {/if}
        </div>
      </section>
    {/if}

    <nav class="flex flex-wrap gap-2" aria-label="Seções desta página">
      {#each sections as s (s.id)}
        <button type="button" class="chip" on:click={() => jump(s.id)}>
          <svelte:component this={s.icon} size={15} aria-hidden="true" />{s.label}
        </button>
      {/each}
    </nav>

    <div id="tools-convert-section" tabindex="-1" class="scroll-mt-4 outline-none">
      <OrganizerToolsPanel {platform} consoleFilter={consoleId} showFilter={false} />
    </div>

    <div id="tools-keys-section" tabindex="-1" class="scroll-mt-4 outline-none">
      <KeysPanel consoleFilter={consoleId} {mobile} />
    </div>
  {/if}
</div>

<style>
  .console-picker {
    display: flex;
    gap: 0.5rem;
    overflow-x: auto;
    padding-bottom: 0.25rem;
    scrollbar-width: thin;
    -webkit-overflow-scrolling: touch;
  }
  .console-picker :global(.chip) {
    flex-shrink: 0;
  }
  @media (min-width: 1024px) {
    .console-picker {
      flex-wrap: wrap;
      overflow: visible;
    }
  }
  .steps {
    counter-reset: step;
    display: grid;
    gap: 0.5rem;
  }
  .steps li {
    counter-increment: step;
    position: relative;
    padding-left: 1.75rem;
  }
  .steps li::before {
    content: counter(step);
    position: absolute;
    left: 0;
    top: 0;
    width: 1.25rem;
    height: 1.25rem;
    border-radius: 999px;
    background: var(--panel-3);
    color: var(--ink);
    font-size: 0.7rem;
    font-weight: 700;
    display: grid;
    place-items: center;
  }
</style>
