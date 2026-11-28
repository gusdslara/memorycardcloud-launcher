//! Keys, BIOS and firmware vault: one place in the app for the files the player dumps from their
//! own consoles. Files are validated (size / magic / content), copied to `<app data>/keys/<id>/`
//! and then applied where every consumer looks for them: the portable emulators MemoryCard
//! installs (`<emulators>/<id>/…`) and the per-user folders the command-line tools read
//! (`~/.switch`, `~/.3ds`). Nothing here is ever uploaded: these files stay on this device.

use serde::Serialize;
use std::fs;
use std::io::Read;
use std::path::{Path, PathBuf};
use tauri::{AppHandle, Manager};

#[derive(Clone, Copy)]
enum Target {
    /// `~/<dir>/<file>`: read by nsz, NSTool, hactool, ctrtool…
    Home(&'static str),
    /// `<emulators dir>/<emulator id>/<subdir>/<file>` for every listed emulator that is installed
    Emu(&'static [&'static str], &'static str),
}

struct KeySpec {
    id: &'static str,
    /// rom_identify platform id
    console: &'static str,
    /// keys | bios | firmware
    kind: &'static str,
    name: &'static str,
    description: &'static str,
    /// Accepted file names (case-insensitive regex)
    pattern: &'static str,
    /// Stored / applied under this name (None = keep the original name)
    canonical: Option<&'static str>,
    /// Valid sizes in bytes (empty = any)
    sizes: &'static [u64],
    magic: Option<&'static [u8]>,
    /// Text that must appear in the file (keys files)
    contains: Option<&'static str>,
    /// Several files may live under this id (BIOS of different regions)
    multi: bool,
    targets: &'static [Target],
    how_to: &'static str,
    /// Where the player finishes the setup when nothing can be applied automatically
    manual_step: &'static str,
}

const YUZU_FAMILY: &[&str] = &["eden", "citron"];
const CITRA_FAMILY: &[&str] = &["azahar", "lime3ds", "citra"];

const SPECS: &[KeySpec] = &[
    KeySpec {
        id: "switch-prod-keys",
        console: "switch",
        kind: "keys",
        name: "prod.keys (Switch)",
        description: "Chaves do console. Usadas pelo Eden, Citron e Ryujinx e pelas ferramentas nsz e NSTool (descomprimir NSZ, extrair exefs/romfs).",
        pattern: r"^(prod\.keys|keys\.txt)$",
        canonical: Some("prod.keys"),
        sizes: &[],
        magic: None,
        contains: Some("header_key"),
        multi: false,
        targets: &[
            Target::Home(".switch"),
            Target::Emu(YUZU_FAMILY, "user/keys"),
            Target::Emu(&["ryujinx"], "portable/system"),
        ],
        how_to: "Extraia do seu Switch desbloqueado com o Lockpick_RCM (fica em sd:/switch/prod.keys).",
        manual_step: "",
    },
    KeySpec {
        id: "switch-title-keys",
        console: "switch",
        kind: "keys",
        name: "title.keys (Switch)",
        description: "Chaves dos jogos e atualizações comprados. Opcional: ajuda a abrir NSP sem ticket.",
        pattern: r"^title\.keys$",
        canonical: Some("title.keys"),
        sizes: &[],
        magic: None,
        contains: Some("="),
        multi: false,
        targets: &[
            Target::Home(".switch"),
            Target::Emu(YUZU_FAMILY, "user/keys"),
            Target::Emu(&["ryujinx"], "portable/system"),
        ],
        how_to: "Gerado pelo Lockpick_RCM junto com o prod.keys (sd:/switch/title.keys).",
        manual_step: "",
    },
    KeySpec {
        id: "switch-firmware",
        console: "switch",
        kind: "firmware",
        name: "Firmware do Switch (.zip)",
        description: "Firmware do seu console. Os emuladores de Switch pedem a mesma versão (ou mais nova) que a dos jogos.",
        pattern: r"(?i)^.*firmware.*\.zip$",
        canonical: None,
        sizes: &[],
        magic: Some(b"PK"),
        contains: None,
        multi: false,
        targets: &[],
        how_to: "Exporte com o TegraExplorer ou o DBI no seu Switch e compacte a pasta em .zip.",
        manual_step: "No Eden/Citron: Ferramentas → Instalar firmware. No Ryujinx: Ferramentas → Instalar firmware → de um ZIP.",
    },
    KeySpec {
        id: "3ds-aes-keys",
        console: "3ds",
        kind: "keys",
        name: "aes_keys.txt (3DS)",
        description: "Chaves do 3DS. Permitem ao Azahar abrir jogos criptografados e ao ctrtool extrair romfs/exefs.",
        pattern: r"^aes_keys\.txt$",
        canonical: Some("aes_keys.txt"),
        sizes: &[],
        magic: None,
        contains: Some("slot0x"),
        multi: false,
        targets: &[Target::Home(".3ds"), Target::Emu(CITRA_FAMILY, "user/sysdata")],
        how_to: "Gere no seu 3DS com o GodMode9 (Scripts → aes_keys) e copie de sd:/gm9/out.",
        manual_step: "",
    },
    KeySpec {
        id: "3ds-seeddb",
        console: "3ds",
        kind: "keys",
        name: "seeddb.bin (3DS)",
        description: "Seeds de jogos digitais mais novos (necessário para alguns títulos da eShop).",
        pattern: r"^seeddb\.bin$",
        canonical: Some("seeddb.bin"),
        sizes: &[],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Home(".3ds"), Target::Emu(CITRA_FAMILY, "user/sysdata")],
        how_to: "Gere com o GodMode9 (SEEDDB → Build) a partir do seu console.",
        manual_step: "",
    },
    KeySpec {
        id: "wiiu-keys",
        console: "wiiu",
        kind: "keys",
        name: "keys.txt (Wii U)",
        description: "Chaves de disco/título que o Cemu usa para abrir WUD/WUX e títulos criptografados.",
        pattern: r"^keys\.txt$",
        canonical: Some("keys.txt"),
        sizes: &[],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["cemu"], "")],
        how_to: "Uma chave por linha (32 caracteres hexadecimais), tirada do seu Wii U com o dumpling / disc2app.",
        manual_step: "",
    },
    KeySpec {
        id: "ps1-bios",
        console: "ps1",
        kind: "bios",
        name: "BIOS de PlayStation",
        description: "BIOS do PS1 (scph1001.bin, scph5501.bin, scph7502.bin…). Usada pelo DuckStation e por alguns ports.",
        pattern: r"(?i)^(scph|psxonpsp|ps1_rom|openbios).*\.bin$",
        canonical: None,
        sizes: &[524_288],
        magic: None,
        contains: None,
        multi: true,
        targets: &[Target::Emu(&["duckstation"], "bios")],
        how_to: "Extraia do seu PS1/PS2 com o caetla ou o ps1-bios-dumper (512 KB).",
        manual_step: "",
    },
    KeySpec {
        id: "ps2-bios",
        console: "ps2",
        kind: "bios",
        name: "BIOS de PlayStation 2",
        description: "BIOS do PS2 (4 MB). Obrigatória no PCSX2, ARMSX2 e NetherSX2.",
        pattern: r"(?i)^.*\.(bin|rom0)$",
        canonical: None,
        sizes: &[4_194_304],
        magic: None,
        contains: None,
        multi: true,
        targets: &[Target::Emu(&["pcsx2"], "bios")],
        how_to: "Extraia do seu PS2 com o BIOS Dumper do PCSX2 (roda no console via uLaunchELF).",
        manual_step: "No Android (ARMSX2/NetherSX2) escolha a BIOS no primeiro uso do emulador.",
    },
    KeySpec {
        id: "ps3-firmware",
        console: "ps3",
        kind: "firmware",
        name: "Firmware do PS3 (PS3UPDAT.PUP)",
        description: "Firmware oficial que o RPCS3 instala antes de rodar qualquer jogo.",
        pattern: r"(?i)^ps3updat.*\.pup$",
        canonical: Some("PS3UPDAT.PUP"),
        sizes: &[],
        magic: Some(b"SCEUF"),
        contains: None,
        multi: false,
        targets: &[],
        how_to: "Baixe do site oficial da PlayStation (Atualização do sistema PS3).",
        manual_step: "No RPCS3: File → Install Firmware e escolha o PS3UPDAT.PUP guardado aqui.",
    },
    KeySpec {
        id: "psvita-firmware",
        console: "psvita",
        kind: "firmware",
        name: "Firmware do PS Vita (PSVUPDAT.PUP)",
        description: "Firmware que o Vita3K instala no primeiro uso (e o pacote de fontes PSP2UPDAT).",
        pattern: r"(?i)^(psvupdat|psp2updat).*\.pup$",
        canonical: None,
        sizes: &[],
        magic: Some(b"SCEUF"),
        contains: None,
        multi: true,
        targets: &[],
        how_to: "Baixe do site oficial da PlayStation (Atualização do sistema PS Vita).",
        manual_step: "No Vita3K: File → Install Firmware.",
    },
    KeySpec {
        id: "dc-boot",
        console: "dreamcast",
        kind: "bios",
        name: "BIOS do Dreamcast (dc_boot.bin)",
        description: "Opcional no Flycast (ele tem uma BIOS HLE), mas melhora a compatibilidade.",
        pattern: r"(?i)^dc_boot\.bin$",
        canonical: Some("dc_boot.bin"),
        sizes: &[2_097_152],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["flycast"], "data")],
        how_to: "Extraia do seu Dreamcast (dreamcast BIOS dumper via disco ou serial).",
        manual_step: "",
    },
    KeySpec {
        id: "dc-flash",
        console: "dreamcast",
        kind: "bios",
        name: "Flash do Dreamcast (dc_flash.bin)",
        description: "Configurações de idioma e região que acompanham a BIOS do Dreamcast.",
        pattern: r"(?i)^dc_flash\.bin$",
        canonical: Some("dc_flash.bin"),
        sizes: &[131_072],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["flycast"], "data")],
        how_to: "Vem junto com o dump da BIOS do seu Dreamcast.",
        manual_step: "",
    },
    KeySpec {
        id: "saturn-bios",
        console: "saturn",
        kind: "bios",
        name: "BIOS do Saturn",
        description: "BIOS do Sega Saturn (sega_101.bin JP, mpr-17933.bin US/EU). Ports e emuladores de Saturn pedem.",
        pattern: r"(?i)^(sega_10[01]|mpr-1793[3-9]|saturn).*\.bin$",
        canonical: None,
        sizes: &[524_288],
        magic: None,
        contains: None,
        multi: true,
        targets: &[],
        how_to: "Extraia do seu Saturn com um cartucho de dump (ex.: Action Replay + programa de dump).",
        manual_step: "Aponte o arquivo guardado aqui na configuração de BIOS do emulador ou do port.",
    },
    KeySpec {
        id: "segacd-bios",
        console: "segacd",
        kind: "bios",
        name: "BIOS do Sega CD / Mega-CD",
        description: "BIOS por região (bios_CD_U/E/J.bin). Necessária para jogos de Sega CD.",
        pattern: r"(?i)^(bios_cd_[uej]|us_scd|eu_mcd|jp_mcd|mpr-).*\.bin$",
        canonical: None,
        sizes: &[131_072],
        magic: None,
        contains: None,
        multi: true,
        targets: &[],
        how_to: "Extraia do seu Sega CD / Mega-CD.",
        manual_step: "Aponte o arquivo guardado aqui na configuração de BIOS do emulador.",
    },
    KeySpec {
        id: "gba-bios",
        console: "gba",
        kind: "bios",
        name: "BIOS do Game Boy Advance",
        description: "Opcional no mGBA (tem BIOS própria); alguns jogos ficam mais fiéis com a original.",
        pattern: r"(?i)^gba_bios\.bin$",
        canonical: Some("gba_bios.bin"),
        sizes: &[16_384],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["mgba"], "bios")],
        how_to: "Extraia do seu GBA / DS com um flashcart.",
        manual_step: "",
    },
    KeySpec {
        id: "nds-bios7",
        console: "nds",
        kind: "bios",
        name: "BIOS ARM7 do DS (bios7.bin)",
        description: "Opcional no melonDS; necessária para modo DSi e Wi-Fi.",
        pattern: r"(?i)^bios7\.bin$",
        canonical: Some("bios7.bin"),
        sizes: &[16_384],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["melonds"], "bios")],
        how_to: "Extraia do seu DS com o DSi/DS BIOS dumper (homebrew).",
        manual_step: "No melonDS: Configurações → Emulação → DS-mode, aponte para a pasta bios.",
    },
    KeySpec {
        id: "nds-bios9",
        console: "nds",
        kind: "bios",
        name: "BIOS ARM9 do DS (bios9.bin)",
        description: "Par do bios7.bin para o melonDS.",
        pattern: r"(?i)^bios9\.bin$",
        canonical: Some("bios9.bin"),
        sizes: &[4_096],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["melonds"], "bios")],
        how_to: "Extraia do seu DS com o DS BIOS dumper (homebrew).",
        manual_step: "",
    },
    KeySpec {
        id: "nds-firmware",
        console: "nds",
        kind: "firmware",
        name: "Firmware do DS (firmware.bin)",
        description: "Firmware do DS (perfil do usuário e Wi-Fi).",
        pattern: r"(?i)^firmware\.bin$",
        canonical: Some("firmware.bin"),
        sizes: &[131_072, 262_144, 524_288],
        magic: None,
        contains: None,
        multi: false,
        targets: &[Target::Emu(&["melonds"], "bios")],
        how_to: "Extraia do seu DS com o DS firmware dumper (homebrew).",
        manual_step: "",
    },
    KeySpec {
        id: "xbox-mcpx",
        console: "xbox",
        kind: "bios",
        name: "MCPX Boot ROM (Xbox)",
        description: "mcpx_1.0.bin (512 bytes). O xemu precisa dela junto com a BIOS e o HD.",
        pattern: r"(?i)^mcpx.*\.bin$",
        canonical: None,
        sizes: &[512],
        magic: None,
        contains: None,
        multi: false,
        targets: &[],
        how_to: "Extraia do seu Xbox (o dump do MCPX exige modchip ou softmod com ferramenta própria).",
        manual_step: "No xemu: Machine → Settings → System, aponte o MCPX Boot ROM guardado aqui.",
    },
    KeySpec {
        id: "xbox-bios",
        console: "xbox",
        kind: "bios",
        name: "BIOS do Xbox (Complex 4627)",
        description: "Flash ROM do Xbox original (256 KB ou 1 MB) para o xemu.",
        pattern: r"(?i)^.*\.bin$",
        canonical: None,
        sizes: &[262_144, 1_048_576],
        magic: None,
        contains: None,
        multi: true,
        targets: &[],
        how_to: "Extraia do seu Xbox com o softmod (Rocky5 / XBMC: Dump BIOS).",
        manual_step: "No xemu: Machine → Settings → System, aponte a Flash ROM guardada aqui.",
    },
];

