//! Where a port keeps its things: install folder, the game files it was given and the save
//! folders it writes (inside the install folder in portable mode, or under the user's AppData /
//! ~/.local/share / ~/.config / Documents). Used by the port page so players see — and back up —
//! the right folders on desktop; Android only reports the app's own folder.

use serde::Serialize;
use std::fs;
use std::path::{Path, PathBuf};
use std::time::UNIX_EPOCH;

#[derive(Serialize, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct SaveCandidate {
    pub path: String,
    /// install | appdata | documents | home
    pub origin: String,
    pub files: u64,
    pub bytes: u64,
    /// newest file change (unix seconds)
    pub modified: Option<u64>,
}

/// Subfolders ports use for saves when they run portable.
const PORTABLE_SUBDIRS: &[&str] = &[
    "Save", "saves", "save", "savedata", "SaveData", "Saved/SaveGames", "Saved", "userfiles", "SAVEGAME", "user", "User", "portable", "config",
];

fn norm(s: &str) -> String {
    s.chars().filter(|c| c.is_ascii_alphanumeric()).collect::<String>().to_lowercase()
}

/// Child of `dir` whose name matches one of `names` ignoring case, spaces and punctuation.
fn child_like(dir: &Path, names: &[String]) -> Vec<PathBuf> {
    let wanted: Vec<String> = names.iter().map(|n| norm(n)).filter(|n| n.len() >= 3).collect();
    fs::read_dir(dir)
        .map(|r| {
            r.flatten()
                .filter(|e| e.file_type().map_or(false, |t| t.is_dir()))
                .filter(|e| {
                    let n = norm(&e.file_name().to_string_lossy());
                    wanted.iter().any(|w| *w == n)
                })
                .map(|e| e.path())
                .collect()
        })
        .unwrap_or_default()
}

fn stats(p: &Path) -> (u64, u64, Option<u64>) {
    let mut files = 0;
    let mut bytes = 0;
    let mut newest: Option<u64> = None;
    for e in walkdir::WalkDir::new(p).max_depth(6).into_iter().flatten().take(20_000) {
        if !e.file_type().is_file() {
            continue;
        }
        if let Ok(m) = e.metadata() {
            files += 1;
            bytes += m.len();
            if let Some(t) = m.modified().ok().and_then(|t| t.duration_since(UNIX_EPOCH).ok()).map(|d| d.as_secs()) {
                newest = Some(newest.map_or(t, |n: u64| n.max(t)));
            }
        }
    }
    (files, bytes, newest)
}

/// Save folder candidates for a port. `names` are the ways the port may name its folder
/// (executable stem, project name, port id); install_dir is the port's own folder.
pub fn save_candidates(install_dir: Option<&Path>, names: &[String]) -> Vec<SaveCandidate> {
    let mut out: Vec<(PathBuf, &'static str)> = Vec::new();
    if let Some(dir) = install_dir.filter(|d| d.is_dir()) {
        for sub in PORTABLE_SUBDIRS {
            let p = dir.join(sub);
            if p.is_dir() {
                out.push((p, "install"));
            }
        }
    }
    let mut bases: Vec<(PathBuf, &'static str)> = Vec::new();
    for b in [dirs::config_dir(), dirs::data_dir(), dirs::data_local_dir()].into_iter().flatten() {
        bases.push((b, "appdata"));
    }
    if let Some(d) = dirs::document_dir() {
        bases.push((d.join("My Games"), "documents"));
        bases.push((d, "documents"));
    }
    if let Some(h) = dirs::home_dir() {
        bases.push((h.join("Saved Games"), "home"));
        bases.push((h.clone(), "home"));
    }
    let dotted: Vec<String> = names.iter().map(|n| format!(".{}", n)).collect();
    for (base, origin) in bases {
        let list = if origin == "home" && base.file_name().map_or(true, |n| n != "Saved Games") { &dotted } else { names };
        for p in child_like(&base, list) {
            if !out.iter().any(|(q, _)| *q == p) {
                out.push((p, origin));
            }
        }
    }
    out.into_iter()
        .map(|(p, origin)| {
            let (files, bytes, modified) = stats(&p);
            SaveCandidate { path: p.to_string_lossy().to_string(), origin: origin.into(), files, bytes, modified }
        })
        .collect()
}

#[tauri::command]
pub async fn port_save_candidates_cmd(install_dir: Option<String>, names: Vec<String>) -> Result<Vec<SaveCandidate>, String> {
    tauri::async_runtime::spawn_blocking(move || {
        let dir = install_dir.filter(|s| !s.is_empty()).map(PathBuf::from);
        let mut names = names;
        names.retain(|n| norm(n).len() >= 3);
        names.dedup();
        save_candidates(dir.as_deref(), &names)
    })
    .await
    .map_err(|e| e.to_string())
}

/// Opens an existing folder in the system file manager (a file opens its folder).
#[tauri::command]
pub fn open_folder_cmd(path: String) -> Result<(), String> {
    let p = PathBuf::from(&path);
    let dir = if p.is_dir() { p } else { p.parent().map(Path::to_path_buf).filter(|d| d.is_dir()).ok_or("A pasta não existe mais.")? };
    #[cfg(target_os = "windows")]
    let cmd = "explorer";
    #[cfg(target_os = "macos")]
    let cmd = "open";
    #[cfg(all(unix, not(target_os = "macos")))]
    let cmd = "xdg-open";
    std::process::Command::new(cmd).arg(&dir).spawn().map(|_| ()).map_err(|e| e.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn finds_portable_and_named_folders() {
        let d = std::env::temp_dir().join(format!("mc-pf-{}", std::process::id()));
        let _ = fs::remove_dir_all(&d);
        fs::create_dir_all(d.join("install/saves")).unwrap();
        fs::write(d.join("install/saves/slot1.sav"), b"1234").unwrap();
        let c = save_candidates(Some(&d.join("install")), &["Ship of Harkinian".into()]);
        assert_eq!(c.len(), 1);
        assert_eq!(c[0].origin, "install");
        assert_eq!((c[0].files, c[0].bytes), (1, 4));
        fs::create_dir_all(d.join("Ship Of Harkinian")).unwrap();
        assert_eq!(child_like(&d, &["ship-of-harkinian".into()]).len(), 1);
        let _ = fs::remove_dir_all(d);
    }
}
