/**
 * Per-console guide for the Tools page: which formats are worth keeping, which tools prepare
 * the games and which keys/BIOS the emulators and ports ask for. Platform ids are the
 * rom_identify ones (romPlatforms.PLATFORMS).
 */
import type { ToolId } from "../types/organizer";

export interface FormatTip {
  /** "CHD", "ISO", "ExeFS + RomFS"… */
  format: string;
  note: string;
}

export interface ConsoleGuide {
  /** One-line summary of what this console's games need */
  summary: string;
  formats: FormatTip[];
  tools: ToolId[];
  /** keys_vault ids */
  keys: string[];
  /** Ordered, short how-to steps (pt-BR) */
  steps: string[];
}

export const CONSOLE_GUIDES: Record<string, ConsoleGuide> = {
  switch: {
    summary: "Ports de Switch pedem ExeFS + RomFS extraídos do seu jogo; emuladores abrem NSP/XCI. Tudo precisa do prod.keys do seu console.",
    formats: [
      { format: "ExeFS + RomFS", note: "O que os ports e mods (LayeredFS) usam. Extraia com o NSTool." },
      { format: "NSP / XCI", note: "Dump completo; o Eden, Citron e Ryujinx abrem direto." },
      { format: "NSZ / XCZ", note: "Versão comprimida sem perdas; descomprima antes de extrair romfs." },
    ],
    tools: ["nstool", "nsz"],
    keys: ["switch-prod-keys", "switch-title-keys", "switch-firmware"],
    steps: [
      "Importe o prod.keys (e o title.keys) do seu Switch em Chaves, BIOS e firmware.",
      "Se o dump for NSZ/XCZ, descomprima para NSP/XCI.",
      "Extraia exefs e romfs com o NSTool e aponte a pasta no port.",
    ],
  },
  "3ds": {
    summary: "Azahar abre .3ds/.cci/.cxi descriptografados e instala .cia. Ports e mods usam exefs/romfs.",
    formats: [
      { format: ".3ds / .cci", note: "Cartucho; roda direto no Azahar (descriptografado)." },
      { format: ".cia", note: "Para instalar no Azahar ou no 3DS desbloqueado." },
      { format: "ExeFS + RomFS", note: "Para ports, traduções e mods LayeredFS." },
    ],
    tools: ["ctrtool", "makerom"],
    keys: ["3ds-aes-keys", "3ds-seeddb"],
    steps: ["Importe o aes_keys.txt se o jogo estiver criptografado.", "Converta CIA ↔ .3ds com o makerom.", "Extraia exefs/romfs com o ctrtool para ports e mods."],
  },
  nds: {
    summary: "ROMs .nds rodam no melonDS; BIOS e firmware são opcionais (precisos para Wi-Fi e modo DSi).",
    formats: [{ format: ".nds", note: "Um arquivo por jogo; mantenha o .sav com o mesmo nome." }],
    tools: [],
    keys: ["nds-bios7", "nds-bios9", "nds-firmware"],
    steps: ["Importe bios7, bios9 e firmware se quiser Wi-Fi/DSi.", "Guarde as ROMs na biblioteca (Organizar jogos)."],
  },
  n64: {
    summary: "Recomps e decomps de N64 pedem a ROM .z64 (big endian), quase sempre a versão americana.",
    formats: [
      { format: ".z64", note: "Formato que os ports pedem." },
      { format: ".v64 / .n64", note: "Mesma ROM com bytes trocados: converta para .z64 (nativo no app)." },
    ],
    tools: [],
    keys: [],
    steps: ["Converta .v64/.n64 para .z64 em Converter.", "Confira a região que o port pede (geralmente EUA 1.0)."],
  },
  snes: {
    summary: "Ports de SNES pedem a ROM .sfc sem cabeçalho de copiadora.",
    formats: [{ format: ".sfc", note: "Sem cabeçalho (tamanho múltiplo de 1 KB)." }, { format: ".smc", note: "Pode ter 512 bytes de cabeçalho: remova em Converter." }],
    tools: [],
    keys: [],
    steps: ["Remova o cabeçalho de 512 bytes se o port recusar a ROM."],
  },
  nes: { summary: "ROMs .nes com cabeçalho iNES.", formats: [{ format: ".nes", note: "Um arquivo por jogo." }], tools: [], keys: [], steps: [] },
  gb: { summary: "ROMs de Game Boy (.gb).", formats: [{ format: ".gb", note: "Um arquivo por jogo." }], tools: [], keys: [], steps: [] },
  gbc: { summary: "ROMs de Game Boy Color (.gbc).", formats: [{ format: ".gbc", note: "Um arquivo por jogo." }], tools: [], keys: [], steps: [] },
  gba: {
    summary: "ROMs .gba; a BIOS original é opcional no mGBA.",
    formats: [{ format: ".gba", note: "Um arquivo por jogo." }],
    tools: [],
    keys: ["gba-bios"],
    steps: [],
  },
  gamecube: {
    summary: "Dolphin e os recomps de GameCube abrem ISO; RVZ é o formato sem perdas mais compacto.",
    formats: [
      { format: "RVZ", note: "Sem perdas e bem menor; padrão do Dolphin." },
      { format: "ISO / GCM", note: "Alguns ports só aceitam ISO." },
      { format: "Pasta (sys + files)", note: "Para mods e traduções." },
    ],
    tools: ["dolphin-tool"],
    keys: [],
    steps: ["Converta para RVZ para guardar; para ISO quando o port pedir.", "Extraia os arquivos do disco para mods."],
  },
  wii: {
    summary: "Mesmo caminho do GameCube: RVZ para guardar, ISO quando o port pede.",
    formats: [
      { format: "RVZ", note: "Sem perdas e bem menor." },
      { format: "ISO / WBFS", note: "WBFS é do USB Loader; converta para ISO se o port recusar." },
    ],
    tools: ["dolphin-tool"],
    keys: [],
    steps: ["Converta WBFS/RVZ para ISO quando o port pedir ISO."],
  },
  wiiu: {
    summary: "O Cemu abre pasta (code/content/meta), WUD/WUX e .wua; .wua junta tudo em um arquivo.",
    formats: [
      { format: ".wua", note: "Um arquivo com jogo + atualização + DLC (recomendado pelo Cemu)." },
      { format: "Pasta (code/content/meta)", note: "Formato extraído; ports e mods leem daqui." },
      { format: "WUD / WUX", note: "Imagem do disco; precisa do keys.txt." },
    ],
    tools: ["zarchive"],
    keys: ["wiiu-keys"],
    steps: ["Importe o keys.txt para abrir WUD/WUX.", "Compacte a pasta em .wua para guardar."],
  },
  ps1: {
    summary: "DuckStation e os ports de PS1 abrem CUE/BIN; CHD é igual e ocupa menos. EBOOT .pbp serve para PSP/Vita.",
    formats: [
      { format: "CHD", note: "Sem perdas, um arquivo por disco." },
      { format: "CUE + BIN", note: "Original do Redump; alguns ports só aceitam este." },
      { format: "PBP", note: "EBOOT para PSP, Vita e PS Classic (multi-disco)." },
    ],
    tools: ["chdman", "psxpackager"],
    keys: ["ps1-bios"],
    steps: ["Importe a BIOS do seu PS1 (scph*.bin).", "Converta para CHD para guardar; volte para CUE/BIN se o port pedir."],
  },
  ps2: {
    summary: "PCSX2 abre ISO e CHD; recomps de PS2 geralmente pedem ISO pura.",
    formats: [
      { format: "CHD", note: "Sem perdas, para o PCSX2." },
      { format: "ISO", note: "O que os recomps pedem." },
      { format: "CSO", note: "Comprimido; converta para ISO se o port recusar." },
    ],
    tools: ["chdman", "maxcso", "7zip"],
    keys: ["ps2-bios"],
    steps: ["Importe a BIOS do seu PS2 (obrigatória no PCSX2).", "Converta CHD/CSO para ISO quando o port pedir."],
  },
  ps3: {
    summary: "O RPCS3 e os ports de PS3 usam a pasta do jogo (PS3_GAME); ISO precisa estar descriptografada.",
    formats: [
      { format: "Pasta (PS3_GAME)", note: "Formato que o RPCS3 instala e os ports leem." },
      { format: "ISO descriptografada", note: "Extraia para pasta com o extractps3iso." },
    ],
    tools: ["ps3iso", "7zip"],
    keys: ["ps3-firmware"],
    steps: ["Guarde o PS3UPDAT.PUP e instale no RPCS3.", "Extraia a ISO descriptografada para a pasta PS3_GAME."],
  },
  ps4: {
    summary: "shadPS4 e os ports de PS4 rodam da pasta extraída do PKG (eboot.bin + sce_sys).",
    formats: [{ format: "Pasta extraída do PKG", note: "O shadPS4 instala o PKG e gera a pasta." }],
    tools: [],
    keys: [],
    steps: ["Instale o PKG pelo shadPS4 (Arquivo → Instalar PKG) e aponte a pasta gerada no port."],
  },
  psp: {
    summary: "PPSSPP abre ISO, CSO e CHD.",
    formats: [
      { format: "CSO", note: "Comprimido; roda no PPSSPP e no PSP." },
      { format: "ISO", note: "Formato original." },
    ],
    tools: ["maxcso", "chdman", "pkg2zip"],
    keys: [],
    steps: ["Comprima para CSO para economizar espaço."],
  },
  psvita: {
    summary: "Vita3K instala pastas extraídas de PKG/VPK; jogos da PSN precisam da licença zRIF.",
    formats: [{ format: "Pasta (app/<TITLEID>)", note: "Gerada pelo pkg2zip a partir do PKG + zRIF." }],
    tools: ["pkg2zip"],
    keys: ["psvita-firmware"],
    steps: ["Guarde o firmware e instale no Vita3K.", "Extraia o PKG com a licença zRIF."],
  },
  xbox: {
    summary: "xemu e os recomps de Xbox abrem XISO ou a pasta com default.xbe.",
    formats: [
      { format: "XISO", note: "ISO só com a partição do jogo (otimize dumps completos)." },
      { format: "Pasta (default.xbe)", note: "O que vários recomps pedem." },
    ],
    tools: ["extract-xiso"],
    keys: ["xbox-mcpx", "xbox-bios"],
    steps: ["Otimize o dump completo para XISO.", "Extraia para pasta quando o port pedir default.xbe."],
  },
  xbox360: {
    summary: "Recomps de 360 aceitam ISO, GOD ou a pasta com default.xex; o instalador do port copia o que precisa.",
    formats: [
      { format: "ISO (XISO)", note: "O formato mais aceito; Xenia abre direto." },
      { format: "GOD", note: "Do HD do console; converta para ISO (nativo no app)." },
      { format: "Pasta (default.xex)", note: "Extraída da ISO com o extract-xiso." },
    ],
    tools: ["iso2god", "extract-xiso"],
    keys: [],
    steps: ["GOD → ISO se o jogo veio do HD do console.", "ISO → pasta (XEX) quando o port pedir os arquivos."],
  },
  dreamcast: {
    summary: "Flycast abre GDI, CDI e CHD; BIOS opcional.",
    formats: [{ format: "CHD", note: "Sem perdas." }, { format: "GDI", note: "Dump original; alguns ports pedem." }],
    tools: ["chdman"],
    keys: ["dc-boot", "dc-flash"],
    steps: ["Converta GDI para CHD para guardar."],
  },
  saturn: {
    summary: "Jogos de Saturn em CUE/BIN ou CHD; BIOS necessária.",
    formats: [{ format: "CHD", note: "Sem perdas." }, { format: "CUE + BIN", note: "Original." }],
    tools: ["chdman"],
    keys: ["saturn-bios"],
    steps: ["Importe a BIOS do seu Saturn."],
  },
  segacd: {
    summary: "Sega CD em CUE/BIN ou CHD; BIOS por região.",
    formats: [{ format: "CHD", note: "Sem perdas." }, { format: "CUE + BIN", note: "Original." }],
    tools: ["chdman"],
    keys: ["segacd-bios"],
    steps: ["Importe a BIOS da região do jogo."],
  },
  pce: { summary: "PC Engine CD em CUE/BIN ou CHD.", formats: [{ format: "CHD", note: "Sem perdas." }], tools: ["chdman"], keys: [], steps: [] },
  genesis: { summary: "ROMs .md/.bin de Mega Drive.", formats: [{ format: ".md / .bin", note: "Um arquivo por jogo." }], tools: [], keys: [], steps: [] },
  arcade: {
    summary: "Ports de arcade pedem o ROM set .zip do MAME da versão certa.",
    formats: [{ format: ".zip (MAME)", note: "Não descompacte; o nome do zip importa." }],
    tools: [],
    keys: [],
    steps: [],
  },
  pc: {
    summary: "Source ports de PC usam os arquivos do jogo original (GOG, Steam ou CD).",
    formats: [{ format: "Pasta do jogo", note: "Copie da instalação original; o port lê a cada execução." }],
    tools: ["7zip"],
    keys: [],
    steps: ["Extraia instaladores GOG/ISO com o 7-Zip quando precisar só dos dados."],
  },
};

/** Consoles listed on the Tools page, in display order. */
export const TOOL_CONSOLES = [
  "switch",
  "3ds",
  "nds",
  "wiiu",
  "wii",
  "gamecube",
  "n64",
  "snes",
  "gba",
  "ps1",
  "ps2",
  "ps3",
  "ps4",
  "psp",
  "psvita",
  "xbox",
  "xbox360",
  "dreamcast",
  "saturn",
  "segacd",
  "arcade",
  "pc",
];
