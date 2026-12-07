<script lang="ts">
  import { onMount } from "svelte";
  import { uploadFile } from "../upload";
  import { api } from "../session";

  let { consoles = [] }: { consoles?: string[] } = $props();
  let available = $state<string[]>([]);
  onMount(async () => {
    if (!consoles.length) available = (await api<{consoles: string[]}>("/admin/hunt/status").catch(() => ({consoles: []}))).consoles;
  });
  const origins = $derived(consoles.length ? consoles : available.length ? available : ["Xbox 360", "Outros"]);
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

  let repo = $state("");
  let project = $state("");
  let cover = $state("");
  let gameplay = $state("");
  let repos = $state<string[]>([]);
  let files = $state<Record<string, File | undefined>>({});
  let uploaded = $state<Record<string, string>>({});
  let progress = $state("");
  let inspected = "";
  let patterns: Record<string,string> = {};
  let foundCover = "", foundShot = "";
  let foundLinks: Record<string,string> = {};
  function discardLookup() {
    for (const [platform, link] of Object.entries(foundLinks)) {
      if (urls[platform] === link) delete urls[platform];
    }
    if (cover === foundCover) cover = "";
    if (gameplay === foundShot) gameplay = "";
    patterns = {};
    foundLinks = {};
    inspected = "";
  }
  const accept: Record<string,string> = {android: ".apk", windows: ".exe,.msi,.zip,.7z", linux: ".AppImage,.tar.gz,.tar.xz,.deb,.zip", macos: ".dmg,.pkg,.zip"};

  async function inspect(mediaOnly = false) {
    const r = await api<{repo?: string; repos?: string[]; patterns?: Record<string,string>; downloadUrls: Record<string,string>; coverUrl?: string; gameplayUrl?: string}>("/admin/ports/inspect", {
      method: "POST", body: JSON.stringify({name, projectName: project, repo, mediaOnly})
    });
    if (!cover) cover = foundCover = r.coverUrl || "";
    if (!gameplay) gameplay = foundShot = r.gameplayUrl || "";
    if (mediaOnly) {
      if (r.repo) repo = r.repo;
      return;
    }
    repos = r.repos ?? [];
    if (repos.length) throw new Error("Selecione o repositório que corresponde ao jogo.");
    if (r.repo) {
      repo = r.repo;
      name ||= repo.split("/")[1];
      author ||= repo.split("/")[0];
    }
    patterns = r.patterns || {};
    for (const [platform,url] of Object.entries(r.downloadUrls)) {
      if (!urls[platform]) { urls[platform] = url; foundLinks[platform] = url; }
    }
    if (!Object.keys(r.downloadUrls).length) throw new Error("Nenhum instalador encontrado. Você pode enviar um arquivo ou informar o link direto.");
    inspected = JSON.stringify([repo,name,project]);
  }

  async function operate(publish: boolean) {
    error = confirmation = "";
    busy = true;
    try {
      progress = "Buscando arquivos e imagens…";
      const supplied = Object.values(urls).some(v => v?.trim()) || Object.values(files).some(Boolean);
      if (!publish || !supplied) await inspect();
      else if ((!cover || !gameplay) && inspected !== JSON.stringify([repo,name,project])) await inspect(true);
      if (!publish) { confirmation = "Arquivos encontrados. Confira as plataformas antes de publicar."; return; }
      for (const [platform,file] of Object.entries(files)) {
        if (file && !uploaded[platform]) uploaded[platform] = await uploadFile(file, ({sent,total}) => {
          progress = file.name + " · " + Math.round(100 * sent / total) + "%";
        });
      }
      progress = "Validando e publicando…";
      const downloadUrls = Object.fromEntries(Object.entries(urls).filter(([k,v]) => !uploaded[k] && v?.trim()));
      const assets = Object.fromEntries(Object.entries(patterns).filter(([p,pattern]) => pattern && downloadUrls[p] && downloadUrls[p] === foundLinks[p]));
      const release = Object.keys(assets).length ? {provider:"github",repo,assets} : undefined;
      await api("/admin/ports/manual", { method: "POST", body: JSON.stringify({ uploads: uploaded, payload: {
        name: name || repo.split("/").pop(), projectName: project || name || repo.split("/").pop(), author: author || repo.split("/")[0] || "Autoria não informada",
        githubRepo: repo, release, coverUrl: cover, gameplayUrl: gameplay, console: consoleName, portType: kind, downloadUrls, supportedOs: Object.keys(downloadUrls),
        romRequirements: { fileType: "file", handledInApp: true },
      } }) });
      confirmation = (name || repo) + " publicado no catálogo.";
      name = author = project = repo = cover = gameplay = inspected = "";
      urls = {}; files = {}; uploaded = {}; repos = []; foundLinks = {}; patterns = {}; foundCover = foundShot = ""; form.reset();
    } catch (e) { error = (e as Error).message; }
    finally { busy = false; progress = ""; }
  }
  let form: HTMLFormElement;
