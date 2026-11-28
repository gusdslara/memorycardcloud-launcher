/** Keys, BIOS and firmware vault (src-tauri/src/keys_vault.rs). */
export interface StoredKeyFile {
  name: string;
  path: string;
  size: number;
  /** Why the stored file looks wrong (null = valid) */
  problem: string | null;
}

export interface KeyTarget {
  label: string;
  path: string;
  state: "ok" | "missing" | "different";
}

export interface KeyStatus {
  id: string;
  /** rom_identify platform id */
  console: string;
  kind: "keys" | "bios" | "firmware";
  name: string;
  description: string;
  howTo: string;
  manualStep: string | null;
  multi: boolean;
  stored: StoredKeyFile[];
  targets: KeyTarget[];
  pendingEmulators: string[];
}

export interface FoundKey {
  id: string;
  name: string;
  path: string;
  size: number;
}
