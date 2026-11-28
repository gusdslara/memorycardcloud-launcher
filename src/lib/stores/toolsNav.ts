import { writable } from "svelte/store";

/**
 * Request to open the Tools page from anywhere (port page, organizer…).
 * `console` is a rom_identify platform id; `section` scrolls to keys or converters.
 */
export interface ToolsNavRequest {
  console: string | null;
  section?: "convert" | "keys" | "tools";
  at: number;
}

export const toolsNav = writable<ToolsNavRequest | null>(null);

export function openTools(console: string | null, section?: ToolsNavRequest["section"]) {
  toolsNav.set({ console, section, at: Date.now() });
}