fn spec(id: &str) -> Option<&'static KeySpec> {
    SPECS.iter().find(|s| s.id == id)
}

fn vault_root(app: &AppHandle) -> Result<PathBuf, String> {
    let d = app.path().app_data_dir().map_err(|e| e.to_string())?.join("keys");
    fs::create_dir_all(&d).map_err(|e| e.to_string())?;
    Ok(d)
}

fn name_matches(s: &KeySpec, name: &str) -> bool {
    regex::Regex::new(&format!("(?i){}", s.pattern)).map(|r| r.is_match(name)).unwrap_or(false)
}

/// Why a file is not a valid `s` (None = valid).
fn validate(s: &KeySpec, p: &Path) -> Option<String> {
    let meta = match fs::metadata(p) {
        Ok(m) if m.is_file() => m,
        _ => return Some("Arquivo não encontrado.".into()),
    };
    let size = meta.len();
    if !s.sizes.is_empty() && !s.sizes.contains(&size) {
        let want: Vec<String> = s.sizes.iter().map(|b| human(*b)).collect();
        return Some(format!("Tamanho {} não confere (esperado {}).", human(size), want.join(" ou ")));
    }
    if let Some(m) = s.magic {
        let mut head = vec![0u8; m.len()];
        let ok = fs::File::open(p).and_then(|mut f| f.read_exact(&mut head)).is_ok() && head == m;
        if !ok {
            return Some("O conteúdo não é do tipo esperado.".into());
        }
    }
    if s.kind == "keys" {
        if size > 4 << 20 {
            return Some("Arquivo grande demais para um arquivo de chaves.".into());
        }
        let text = fs::read(p).map(|b| String::from_utf8_lossy(&b).to_lowercase()).unwrap_or_default();
        if let Some(c) = s.contains {
            if !text.contains(c) {
                return Some(format!("Não parece um {} válido (falta \"{}\").", s.name, c));
            }
        }
        if s.id == "wiiu-keys" && !text.lines().any(|l| l.split(['#', '/']).next().map_or(false, |k| k.trim().len() == 32 && k.trim().chars().all(|c| c.is_ascii_hexdigit()))) {
            return Some("Nenhuma chave de 32 caracteres hexadecimais encontrada.".into());
        }
    }
    None
}

