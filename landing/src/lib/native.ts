/** Native games (abandonware / native builds) uploaded by the superadmin, read from the API. */
import { API_BASE } from "./site";

const origin = () => (API_BASE.startsWith("http") ? API_BASE.replace(/\/api$/, "") : "");
export const absolute = (u?: string) => (!u || /^https?:\/\//.test(u) ? u : origin() + u);

export const KIND_LABEL: Record<string, string> = {
  zip: "Pasta do jogo (.zip)",
  exe: "Executável",
  apk: "APK",
  "apk+data": "APK + dados",
  "split-apk": "APK dividido",
};