</script>

<form bind:this={form} onsubmit={(e) => { e.preventDefault(); operate(true); }}>
  <fieldset disabled={busy}>
    <legend>Dados do port</legend>
    <div class="fields">
      <label>Nome do port<input required={!repo.trim()} minlength="2" maxlength="120" oninput={discardLookup} bind:value={name} /></label>
      <label>Nome do jogo original<input maxlength="120" oninput={discardLookup} bind:value={project} placeholder="Se for diferente do port" /></label>
      <label>Repositório do GitHub<input maxlength="250" oninput={discardLookup} bind:value={repo} placeholder="Equipe/projeto ou URL" /></label>
      <label>Autor ou equipe<input maxlength="120" bind:value={author} /></label>
      <label>Console de origem<select bind:value={consoleName}>
        {#each origins as c}<option value={c}>{c}</option>{/each}
      </select></label>
      <label>Tipo<select bind:value={kind}>
        <option value="recomp">Recompilação</option><option value="decomp">Decompilação</option>
        <option value="source_port">Source port</option><option value="remake">Remake</option><option value="compat_layer">Camada de compatibilidade</option>
      </select></label>
    </div>
  </fieldset>
  {#if repos.length}<label>Repositórios encontrados<select bind:value={repo}><option value="">Escolha um projeto</option>{#each repos as r}<option value={r}>{r}</option>{/each}</select></label>{/if}
  <button type="button" class="btn btn-quiet" disabled={busy || (!name && !repo)} onclick={() => operate(false)}>Buscar arquivos e imagens</button>
  <fieldset disabled={busy}><legend>Imagens do jogo</legend><div class="fields">
    <label>Capa<input type="url" placeholder="Busca automática pelo título" bind:value={cover} />{#if cover.startsWith("https://")}<img src={cover} alt="Prévia da capa" referrerpolicy="no-referrer" />{/if}</label>
    <label>Captura de gameplay<input type="url" placeholder="Busca automática pelo título" bind:value={gameplay} />{#if gameplay.startsWith("https://")}<img src={gameplay} alt="Prévia do gameplay" referrerpolicy="no-referrer" />{/if}</label>
  </div></fieldset>
  <fieldset disabled={busy}>
    <legend>Arquivos de instalação</legend>
    <p class="muted">Envie o instalador ou cole um link direto. Se deixar todas as plataformas vazias, o robô procura uma release do projeto.</p>
    <div class="fields">
      {#each platforms as [id, label]}
        <section><h3>{label}</h3><label>Arquivo local<input type="file" accept={accept[id]} onchange={(e) => {files[id] = e.currentTarget.files?.[0]; delete uploaded[id]; if (!name && files[id]) name = files[id]!.name.replace(/(\.tar)?\.[^.]+$/, "").replace(/[-_]/g, " ");}} /></label>
        <label>Link direto<input type="url" maxlength="500" placeholder="https://…" disabled={!!files[id]} bind:value={urls[id]} /></label></section>
      {/each}
    </div>
  </fieldset>
  {#if error}<p class="notice notice-danger" role="alert">{error}</p>{/if}
  {#if confirmation}<p class="notice notice-success" role="status">{confirmation}</p>{/if}
  <button class="btn btn-primary" disabled={busy}>{busy ? progress : "Publicar port"}</button>
</form>

<style>
  form, fieldset, label { display: grid; gap: .65rem; min-width: 0; }
  label img { width:100%;max-height:13rem;object-fit:contain;background:var(--night);border-radius:var(--r-sm) }
  section {display:grid;gap:.85rem;padding:1rem;background:var(--night);border:1px solid var(--rule);border-radius:var(--r-md);min-width:0} h3 {margin:0} input[type=file] {font-size:.9rem}
  form { gap: 1.5rem; }
  fieldset { border: 1px solid var(--rule); padding: clamp(1rem, 3vw, 1.75rem); border-radius: var(--r-md); margin: 0; }
  legend { font: 600 1.15rem var(--display); padding: 0 .5rem; }
  .fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1.25rem; }
  @media (max-width: 740px) { .fields { grid-template-columns: minmax(0, 1fr); } }
  input, select { box-sizing: border-box; width: 100%; min-height: 46px; font: inherit; color: var(--ink); background: var(--night); padding: .65rem .85rem; border: 1px solid var(--rule-strong); border-radius: var(--r-sm); }
  button { justify-self: start; min-height: 44px; }
</style>