fn human(b: u64) -> String {
    if b >= 1 << 20 {
        format!("{} MB", b >> 20)
    } else if b >= 1024 {
        format!("{} KB", b >> 10)
    } else {
        format!("{} bytes", b)
    }
}

fn same_content(a: &Path, b: &Path) -> bool {
    match (fs::metadata(a), fs::metadata(b)) {
        (Ok(x), Ok(y)) if x.len() == y.len() => {
            if x.len() > 64 << 20 {
                return true;
            }
            fs::read(a).ok() == fs::read(b).ok()
        }
        _ => false,
    }
}

#[derive(Serialize, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct StoredFile {
    pub name: String,
    pub path: String,
    pub size: u64,
    /// Why the stored file looks wrong (None = valid)
    pub problem: Option<String>,
}

#[derive(Serialize, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct TargetStatus {
    /// "Eden", "Ferramentas (~/.switch)"…
    pub label: String,
    pub path: String,
    /// ok | missing | different
    pub state: String,
}

#[derive(Serialize, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct KeyStatus {
    pub id: String,
    pub console: String,
    pub kind: String,
    pub name: String,
    pub description: String,
    pub how_to: String,
    pub manual_step: Option<String>,
    pub multi: bool,
    pub stored: Vec<StoredFile>,
    pub targets: Vec<TargetStatus>,
    /// Emulators that would receive the file once installed
    pub pending_emulators: Vec<String>,
}

