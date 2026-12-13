<script lang="ts">
  import TermsContent, { TERMS_UPDATED } from "$lib/components/TermsContent.svelte";
</script>

<svelte:head>
  <title>Termos de uso | MemoryCard.cloud</title>
</svelte:head>

<article class="wrap legal">
  <p class="eyebrow">Atualizado em {TERMS_UPDATED}</p>
  <h1>Termos de uso</h1>
  <TermsContent />
</article>

<style>
  .legal {
    padding-top: var(--s-10);
    max-width: 760px;
    display: grid;
    gap: var(--s-3);
  }
</style>
