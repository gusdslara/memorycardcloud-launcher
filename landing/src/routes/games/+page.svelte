<script lang="ts">
  /** Endereço antigo do catálogo ("Jogos"): leva para Ports ou Emuladores mantendo a busca e o sistema. */
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";

  onMount(() => {
    const q = new URLSearchParams(location.search);
    const to = q.get("aba") === "emuladores" ? "/emuladores/" : "/ports/";
    q.delete("aba");
    goto(`${to}${q.size ? `?${q}` : ""}`, { replaceState: true });
  });
</script>

<svelte:head>
  <title>Ports | MemoryCard.cloud</title>
  <meta name="robots" content="noindex" />
</svelte:head>

<section class="wrap moved">
  <h1>O catálogo agora fica em Ports</h1>
  <p class="muted">Se a página não abrir sozinha, vá para <a href="/ports/">Ports</a> ou <a href="/emuladores/">Emuladores</a>.</p>
</section>

<style>
  .moved {
    padding-top: var(--s-14);
  }
  .moved a {
    color: var(--ink);
  }
</style>