fn emu_label(id: &str) -> String {
    match id {
        "eden" => "Eden",
        "citron" => "Citron",
        "ryujinx" => "Ryujinx",
        "azahar" => "Azahar",
        "lime3ds" => "Lime3DS",
        "citra" => "Citra",
        "cemu" => "Cemu",
        "duckstation" => "DuckStation",
        "pcsx2" => "PCSX2",
        "flycast" => "Flycast",
        "mgba" => "mGBA",
        "melonds" => "melonDS",
        other => other,
    }
    .to_string()
}

fn stored_files(app: &AppHandle, s: &KeySpec) -> Vec<StoredFile> {
    let Ok(root) = vault_root(app) else { return Vec::new() };
    let dir = root.join(s.id);
    let mut v: Vec<StoredFile> = fs::read_dir(&dir)
        .map(|r| {
            r.flatten()
                .map(|e| e.path())
                .filter(|p| p.is_file())
                .map(|p| StoredFile {
                    name: p.file_name().map(|n| n.to_string_lossy().to_string()).unwrap_or_default(),
                    path: p.to_string_lossy().to_string(),
                    size: fs::metadata(&p).map(|m| m.len()).unwrap_or(0),
                    problem: validate(s, &p),
                })
                .collect()
        })
        .unwrap_or_default();
    v.sort_by(|a, b| a.name.cmp(&b.name));
    v
}

