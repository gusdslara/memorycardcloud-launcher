import { invoke } from "@tauri-apps/api/core";
import type { FoundKey, KeyStatus } from "../types/keys";

export const KeysService = {
  status(): Promise<KeyStatus[]> {
    return invoke<KeyStatus[]>("keys_status_cmd");
  },
  import(id: string, path: string): Promise<KeyStatus> {
    return invoke<KeyStatus>("keys_import_cmd", { id, path });
  },
  /** Recognizes the file (name + size/content) and imports it. */
  importAuto(path: string): Promise<KeyStatus> {
    return invoke<KeyStatus>("keys_import_auto_cmd", { path });
  },
  remove(id: string, name?: string | null): Promise<KeyStatus> {
    return invoke<KeyStatus>("keys_remove_cmd", { id, name: name ?? null });
  },
  /** Copies the stored files to the emulators/tools; `force` replaces different files there. */
  apply(id: string | null, force = false): Promise<KeyStatus[]> {
    return invoke<KeyStatus[]>("keys_apply_cmd", { id, force });
  },
  vaultDir(): Promise<string> {
    return invoke<string>("keys_vault_dir_cmd");
  },
  scan(): Promise<FoundKey[]> {
    return invoke<FoundKey[]>("keys_scan_cmd");
  },
};

/** ready: stored and valid; partial: stored but some emulator still differs; missing. */
export function keyState(k: KeyStatus | undefined): "ready" | "attention" | "missing" {
  if (!k || !k.stored.length) return "missing";
  if (k.stored.some((f) => f.problem) || k.targets.some((t) => t.state !== "ok")) return "attention";
  return "ready";
}

/** Opens a folder (or the folder of a file) in the system file manager. */
export function openFolder(path: string): Promise<void> {
  return invoke<void>("open_folder_cmd", { path });
}
