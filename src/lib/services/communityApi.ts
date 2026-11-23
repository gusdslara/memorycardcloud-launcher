/**
 * Chipsets das avaliações e comentários abertos de cada port (go-backend/handlers/reviews_chipsets.go
 * e comments.go). Compartilhado entre o app e o site: quem chama passa a base da API.
 */

export interface Chipset {
  id: string;
  label: string;
  vendor: string;
  /** Chipsets "chave": queremos pelo menos um relato de cada um em todo port de celular. */
  key: boolean;
}

export interface ChipsetStats {
  /** id do chipset ("" = o relato não diz qual é). */
  chipset: string;
  total: number;
  runs: number;
  issues: number;
  broken: number;
  avgFps: number | null;
  verdict: "runs" | "issues" | "broken" | "";
}

export interface PortChipsets {
  port: string;
  platform: string;
  items: ChipsetStats[];
  /** Chipsets chave sem nenhum relato deste port. */
  missing: string[];
  chipsets: Chipset[];
}

export interface CoveragePort {
  id: string;
  name: string;
  game?: string;
  console?: string;
  total: number;
  unknown: number;
  chipsets: Record<string, ChipsetStats>;
  missing: string[];
}

export interface Coverage {
  platform: string;
  chipsets: (Chipset & { reports: number; ports: number })[];
  ports: CoveragePort[];
  totals: { ports: number; withReports: number; withoutReports: number; reports: number; unknownChipset: number };
  generatedAt: string;
}

export async function fetchPortChipsets(apiBase: string, portId: string, platform = "", fetchImpl: typeof fetch = fetch): Promise<PortChipsets> {
  const plat = platform ? `&platform=${encodeURIComponent(platform)}` : "";
  const res = await fetchImpl(`${apiBase}/reviews/chipsets?port=${encodeURIComponent(portId)}${plat}`, { signal: AbortSignal.timeout(8000) });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as PortChipsets;
}

export async function fetchCoverage(apiBase: string, platform = "android", fetchImpl: typeof fetch = fetch): Promise<Coverage> {
  const res = await fetchImpl(`${apiBase}/reviews/coverage?platform=${encodeURIComponent(platform)}`, { signal: AbortSignal.timeout(15000) });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as Coverage;
}

export interface PortComment {
  id: number;
  portId: string;
  parentId: number | null;
  author: string;
  guest: boolean;
  admin: boolean;
  body: string;
  platform: string;
  hardware: string;
  createdAt: string;
  mine?: boolean;
  replies?: PortComment[];
}

export interface CommentPage {
  port: string;
  total: number;
  threads: number;
  items: PortComment[];
}

export interface NewComment {
  port: string;
  body: string;
  parentId?: number;
  nickname?: string;
  platform?: string;
  hardware?: string;
  /** Campo-isca contra robôs: sempre vazio. */
  website?: string;
}

type Send = (url: string, init?: RequestInit) => Promise<Response>;

async function failure(res: Response, fallback: string): Promise<Error & { field?: string }> {
  const body = await res.json().catch(() => ({}));
  const err: Error & { field?: string } = new Error(body.message || fallback);
  err.field = body.field;
  return err;
}

/** `send`: fetch de quem chama (com o token quando há login; sem token = visitante). */
export async function fetchComments(apiBase: string, portId: string, send: Send = fetch, limit = 50, offset = 0): Promise<CommentPage> {
  const res = await send(`${apiBase}/comments?port=${encodeURIComponent(portId)}&limit=${limit}&offset=${offset}`, { signal: AbortSignal.timeout(8000) });
  if (res.status === 404) return { port: portId, total: 0, threads: 0, items: [] };
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as CommentPage;
}

export async function postComment(apiBase: string, comment: NewComment, send: Send = fetch): Promise<PortComment> {
  const res = await send(`${apiBase}/comments`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(comment) });
  if (!res.ok) throw await failure(res, res.status === 429 ? "Muitos comentários seguidos. Tente mais tarde." : `Não foi possível enviar (HTTP ${res.status}).`);
  return (await res.json()) as PortComment;
}

export async function deleteComment(apiBase: string, id: number, send: Send): Promise<void> {
  const res = await send(`${apiBase}/comments/${id}`, { method: "DELETE" });
  if (!res.ok) throw await failure(res, `Não foi possível apagar (HTTP ${res.status}).`);
}

/** "há 5 min", "há 3 h", "12 de nov. de 2026". */
export function formatCommentDate(iso: string, now = Date.now()): string {
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return "";
  const min = Math.round((now - t) / 60000);
  if (min < 1) return "agora";
  if (min < 60) return `há ${min} min`;
  if (min < 60 * 24) return `há ${Math.round(min / 60)} h`;
  if (min < 60 * 24 * 7) return `há ${Math.round(min / 1440)} d`;
  return new Date(t).toLocaleDateString("pt-BR", { day: "2-digit", month: "short", year: "numeric" });
}