/// (label, destination folder) for every target that exists on this device.
fn target_dirs(app: &AppHandle, s: &KeySpec) -> (Vec<(String, PathBuf)>, Vec<String>) {
    let mut out = Vec::new();
    let mut pending = Vec::new();
    let emus = crate::emulators_manager::get_emulators_dir(app).ok();
    for t in s.targets {
        match *t {
            Target::Home(dir) => {
                if let Some(h) = dirs::home_dir() {
                    out.push((format!("Ferramentas (~/{})", dir), h.join(dir)));
                }
            }
            Target::Emu(ids, sub) => {
                for id in ids {
                    let installed = emus.as_ref().map(|e| e.join(id)).filter(|p| p.is_dir());
                    match installed {
                        Some(base) => out.push((emu_label(id), if sub.is_empty() { base } else { base.join(sub) })),
                        None => {
                            // the yuzu/citra families list sibling forks: name only the main one
                            if !matches!(*id, "citron" | "lime3ds" | "citra") {
                                pending.push(emu_label(id));
                            }
                        }
                    }
                }
            }
        }
    }
    (out, pending)
}

fn status_of(app: &AppHandle, s: &KeySpec) -> KeyStatus {
    let stored = stored_files(app, s);
    let (dirs_, pending) = target_dirs(app, s);
    let mut targets = Vec::new();
    for (label, dir) in &dirs_ {
        for f in stored.iter().filter(|f| f.problem.is_none()) {
            let dest = dir.join(&f.name);
            let state = if !dest.exists() {
                "missing"
            } else if same_content(Path::new(&f.path), &dest) {
                "ok"
            } else {
                "different"
            };
            targets.push(TargetStatus { label: label.clone(), path: dest.to_string_lossy().to_string(), state: state.into() });
        }
    }
    KeyStatus {
        id: s.id.into(),
        console: s.console.into(),
        kind: s.kind.into(),
        name: s.name.into(),
        description: s.description.into(),
        how_to: s.how_to.into(),
        manual_step: (!s.manual_step.is_empty()).then(|| s.manual_step.to_string()),
        multi: s.multi,
        stored,
        targets,
        pending_emulators: pending,
    }
}

