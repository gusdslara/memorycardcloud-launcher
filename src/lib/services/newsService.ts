/**
 * "Novidades": jogos/ports que acabaram de chegar ao catálogo (GET /api/news, go-backend/handlers/catalog_news.go).
 *
 * - Busca ao abrir o app, a cada 30 min e quando a janela volta ao foco (no máximo 1x a cada 5 min).
 * - Só conta o que roda NESTE aparelho (Android, Windows…): não adianta avisar de um port só de PC no celular.
 * - Uma notificação só, agrupada ("3 jogos novos para Windows: A, B e C"), e nunca duas vezes pelo mesmo jogo.
 *   Com a janela em primeiro plano o app abre o modal em vez de notificar. "Primeiro plano" vem da janela do
 *   Tauri (focada, visível e não minimizada), não só do document.hasFocus(), que no WebKitGTK/WebView2 pode
 *   dizer "focado" com a janela atrás de outras ou minimizada.
 * - Android: a notificação de sistema é do módulo nativo gl-updater (lê o mesmo GET /api/news de hora em hora,
 *   inclusive com o app fechado; ver deploy/android-signing.mjs). Aqui o JS só abre o modal quando o app está
 *   na tela, para não notificar duas vezes; em segundo plano deixa as novidades para quando o app voltar.
 * - Instalação nova começa "em dia": não notifica o histórico, só mostra os recentes no modal.
 */
import { get, writable } from "svelte/store";
import { API_BASE_URL } from "../config";
import { absoluteApiUrl } from "./catalogApi";
import { isTauri } from "@tauri-apps/api/core";
import type { PortItem, SupportedPlatform } from "../types/ports";
import { formatApproxBytes } from "../data/installSize";
import { notificationText, newsSize, relevantTo, type NewsEntry } from "./newsFormat";

export { PLATFORM_LABEL, newsSize, notificationText, relevantTo, type NewsEntry } from "./newsFormat";

export interface NewsState {
  /** Recentes (últimos 90 dias) que rodam neste aparelho, mais novos primeiro. */
  recent: NewsEntry[];
  /** Quantos dos recentes o usuário ainda não viu. */
  unseen: number;
  /** Último id que o usuário viu (abriu o modal). */
  seenId: number;
  open: boolean;
  notify: boolean;
  platform: SupportedPlatform | null;
}

const SEEN_KEY = "mc_news_seen_v1";
const NOTIFIED_KEY = "mc_news_notified_v1";
const NOTIFY_KEY = "mc_news_notify_v1";
const POLL_MS = 30 * 60 * 1000;
const FOCUS_MIN_MS = 5 * 60 * 1000;

function readNum(key: string): number | null {
  try {
    const v = localStorage.getItem(key);
    return v === null ? null : Number(v) || 0;
  } catch {
    return null;
  }
}
function writeNum(key: string, n: number) {
  try {
    localStorage.setItem(key, String(n));
  } catch {
    // sem storage: só não lembra entre aberturas
  }
}
function readNotify(): boolean {
  try {
    return localStorage.getItem(NOTIFY_KEY) !== "0";
  } catch {
    return true;
  }
}

export const news = writable<NewsState>({ recent: [], unseen: 0, seenId: 0, open: false, notify: readNotify(), platform: null });

async function fetchNews(platform: SupportedPlatform): Promise<{ items: NewsEntry[]; latestId: number }> {
  const qs = new URLSearchParams({ platform, limit: "40" });
  const r = await fetch(`${API_BASE_URL}/news?${qs}`, { headers: { Accept: "application/json" } });
  if (!r.ok) throw new Error(`news ${r.status}`);
  const j = (await r.json()) as { items?: NewsEntry[]; latestId?: number };
  const items = (j.items ?? []).map((n) => ({ ...n, coverUrl: absoluteApiUrl(n.coverUrl) ?? "", platforms: n.platforms ?? [], portSizes: n.portSizes ?? {} }));
  return { items, latestId: j.latestId ?? 0 };
}

async function sendSystemNotification(title: string, body: string): Promise<boolean> {
  if (!isTauri()) {
    if (typeof Notification === "undefined") return false;
    if (Notification.permission === "default") await Notification.requestPermission();
    if (Notification.permission !== "granted") return false;
    new Notification(title, { body, icon: "/logo.png" });
    return true;
  }
  try {
    const n = await import("@tauri-apps/plugin-notification");
    let ok = await n.isPermissionGranted();
    if (!ok) ok = (await n.requestPermission()) === "granted";
    if (!ok) return false;
    n.sendNotification({ title, body });
    return true;
  } catch (e) {
    console.warn("[news] notificação falhou:", e);
    return false;
  }
}

/** Janela em primeiro plano (o usuário está olhando o app): abre o modal em vez de notificar. */
async function isForeground(platform: SupportedPlatform): Promise<boolean> {
  if (typeof document === "undefined" || document.visibilityState !== "visible") return false;
  if (isTauri() && platform !== "android" && platform !== "ios") {
    try {
      const { getCurrentWindow } = await import("@tauri-apps/api/window");
      const w = getCurrentWindow();
      const [focused, visible, minimized] = await Promise.all([w.isFocused(), w.isVisible(), w.isMinimized()]);
      return focused && visible && !minimized;
    } catch {
      // sem a API da janela: usa o foco do documento
    }
  }
  return document.hasFocus();
}

