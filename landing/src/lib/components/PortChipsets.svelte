<script lang="ts">
  /**
   * Como o port roda em cada chipset de celular (Snapdragon, Dimensity, Exynos, Tensor, Apple…),
   * a partir do hardware dos relatos, e quais chipsets ainda não têm relato nenhum.
   */
  import { fetchPortChipsets, type PortChipsets } from "$shared/services/communityApi.ts";
  import { API_BASE } from "$lib/site";
  import Cpu from "lucide-svelte/icons/cpu";

  let { portId, platform }: { portId: string; platform: "android" | "ios" } = $props();

  let data = $state<PortChipsets | null>(null);
  let failed = $state(false);

  $effect(() => {
    const id = portId;
    const plat = platform;
    data = null;
    failed = false;
    let alive = true;
    fetchPortChipsets(API_BASE, id, plat)
      .then((d) => alive && (data = d))
      .catch(() => alive && (failed = true));
    return () => (alive = false);
  });

  const label = (id: string) => data?.chipsets.find((c) => c.id === id)?.label ?? id;
  const known = $derived((data?.items ?? []).filter((i) => i.chipset));
  const unknown = $derived((data?.items ?? []).find((i) => !i.chipset)?.total ?? 0);
  const tone = (v: string) => (v === "runs" ? "badge-success" : v === "issues" ? "badge-warn" : "badge-danger");
  const word = (v: string) => (v === "runs" ? "Roda bem" : v === "issues" ? "Com problemas" : "Não roda");
</script>

{#if data && !failed}
  <div class="chips stack-sm">
    <h3 class="h"><Cpu size={16} aria-hidden="true" /> Por chipset</h3>
    {#if known.length}
      <ul class="grid" aria-label="Relatos por chipset">
        {#each known as c (c.chipset)}
          <li class="chip-row">
            <span class="name">{label(c.chipset)}</span>
            <span class="badge {tone(c.verdict)}">{word(c.verdict)}</span>
            <span class="meta">
              {c.total} {c.total === 1 ? "relato" : "relatos"}{c.avgFps ? ` · ~${Math.round(c.avgFps)} FPS` : ""}{c.total > 1 && c.runs < c.total ? ` · ${c.runs} de ${c.total} rodam bem` : ""}
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted small">Nenhum relato diz em que chipset rodou ainda.</p>
    {/if}
    {#if unknown}<p class="fine">{unknown} {unknown === 1 ? "relato não informa" : "relatos não informam"} o chipset.</p>{/if}
    {#if data.missing.length}
      <p class="missing">
        <strong>Faltam relatos em:</strong>
        {known.length ? data.missing.map(label).join(" · ") : "todos os chipsets"}.
        Tem um desses? Conte como rodou nos comentários abaixo ou avalie pelo app. <a href="/chipsets/">Ver o que falta em todos os ports</a>
      </p>
    {/if}
  </div>
{/if}

<style>
  .h {
    display: flex;
    align-items: center;
    gap: var(--s-2);
    font-size: var(--fs-base);
    font-family: var(--display);
  }
  .grid {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
    gap: var(--s-2);
  }
  .chip-row {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 2px var(--s-2);
    align-items: center;
    padding: var(--s-2) var(--s-3);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
  }
  .name {
    font-weight: 600;
    font-size: var(--fs-sm);
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .meta {
    grid-column: 1 / -1;
    font-size: var(--fs-xs);
    color: var(--muted);
  }
  .missing {
    margin: 0;
    font-size: var(--fs-sm);
    color: var(--ink-2);
    padding: var(--s-3);
    border: 1px dashed var(--rule-strong, var(--rule));
    border-radius: var(--r-md);
  }
</style>