/// Copies the valid stored files to every target. `force` also replaces a different file
/// already there (the player chose to); otherwise those are left alone and reported.
fn deploy(app: &AppHandle, s: &KeySpec, force: bool) -> Result<(), String> {
    let stored = stored_files(app, s);
    let (dirs_, _) = target_dirs(app, s);
    let mut errors = Vec::new();
    for (label, dir) in dirs_ {
        for f in stored.iter().filter(|f| f.problem.is_none()) {
            let dest = dir.join(&f.name);
            if dest.exists() && (!force || same_content(Path::new(&f.path), &dest)) {
                continue;
            }
            if let Err(e) = fs::create_dir_all(&dir).and_then(|_| fs::copy(&f.path, &dest).map(|_| ())) {
                errors.push(format!("{}: {}", label, e));
            }
        }
    }
    if errors.is_empty() {
        Ok(())
    } else {
        Err(errors.join(" | "))
    }
}

#[tauri::command]
pub fn keys_status_cmd(app: AppHandle) -> Vec<KeyStatus> {
    SPECS.iter().map(|s| status_of(&app, s)).collect()
}

/// Imports one file into the vault (validated) and applies it right away.
#[tauri::command]
pub fn keys_import_cmd(app: AppHandle, id: String, path: String) -> Result<KeyStatus, String> {
    let s = spec(&id).ok_or("Tipo de arquivo desconhecido")?;
    let src = PathBuf::from(&path);
    if let Some(problem) = validate(s, &src) {
        return Err(problem);
    }
    let name = s
        .canonical
        .map(String::from)
        .or_else(|| src.file_name().map(|n| n.to_string_lossy().to_string()))
        .ok_or("Nome de arquivo inválido")?;
    let dir = vault_root(&app)?.join(s.id);
    if !s.multi && dir.exists() {
        let _ = fs::remove_dir_all(&dir);
    }
    fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    fs::copy(&src, dir.join(&name)).map_err(|e| format!("Não foi possível guardar: {}", e))?;
    deploy(&app, s, false)?;
    Ok(status_of(&app, s))
}