let lastCheck = 0;
/** Android: chegou novidade com o app em segundo plano; ao voltar para a tela confere na hora. */
let pendingWhileAway = false;
let openedThisSession = false;
let timer: ReturnType<typeof setInterval> | undefined;
let portsLookup: () => PortItem[] = () => [];

/** Verifica o servidor; abre o modal (janela em foco) ou notifica (em segundo plano). */
let checking: Promise<void> | undefined;
export function checkNews(reason: "start" | "poll" | "focus" | "manual" = "poll"): Promise<void> {
  return checking ??= refreshNews(reason).finally(() => { checking = undefined; });
}

async function refreshNews(reason: "start" | "poll" | "focus" | "manual" = "poll"): Promise<void> {
  const st = get(news);
  const platform = st.platform;
  if (!platform) return;
  if (reason === "focus" && !pendingWhileAway && Date.now() - lastCheck < FOCUS_MIN_MS) return;
  lastCheck = Date.now();
  let items: NewsEntry[];
  let latestId: number;
  try {
    ({ items, latestId } = await fetchNews(platform));
  } catch {
    return; // offline: tenta na próxima
  }
  items = relevantTo(items, platform);

  let seen = readNum(SEEN_KEY);
  let notified = readNum(NOTIFIED_KEY);
  if (seen === null) {
    // primeira vez neste aparelho: começa em dia (sem avisar o histórico)
    seen = latestId;
    notified = latestId;
    writeNum(SEEN_KEY, seen);
    writeNum(NOTIFIED_KEY, notified);
  }
  const unseen = items.filter((n) => n.id > (seen ?? 0));
  news.update((s) => ({ ...s, recent: items, unseen: unseen.length, seenId: seen ?? 0 }));

  // Ao abrir o app com novidades não vistas (mesmo as que já viraram notificação): mostra o modal uma vez
  if (reason === "start" && unseen.length && !openedThisSession) {
    openedThisSession = true;
    writeNum(NOTIFIED_KEY, Math.max(notified ?? 0, ...unseen.map((n) => n.id)));
    news.update((s) => ({ ...s, open: true }));
    return;
  }

  const fresh = unseen.filter((n) => n.id > (notified ?? 0));
  if (!fresh.length) return;

  const foreground = await isForeground(platform);
  // Android: quem notifica é o nativo (gl-updater). Em segundo plano não marca nada, para o modal abrir
  // quando o app voltar para a tela (checkNews("focus")).
  if (!foreground && platform === "android") {
    pendingWhileAway = true;
    return;
  }
  pendingWhileAway = false;
  const newest = Math.max(...fresh.map((n) => n.id));
  if (foreground) {
    writeNum(NOTIFIED_KEY, newest);
    openedThisSession = true;
    news.update((s) => ({ ...s, open: true }));
    return;
  }
  if (!get(news).notify) return;
  const ports = portsLookup();
  const { title, body } = notificationText(fresh, platform, (n) =>
    formatApproxBytes(newsSize(n, platform, ports.find((p) => p.id === n.portId)).totalBytes),
  );
  if (await sendSystemNotification(title, body)) writeNum(NOTIFIED_KEY, newest);
}

/** Abre o modal e marca tudo como visto. */
export function openNews() {
  news.update((s) => ({ ...s, open: true }));
}
export function closeNews() {
  const s = get(news);
  const max = Math.max(s.seenId, ...s.recent.map((n) => n.id));
  writeNum(SEEN_KEY, max);
  writeNum(NOTIFIED_KEY, Math.max(readNum(NOTIFIED_KEY) ?? 0, max));
  news.set({ ...s, open: false, unseen: 0, seenId: max });
}

export async function setNewsNotify(on: boolean) {
  try {
    localStorage.setItem(NOTIFY_KEY, on ? "1" : "0");
  } catch {
    // ignora
  }
  news.update((s) => ({ ...s, notify: on }));
  if (on && isTauri()) {
    try {
      const n = await import("@tauri-apps/plugin-notification");
      if (!(await n.isPermissionGranted())) await n.requestPermission();
    } catch {
      // sem o plugin (navegador): a Notification API pede na hora de avisar
    }
  }
}

/** Começa a acompanhar as novidades (chamado uma vez ao abrir o app). */
export function startNews(platform: SupportedPlatform, ports: () => PortItem[] = () => []) {
  portsLookup = ports;
  news.update((s) => ({ ...s, platform }));
  checkNews("start");
  clearInterval(timer);
  timer = setInterval(() => checkNews("poll"), POLL_MS);
  if (typeof window !== "undefined") {
    window.addEventListener("focus", () => checkNews("focus"));
    document.addEventListener("visibilitychange", () => document.visibilityState === "visible" && checkNews("focus"));
  }
}
