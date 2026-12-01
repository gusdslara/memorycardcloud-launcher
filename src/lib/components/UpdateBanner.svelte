<script lang="ts">
  /**
   * Atualização do app.
   *
   * Desktop (tauri-plugin-updater; endpoints em tauri.conf.json, primeiro apps.gustavolara.pro):
   * - ao abrir o app, se houver versão nova, baixa, instala e reinicia sozinho, mostrando o progresso aqui;
   * - a cada 6 h confere de novo; achando versão nova com o app em uso, baixa em segundo plano e oferece
   *   "Reiniciar e atualizar" (sem fechar o app no meio de uma instalação de jogo). Se o usuário não clicar,
   *   a próxima abertura instala sozinha.
   *
   * Android: quem atualiza é o módulo nativo gl-updater (src-tauri/gen/android/gl-updater, ver
   * deploy/android-signing.mjs), inclusive com o app fechado. Aqui só avisamos que há versão nova.
   */
  import { onDestroy, onMount } from "svelte";
  import { invoke } from "@tauri-apps/api/core";
  import { getVersion } from "@tauri-apps/api/app";
  import { CircleArrowUp, X } from "lucide-svelte";
  import { API_BASE_URL } from "../config";
  import { compareVersions } from "../services/installPlanner";
  import { Button, IconButton } from "./ui";

  type DesktopUpdate = {
    version: string;
    body?: string | null;
    download: (cb?: (e: any) => void) => Promise<void>;
    install: () => Promise<void>;
    close?: () => Promise<void>;
  };

  const HUB_ANDROID = "https://apps.gustavolara.pro/v1/memorycard/android.json";
  const POLL_MS = 6 * 60 * 60 * 1000;

  let available: { version: string; notes?: string } | null = null;
  let state: "idle" | "downloading" | "ready" | "installing" | "error" = "idle";
  let progress = 0;
  let error = "";
  let hidden = false;
  let platform = "";
  let desktopUpdate: DesktopUpdate | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;

  const isTauri = () => typeof window !== "undefined" && ("__TAURI_INTERNALS__" in window || "__TAURI__" in window);
  $: busy = state === "downloading" || state === "installing";

  /** Versão do Android publicada: a do apps-hub (a mesma que o gl-updater instala), senão a do memorycard.cloud. */
  async function latestAndroid(): Promise<{ version: string; notes?: string } | null> {
    try {
      const r = await fetch(HUB_ANDROID, { cache: "no-store" });
      if (r.ok) {
        const j = await r.json();
        if (j?.versionName) return { version: j.versionName, notes: j.notes || undefined };
      }
    } catch {
      // hub fora do ar: tenta o servidor do MemoryCard
    }
    try {
      const r = await fetch(`${API_BASE_URL}/app/releases`, { cache: "no-store" });
      if (!r.ok) return null;
      const rel = (await r.json())?.android;
      return rel?.version ? { version: rel.version, notes: rel.notes } : null;
    } catch {
      return null;
    }
  }

  async function checkNow(reason: "start" | "poll") {
    if (!isTauri() || state === "downloading" || state === "installing" || state === "ready") return;
    try {
      platform ||= (await invoke<string>("get_system_platform_cmd")).toLowerCase();
      if (platform === "android") {
        const [current, rel] = await Promise.all([getVersion(), latestAndroid()]);
        if (rel && compareVersions(rel.version, current) > 0) {
          available = rel;
          hidden = false;
        }
        return;
      }
      if (platform === "ios") return;
      const { check } = await import("@tauri-apps/plugin-updater");
      const update = (await check()) as DesktopUpdate | null;
      if (!update) return;
      await desktopUpdate?.close?.().catch(() => {});
      desktopUpdate = update;
      available = { version: update.version, notes: update.body ?? undefined };
      hidden = false;
      error = "";
      // Ao abrir: instala já. Com o app em uso: só baixa e espera o usuário (ou a próxima abertura).
      if (reason === "start") await installNow();
      else await download();
    } catch (e) {
      console.warn("[updater] check failed:", e);
    }
  }

  async function download() {
    if (!desktopUpdate) return;
    state = "downloading";
    progress = 0;
    let total = 0;
    let got = 0;
    try {
      await desktopUpdate.download((ev: any) => {
        if (ev.event === "Started") total = ev.data?.contentLength ?? 0;
        if (ev.event === "Progress") {
          got += ev.data?.chunkLength ?? 0;
          progress = total ? Math.min(100, Math.round((got / total) * 100)) : 0;
        }
      });
      state = "ready";
    } catch (e) {
      state = "error";
      error = String((e as Error)?.message ?? e);
    }
  }

  async function installNow() {
    error = "";
    if (!desktopUpdate) return;
    if (state !== "ready") await download();
    if (state !== "ready") return;
    try {
      state = "installing";
      await desktopUpdate.install(); // no Windows o instalador fecha o app e o reabre sozinho
      const { relaunch } = await import("@tauri-apps/plugin-process");
      await relaunch();
    } catch (e) {
      state = "error";
      error = String((e as Error)?.message ?? e);
    }
  }

  onMount(() => {
    void checkNow("start");
    timer = setInterval(() => void checkNow("poll"), POLL_MS);
  });
  onDestroy(() => {
    clearInterval(timer);
    void desktopUpdate?.close?.().catch(() => {});
  });
</script>

{#if available && !hidden}
  <div
    class="mb-4 rounded-md border border-action-border bg-action-bg px-4 py-3 flex flex-wrap items-center gap-3"
    role="status"
    aria-live="polite"
  >
    <CircleArrowUp size={20} strokeWidth={2} class="text-action shrink-0" aria-hidden="true" />
    <div class="flex-1 min-w-[200px]">
      <p class="text-sm font-display font-bold text-ink">
        {#if busy}
          Atualizando o MemoryCard para a versão {available.version}
        {:else}
          Nova versão do MemoryCard: {available.version}
        {/if}
      </p>
      {#if platform === "android"}
        <p class="text-xs text-ink-2">
          O app baixa e instala a atualização sozinho em segundo plano. Se o Android pedir, confirme a instalação.
        </p>
      {:else if state === "downloading"}
        <p class="text-xs text-ink-2">Baixando… {progress}%</p>
        <div
          class="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-action-border"
          role="progressbar"
          aria-label="Progresso do download da atualização"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={progress}
        >
          <div
            class="h-full rounded-full bg-action transition-[width] duration-300 motion-reduce:transition-none"
            style="width: {progress}%"
          ></div>
        </div>
      {:else if state === "ready"}
        <p class="text-xs text-ink-2">
          Atualização baixada. Reinicie agora ou ela entra sozinha na próxima vez que você abrir o app.
        </p>
      {:else if state === "installing"}
        <p class="text-xs text-ink-2">Instalando, o app vai reiniciar sozinho.</p>
      {:else if state === "error"}
        <p class="text-xs text-warn-ink">Não deu para atualizar: {error}</p>
      {:else}
        <p class="text-xs text-ink-2">
          {available.notes ? available.notes.split("\n")[0] : "Seus jogos e saves continuam onde estão."}
        </p>
      {/if}
    </div>
    {#if platform !== "android" && (state === "ready" || state === "error" || busy)}
      <Button variant="primary" size="sm" loading={busy} disabled={busy} on:click={installNow}>
        {state === "error" ? "Tentar de novo" : "Reiniciar e atualizar"}
      </Button>
    {/if}
    {#if !busy}
      <IconButton label="Lembrar depois" variant="ghost" size="sm" icon={X} on:click={() => (hidden = true)} />
    {/if}
  </div>
{/if}
