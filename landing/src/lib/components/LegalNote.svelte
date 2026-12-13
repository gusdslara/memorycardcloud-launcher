<script lang="ts">
  /** Aviso legal no pé das páginas do catálogo (texto em $shared/legal.ts). */
  import Info from "lucide-svelte/icons/info";
  import { LEGAL_GAMES, LEGAL_LIABILITY, LEGAL_ROLE } from "$shared/legal";

  let { lead = "" }: { lead?: string } = $props();
</script>

<aside class="legal-note" aria-label="Aviso legal">
  <Info size={16} aria-hidden="true" />
  <p class="fine">
    {lead ? `${lead} ` : ""}{LEGAL_ROLE} <strong>{LEGAL_GAMES}</strong>
    {LEGAL_LIABILITY} <a href="/termos/">Termos de uso</a>.
  </p>
</aside>

<style>
  .legal-note {
    display: flex;
    gap: var(--s-2);
    align-items: flex-start;
    padding: var(--s-3) var(--s-4);
    border: 1px solid var(--rule);
    border-radius: var(--r-md);
    color: var(--muted);
  }
  .legal-note :global(svg) {
    flex-shrink: 0;
    margin-top: 2px;
  }
  .legal-note p {
    margin: 0;
  }
  .legal-note strong {
    color: var(--ink-2);
    font-weight: 600;
  }
  .legal-note a {
    color: var(--ink-2);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
</style>