/// Which spec a file belongs to, by name then by validation (a PS2 BIOS is just "*.bin").
fn classify(p: &Path) -> Option<&'static KeySpec> {
    let name = p.file_name()?.to_string_lossy().to_string();
    SPECS.iter().find(|s| name_matches(s, &name) && validate(s, p).is_none())
}

#[tauri::command]
pub fn keys_import_auto_cmd(app: AppHandle, path: String) -> Result<KeyStatus, String> {
    let p = PathBuf::from(&path);
    let s = classify(&p).ok_or("Não reconheci esse arquivo como chave, BIOS ou firmware suportado (confira o nome e o tamanho).")?;
    keys_import_cmd(app, s.id.into(), path)
}

#[tauri::command]
pub fn keys_remove_cmd(app: AppHandle, id: String, name: Option<String>) -> Result<KeyStatus, String> {
    let s = spec(&id).ok_or("Tipo de arquivo desconhecido")?;
    let dir = vault_root(&app)?.join(s.id);
    match name {
        // only a plain file name inside the vault folder
        Some(n) if !n.contains(['/', '\\']) && n != ".." => {
            let _ = fs::remove_file(dir.join(n));
        }
        _ => {
            let _ = fs::remove_dir_all(&dir);
        }
    }
    Ok(status_of(&app, s))
}

#[tauri::command]
pub fn keys_apply_cmd(app: AppHandle, id: Option<String>, force: bool) -> Result<Vec<KeyStatus>, String> {
    let mut errors = Vec::new();
    for s in SPECS.iter().filter(|s| id.as_deref().map_or(true, |i| i == s.id)) {
        if let Err(e) = deploy(&app, s, force) {
            errors.push(e);
        }
    }
    if !errors.is_empty() {
        return Err(errors.join(" | "));
    }
    Ok(SPECS.iter().map(|s| status_of(&app, s)).collect())
}

#[tauri::command]
pub fn keys_vault_dir_cmd(app: AppHandle) -> Result<String, String> {
    vault_root(&app).map(|p| p.to_string_lossy().to_string())
}

#[derive(Serialize, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct FoundKey {
    pub id: String,
    pub name: String,
    pub path: String,
    pub size: u64,
}

/// Folders where players and emulators usually keep these files.
fn scan_roots() -> Vec<(PathBuf, usize)> {
    let mut v: Vec<(PathBuf, usize)> = Vec::new();
    let home = dirs::home_dir();
    if let Some(h) = &home {
        for d in [".switch", ".3ds"] {
            v.push((h.join(d), 1));
        }
    }
    for base in [dirs::config_dir(), dirs::data_dir(), dirs::data_local_dir()].into_iter().flatten() {
        for emu in [
            "yuzu", "eden", "citron", "suyu", "sudachi", "Ryujinx", "Citra", "citra-emu", "azahar-emu", "Azahar", "lime3ds-emu", "Lime3DS", "Cemu",
            "duckstation", "DuckStation", "PCSX2", "flycast", "melonDS", "mGBA", "xemu", "rpcs3", "Vita3K",
        ] {
            v.push((base.join(emu), 4));
        }
    }
    for base in [dirs::download_dir(), dirs::desktop_dir(), dirs::document_dir()].into_iter().flatten() {
        v.push((base, 3));
    }
    v
}

