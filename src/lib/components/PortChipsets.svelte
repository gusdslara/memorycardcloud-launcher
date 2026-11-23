<script lang="ts">
  /**
   * Como o port roda em cada chipset de celular (Snapdragon, Dimensity, Exynos, Tensor, Apple…),
   * a partir do hardware dos relatos, e quais chipsets ainda não têm relato nenhum.
   */
  import { Cpu } from "lucide-svelte";
  import { API_BASE_URL } from "../config";
  import { fetchPortChipsets, type PortChipsets } from "../services/communityApi";
  import { Badge } from "./ui";

  export let portId: string;
  export let platform: "android" | "ios";

  let data: PortChipsets | null = null;
  let token = 0;

  async function load(id: string, plat: string) {
    const mine = ++token;
    data = null;
    try {
      const d = await fetchPortChipsets(API_BASE_URL, id, plat);
      if (mine === token) data = d;
    } catch {
      /* sem rede ou servidor antigo: o bloco simplesmente não aparece */
    }
  }
  $: load(portId, platform);

  $: label = (id: string) => data?.chipsets.find((c) => c.id === id)?.label ?? id;
  $: known = (data?.items ?? []).filter((i) => i.chipset);
  $: unknown = (data?.items ?? []).find((i) => !i.chipset)?.total ?? 0;
  const variant = (v: string) => (v === "runs" ? "success" : v === "issues" ? "warn" : "danger") as "success" | "warn" | "danger";
  const word = (v: string) => (v === "runs" ? "Roda bem" : v === "issues" ? "Com problemas" : "Não roda");
</script>

{#if data}
  <div class="space-y-2">
    <h4 class="flex items-center gap-1.5 text-xs font-semibold text-ink"><Cpu size={14} aria-hidden="true" />Por chipset</h4>
    {#if known.length}
      <ul class="grid gap-1.5 sm:grid-cols-2" aria-label="Relatos por chipset">
        {#each known as c (c.chipset)}
          <li class="rounded-md border border-rule px-3 py-2 space-y-0.5">
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs font-semibold text-ink min-w-0 break-words">{label(c.chipset)}</span>
              <Badge variant={variant(c.verdict)}>{word(c.verdict)}</Badge>
            </div>
            <p class="text-[11px] text-muted">
              {c.total} {c.total === 1 ? "relato" : "relatos"}{c.avgFps ? ` · ~${Math.round(c.avgFps)} FPS` : ""}{c.total > 1 && c.runs < c.total ? ` · ${c.runs} de ${c.total} rodam bem` : ""}
            </p>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="text-xs text-muted">Nenhum relato diz em que chipset rodou ainda.</p>
    {/if}
    {#if unknown}<p class="text-[11px] text-faint">{unknown} {unknown === 1 ? "relato não informa" : "relatos não informam"} o chipset.</p>{/if}
    {#if data.missing.length}
      <p class="text-xs text-ink-2 rounded-md border border-dashed border-rule-strong px-3 py-2 leading-relaxed">
        <strong class="font-semibold">Faltam relatos em:</strong>
        {known.length ? data.missing.map(label).join(" · ") : "todos os chipsets"}. Tem um desses? Avalie depois de instalar ou conte nos comentários abaixo.
      </p>
    {/if}
  </div>
{/if}
