<script lang="ts">
  import { api } from "../session";

  let { consoles }: { consoles: string[] } = $props();
  const platforms = [
    ["android", "Android · APK"], ["windows", "Windows"], ["linux", "Linux"], ["macos", "macOS"],
  ];
  let name = $state("");
  let author = $state("");
  let consoleName = $state("Xbox 360");
  let kind = $state("recomp");
  let urls = $state<Record<string, string>>({});
  let busy = $state(false);
  let error = $state("");
  let confirmation = $state("");

  async function publish() {
    const downloadUrls = Object.fromEntries(Object.entries(urls).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v));
    const supportedOs = Object.keys(downloadUrls);
    confirmation = "";
    error = "";
    if (!supportedOs.length) {
      error = "Informe um arquivo para pelo menos uma plataforma.";
      return;
    }
    busy = true;
    try {
      await api("/admin/ports/manual", { method: "POST", body: JSON.stringify({ payload: {
        name, projectName: name, author, console: consoleName, portType: kind, downloadUrls, supportedOs,
        romRequirements: { fileType: "file", handledInApp: true },
      } }) });
      confirmation = name + " publicado no catálogo.";
      name = "";
      author = "";
      urls = {};
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<form onsubmit={(e) => { e.preventDefault(); publish(); }}>
  <fieldset disabled={busy}>
    <legend>Dados do port</legend>
    <div class="fields">
      <label>Nome do jogo ou projeto<input required minlength="2" maxlength="120" bind:value={name} /></label>
      <label>Autor ou equipe<input required maxlength="120" bind:value={author} /></label>
      <label>Console de origem<select bind:value={consoleName}>
        {#each consoles.length ? consoles : ["Xbox 360", "Outros"] as c}<option value={c}>{c}</option>{/each}
      </select></label>
      <label>Tipo<select bind:value={kind}>
        <option value="recomp">Recompilação</option><option value="decomp">Decompilação</option>
        <option value="source_port">Source port</option><option value="remake">Remake</option><option value="compat_layer">Camada de compatibilidade</option>
      </select></label>
    </div>
  </fieldset>
  <fieldset disabled={busy}>
    <legend>Arquivos de instalação</legend>
    <p class="muted">Cole o link direto do arquivo publicado pelo projeto em cada plataforma disponível. O servidor guarda uma cópia dos arquivos HTTPS públicos conforme o espaço disponível.</p>
    <div class="fields">
      {#each platforms as [id, label]}
        <label>{label}<input type="url" maxlength="500" placeholder="https://…" bind:value={urls[id]} /></label>
      {/each}
    </div>
  </fieldset>
  {#if error}<p class="notice notice-danger" role="alert">{error}</p>{/if}
  {#if confirmation}<p class="notice notice-success" role="status">{confirmation}</p>{/if}
  <button class="btn btn-primary" disabled={busy}>{busy ? "Publicando…" : "Publicar port"}</button>
</form>

<style>
  form, fieldset, label { display: grid; gap: .65rem; min-width: 0; }
  form { gap: 1.5rem; }
  fieldset { border: 1px solid var(--rule); padding: clamp(1rem, 3vw, 1.75rem); border-radius: var(--r-md); margin: 0; }
  legend { font: 600 1.15rem var(--display); padding: 0 .5rem; }
  .fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1.25rem; }
  @media (max-width: 740px) { .fields { grid-template-columns: minmax(0, 1fr); } }
  input, select { box-sizing: border-box; width: 100%; min-height: 46px; font: inherit; color: var(--ink); background: var(--night); padding: .65rem .85rem; border: 1px solid var(--rule-strong); border-radius: var(--r-sm); }
  button { justify-self: start; min-height: 44px; }
</style>