#[tauri::command]
pub async fn keys_scan_cmd(app: AppHandle) -> Result<Vec<FoundKey>, String> {
    let vault = vault_root(&app)?;
    let stored: Vec<(String, u64)> = SPECS
        .iter()
        .flat_map(|s| stored_files(&app, s))
        .map(|f| (f.name.to_lowercase(), f.size))
        .collect();
    tauri::async_runtime::spawn_blocking(move || {
        let mut found: Vec<FoundKey> = Vec::new();
        for (root, depth) in scan_roots() {
            if !root.is_dir() {
                continue;
            }
            for e in walkdir::WalkDir::new(&root).max_depth(depth).into_iter().filter_entry(|e| !e.path().starts_with(&vault)).flatten() {
                if !e.file_type().is_file() {
                    continue;
                }
                let size = e.metadata().map(|m| m.len()).unwrap_or(0);
                // keys/BIOS are small; firmware (.pup/.zip) only by name
                let name = e.file_name().to_string_lossy().to_string();
                let lower = name.to_lowercase();
                let cheap = lower.ends_with(".keys") || lower.ends_with(".txt") || lower.ends_with(".bin") || lower.ends_with(".rom0") || lower.ends_with(".pup") || lower.ends_with(".zip");
                if !cheap || (size > 8 << 20 && !lower.ends_with(".pup") && !lower.ends_with(".zip")) {
                    continue;
                }
                // a generic *.bin only counts when it sits in a bios/keys-like folder
                let parent = e.path().parent().map(|p| p.to_string_lossy().to_lowercase()).unwrap_or_default();
                if lower.ends_with(".bin") && !(parent.contains("bios") || parent.contains("sysdata") || parent.contains("keys") || parent.contains("system") || parent.contains("data") || lower.starts_with("scph") || lower.contains("bios")) {
                    continue;
                }
                let Some(s) = classify(e.path()) else { continue };
                if stored.iter().any(|(n, sz)| *n == lower && *sz == size) || found.iter().any(|f| f.id == s.id && f.size == size && f.name.eq_ignore_ascii_case(&name)) {
                    continue;
                }
                found.push(FoundKey { id: s.id.into(), name, path: e.path().to_string_lossy().to_string(), size });
                if found.len() >= 80 {
                    return found;
                }
            }
        }
        found
    })
    .await
    .map_err(|e| e.to_string())
}

/// Used by the converters: keys present in the vault or where the tools read them.
pub fn has_switch_keys() -> bool {
    dirs::home_dir().map_or(false, |h| ["prod.keys", "keys.txt"].iter().any(|k| h.join(".switch").join(k).exists()))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn classifies_and_validates() {
        let d = std::env::temp_dir().join(format!("mc-keys-{}", std::process::id()));
        let _ = fs::remove_dir_all(&d);
        fs::create_dir_all(&d).unwrap();
        let prod = d.join("prod.keys");
        fs::write(&prod, "header_key = 00112233\nkey_area_key_application_00 = aa\n").unwrap();
        assert_eq!(classify(&prod).map(|s| s.id), Some("switch-prod-keys"));
        let bad = d.join("title.keys");
        fs::write(&bad, "nothing here").unwrap();
        assert!(classify(&bad).is_none());
        let ps2 = d.join("SCPH-39001.bin");
        fs::write(&ps2, vec![0u8; 4_194_304]).unwrap();
        assert_eq!(classify(&ps2).map(|s| s.id), Some("ps2-bios"));
        let ps1 = d.join("scph1001.bin");
        fs::write(&ps1, vec![0u8; 524_288]).unwrap();
        assert_eq!(classify(&ps1).map(|s| s.id), Some("ps1-bios"));
        let wrong = d.join("scph5501.bin");
        fs::write(&wrong, vec![0u8; 1000]).unwrap();
        assert!(classify(&wrong).is_none());
        let wiiu = d.join("keys.txt");
        fs::write(&wiiu, "d7b00402659ba2abd2cb0db27fa2b656 # game\n").unwrap();
        assert_eq!(classify(&wiiu).map(|s| s.id), Some("wiiu-keys"));
        let pup = d.join("PS3UPDAT.PUP");
        fs::write(&pup, b"SCEUF\0\0\0rest").unwrap();
        assert_eq!(classify(&pup).map(|s| s.id), Some("ps3-firmware"));
        let _ = fs::remove_dir_all(d);
    }

    #[test]
    fn every_spec_pattern_compiles() {
        for s in SPECS {
            assert!(regex::Regex::new(&format!("(?i){}", s.pattern)).is_ok(), "{}", s.id);
        }
    }
}
