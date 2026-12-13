import type { ConsoleCategory, PortType } from "../types/ports";
import { GENERATED_WEB_PORTS } from "./webPorts.generated.ts";
import { applyWebPortFixes } from "./webPortFixes.ts";

export interface WebPortItem {
  id: string;
  /** Nome do projeto / engine do port web */
  name: string;
  /** Nome do jogo (usado para resolver a capa em coverArt / COVER_SOURCES) */
  projectName: string;
  /** Caso o nome em COVER_SOURCES seja diferente de projectName */
  artProjectName?: string;
  console: ConsoleCategory;
  portType: PortType;
  author: string;
  description: string;
  /**
   * Onde se joga: a página que abre o jogo no navegador (não a home do projeto). Nos hospedados por nós
   * (hostedUrl) pode ser o repositório. O código fica em githubRepo.
   */
  webUrl: string;
  /** URL hospedada no próprio MemoryCard.cloud (preferencial para assinantes) */
  hostedUrl?: string;
  /** Se o port está hospedado nos nossos servidores (MemoryCard.cloud) */
  isHostedOnMCD?: boolean;
  /**
   * Precisa de cross-origin isolation (WASM com threads / SharedArrayBuffer). Um iframe só consegue isso se o app
   * inteiro for isolado, então no app esses abrem numa janela própria do MemoryCard (não no navegador).
   */
  crossOriginIsolated?: boolean;
  /** Repositório GitHub do projeto (owner/repo) */
  githubRepo?: string;
  /** ID correspondente no catálogo de ports instaláveis (/ports/<portId>/) */
  portId?: string;
  /** Diferencial real do port nativo em relação à versão web (mods, multiplayer online, áudio, etc.) */
  nativeDifferential?: string;
  /** URL de capa extra (fallback caso não esteja no pacote local ou live scraper) */
  coverUrl?: string;
  /** Se o port já abre jogável na hora (shareware/demo/assets inclusos) ou pede arquivo do usuário */
  readyToPlay?: boolean;
  /** O que o usuário precisa fornecer no navegador (se aplicável) */
  requiredFilesNote?: string;
  extensions?: string[];
  tags?: string[];
}

/** Escolhidos à mão (descrição, capa e diferencial conferidos). Têm prioridade sobre os gerados. */
export const CURATED_WEB_PORTS: WebPortItem[] = [
  {
    id: "gow-coo-web",
    name: "God of War: Chains of Olympus (Web Recomp)",
    projectName: "God of War: Chains of Olympus",
    console: "PlayStation Portable",
    portType: "recomp",
    author: "snuri00 / PSPRecomp",
    description:
      "Recompilação estática nativa de PSP compilada para WebAssembly e WebGL2 multithread com 60 FPS, SharedArrayBuffer e streaming HTTP Range do disco original decriptado via pspdecrypt.",
    webUrl: "https://github.com/snuri00/psp-web-recomp",
    hostedUrl: "/play/gow-coo/",
    isHostedOnMCD: true,
    crossOriginIsolated: true,
    githubRepo: "snuri00/psp-web-recomp",
    nativeDifferential:
      "Execução recompilada de 25.391 funções PSP compiladas diretamente para C++, renderização WebGL2 em alta definição e saves locais no navegador.",
    coverUrl: "https://raw.githubusercontent.com/libretro-thumbnails/Sony_-_PlayStation_Portable/master/Named_Boxarts/God%20of%20War%20-%20Chains%20of%20Olympus%20(USA).png",
    readyToPlay: true,
    requiredFilesNote: "Hospedado no MemoryCard.cloud (WASM + disco de dados pronto)",
    tags: ["Recompilação Estática", "PSP", "WASM 82MB", "60 FPS", "Hospedado no MemoryCard.cloud"],
  },
  {
    id: "sm64-web-native",
    name: "Super Mario 64 (Web Decomp)",
    projectName: "Super Mario 64",
    console: "Nintendo 64",
    portType: "decomp",
    author: "sm64-port / Emscripten",
    description:
      "Porte C nativo da decompilação oficial de Super Mario 64 compilado via Emscripten para WebAssembly e WebGL. Áudio, texturas e 60 FPS nativos no browser sem emulador.",
    webUrl: "https://github.com/sm64-port/sm64-port",
    hostedUrl: "/play/sm64/",
    isHostedOnMCD: true,
    portId: "sm64-classic",
    githubRepo: "sm64-port/sm64-port",
    nativeDifferential:
      "Decompilação C pura de N64 rodando direto em WebAssembly com suporte a controles, widescreen e física idêntica ao original.",
    coverUrl: "https://raw.githubusercontent.com/libretro-thumbnails/Nintendo_-_Nintendo_64/master/Named_Boxarts/Super%20Mario%2064%20(USA).png",
    readyToPlay: true,
    requiredFilesNote: "Hospedado no MemoryCard.cloud (pronto para jogar na hora)",
    tags: ["Decompilação C", "N64", "WASM 13MB", "Hospedado no MemoryCard.cloud"],
  },
  {
    id: "wipeout-web",
    name: "WipEout Rewrite (Web)",
    projectName: "WipEout (1995)",
    artProjectName: "Wipeout",
    console: "PlayStation 1",
    portType: "source_port",
    author: "Dominic Szablewski (PhobosLab)",
    description:
      "Reimplementação completa em C e WebGL do clássico WipEout de 1995 com física original, 60+ FPS, widescreen e trilha sonora direto no navegador.",
    webUrl: "https://phoboslab.org/wipeout/",
    githubRepo: "phoboslab/wipeout-rewrite",
    portId: "wipeout-phantom-edition",
    nativeDifferential:
      "Renderização nativa de alta resolução sem cortes de memória do navegador, 120+ FPS, física precisa e trilha sonora original do CD sem compressão.",
    coverUrl: "https://raw.githubusercontent.com/libretro-thumbnails/Sony_-_PlayStation/master/Named_Boxarts/Wipeout%20(USA).png",
    readyToPlay: true,
    requiredFilesNote: "Pronto para jogar no navegador",
    tags: ["60FPS", "WebGL", "Corrida Futurista"],
  },
  {
    id: "devilutionx-web",
    name: "DevilutionX Web",
    projectName: "Diablo + Hellfire",
    console: "PC / Retro",
    portType: "decomp",
    author: "Diasurgical Team",
    description:
      "Port oficial em WebAssembly do DevilutionX. Jogue a versão shareware imediatamente no navegador ou arraste seu DIABDAT.MPQ para a campanha completa.",
    webUrl: "https://d07riv.github.io/diabloweb/",
    githubRepo: "diasurgical/devilutionX",
    portId: "diablo1-devilutionx",
    nativeDifferential:
      "Multiplayer online via TCP/IP e ZeroTier, suporte nativo a controle e tela touch, resoluções modernas sem distorção, tradução PT-BR e expansão Hellfire completa.",
    readyToPlay: true,
    requiredFilesNote: "Shareware incluso (ou envie DIABDAT.MPQ)",
    extensions: [".mpq"],
    tags: ["WASM", "ARPG", "Touch & Gamepad"],
  },
  {
    id: "openlara-web",
    name: "OpenLara Web",
    projectName: "Tomb Raider (1996)",
    console: "PlayStation 1",
    portType: "source_port",
    author: "XProger",
    description:
      "Engine clássica de Tomb Raider reescrita em WebGL com iluminação dinâmica, sombras suaves, água reflexiva, 60 FPS e suporte a controle.",
    webUrl: "http://xproger.info/projects/OpenLara/",
    githubRepo: "XProger/OpenLara",
    portId: "openlara-tr1",
    nativeDifferential:
      "Iluminação dinâmica acelerada por GPU, sombras suaves em tempo real, modos de câmera em 1ª e 3ª pessoa e sem engasgos de Garbage Collection do WebGL.",
    readyToPlay: true,
    requiredFilesNote: "Demo inclusa (aceita arquivos .PHD/.PSX próprios)",
    extensions: [".phd", ".psx", ".iso"],
    tags: ["WebGL", "60FPS", " Primeira/Terceira Pessoa"],
  },
  {
    id: "classicube-web",
    name: "ClassiCube Web Client",
    projectName: "Minecraft Classic",
    console: "PC / Retro",
    portType: "source_port",
    author: "ClassiCube Team",
    description:
      "Reimplementação leve em C compilada para WebGL de Minecraft Classic (0.30) com servidores multiplayer, texturas customizadas e alta taxa de quadros.",
    webUrl: "https://www.classicube.net/server/play/",
    githubRepo: "ClassiCube/ClassiCube",
    portId: "classicube",
    nativeDifferential:
      "Acesso a toda a lista de servidores multiplayer clássicos sem restrições de WebSocket, suporte a texture packs HD locais e menor consumo de CPU/RAM.",
    readyToPlay: true,
    requiredFilesNote: "Pronto para jogar no navegador",
    tags: ["Multiplayer", "Sandbox", "Ultra-Leve"],
  },
  {
    id: "sm64-web",
    name: "sm64-port Web (WebGL)",
    projectName: "Super Mario 64",
    console: "Nintendo 64",
    portType: "decomp",
    author: "sm64-port & Harbour Masters",
    description:
      "Decompilação nativa de Super Mario 64 compilada para WebAssembly e WebGL com widescreen nativo, câmera analógica e suporte a gamepad.",
    webUrl: "https://sm64-web.pages.dev",
    githubRepo: "sm64-port/sm64-port",
    portId: "sm64-coopdx",
    nativeDifferential:
      "Multiplayer online cooperativo para até 16 jogadores simultâneos, suporte total a mods em Lua e DynOS (modelos 3D HD), 60+ FPS cravados sem input lag e controles com vibração.",
    readyToPlay: false,
    requiredFilesNote: "Pede sua ROM USA (.z64) no navegador",
    extensions: [".z64"],
    tags: ["Decomp", "Widescreen", "60FPS"],
  },
  {
    id: "sonic3air-web",
    name: "Sonic 3 A.I.R. Web",
    projectName: "Sonic the Hedgehog 3 & Knuckles",
    console: "Sega Genesis / CD",
    portType: "decomp",
    author: "Eukaryot",
    description:
      "Versão web oficial em WebAssembly de Sonic 3 Angel Island Revisited: widescreen 16:9, 60 FPS cravados, Time Attack e suporte a mods.",
    webUrl: "https://projects.sappharad.com/s3air_ios/20260328_beta/sonic3air_web.html",
    githubRepo: "Eukaryot/sonic3air",
    portId: "sonic-air",
    nativeDifferential:
      "Mod Manager completo nativo com suporte a trilhas sonoras orquestradas em alta fidelidade, personagens customizados e áudio bit-perfect com latência zero.",
    readyToPlay: false,
    requiredFilesNote: "Pede sua ROM Sonic_Knuckles_wSonic3.bin no navegador",
    extensions: [".bin", ".md", ".gen"],
    tags: ["Widescreen", "60FPS", "Sega Genesis"],
  },
  {
    id: "doom-wasm",
    name: "Doom WASM (Cloudflare)",
    projectName: "Doom",
    artProjectName: "Doom / Doom II / Heretic / Hexen",
    console: "PC / Retro",
    portType: "source_port",
    author: "Cloudflare / Doom-Wasm",
    description:
      "Port oficial da Cloudflare do motor de DOOM (Chocolate Doom) para WebAssembly, com o shareware incluso e multiplayer pela rede direto no navegador.",
    webUrl: "https://silentspacemarine.com/",
    githubRepo: "cloudflare/doom-wasm",
    portId: "uzdoom",
    nativeDifferential:
      "Suporte a mods avançados de gameplay (.pk3 e .wad como Brutal Doom), iluminação dinâmica 3D, som posicional binaural, renderizadores Vulkan/OpenGL e suporte a gamepads.",
    readyToPlay: true,
    requiredFilesNote: "Shareware DOOM1.WAD incluso",
    extensions: [".wad"],
    tags: ["FPS", "WASM", "Clássico"],
  },
  {
    id: "xash3d-web",
    name: "Xash3D FWGS Web",
    projectName: "Half-Life & Counter-Strike 1.6",
    artProjectName: "Half Life",
    console: "PC / Retro",
    portType: "source_port",
    author: "FWGS Team",
    description:
      "Motor GoldSrc reimplementado (Xash3D FWGS) compilado para WebAssembly para jogar Half-Life e Counter-Strike 1.6 no navegador.",
    webUrl: "https://play-cs.com",
    githubRepo: "FWGS/xash3d-fwgs",
    portId: "xash3d-fwgs",
    nativeDifferential:
      "Multiplayer via rede local (LAN) e servidores dedicados, suporte a mods clássicos do Half-Life (Counter-Strike 1.6, Team Fortress Classic) e zero engasgos de memória.",
    coverUrl: "https://cdn.cloudflare.steamstatic.com/steam/apps/70/library_600x900.jpg",
    readyToPlay: true,
    requiredFilesNote: "Servidores públicos ou envie sua pasta valve/",
    extensions: [".pak", ".wad"],
    tags: ["GoldSrc", "Multiplayer", "FPS"],
  },
  {
    id: "spacecadet-web",
    name: "3D Pinball: Space Cadet (WASM)",
    projectName: "3D Pinball for Windows: Space Cadet",
    console: "PC / Retro",
    portType: "decomp",
    author: "k4zmu2a / alula",
    description:
      "Decompilação do clássico Full Tilt! Pinball / 3D Pinball do Windows XP compilada para Emscripten e WebGL com som e física idênticos ao original.",
    webUrl: "https://alula.github.io/SpaceCadetPinball/",
    githubRepo: "k4zmu2a/SpaceCadetPinball",
    portId: "spacecadetpinball",
    nativeDifferential:
      "Física de pinball suave com taxa de atualização de 144Hz+, áudio MIDI de altíssima fidelidade e resposta instantânea dos flippers sem latência de teclado.",
    coverUrl: "https://raw.githubusercontent.com/k4zmu2a/SpaceCadetPinball/master/Icon_128x128.png",
    readyToPlay: true,
    requiredFilesNote: "Pronto para jogar no navegador",
    tags: ["Arcade", "Pinball", "Windows XP"],
  },
  {
    id: "princejs-web",
    name: "SDLPoP / PrinceJS",
    projectName: "Prince of Persia (1989)",
    console: "PC / Retro",
    portType: "source_port",
    author: "NagyD / ultrabolido",
    description:
      "Port fiel para navegador do clássico Prince of Persia de Jordan Mechner, baseado na disassembly original com controles de teclado e touch.",
    webUrl: "https://princejs.com/",
    githubRepo: "ultrabolido/PrinceJS",
    coverUrl: "https://raw.githubusercontent.com/libretro-thumbnails/DOS/master/Named_Boxarts/Prince%20of%20Persia.png",
    readyToPlay: true,
    requiredFilesNote: "Pronto para jogar no navegador",
    tags: ["Plataforma", "DOS", "Clássico"],
  },
];

/**
 * Todos os ports de navegador: os escolhidos à mão primeiro, depois os achados por
 * scripts/catalog/build-web-ports.mjs (link conferido; sem repetir site nem projeto), com as correções de webPortFixes.ts.
 */
export const WEB_PORTS: WebPortItem[] = (() => {
  const norm = (u?: string) =>
    (u ?? "")
      .toLowerCase()
      .replace(/^https?:\/\//, "")
      .replace(/^www\./, "")
      .replace(/\/+$/, "");
  const urls = new Set(CURATED_WEB_PORTS.map((w) => norm(w.webUrl)));
  const ids = new Set(CURATED_WEB_PORTS.map((w) => w.id));
  const generated = applyWebPortFixes(GENERATED_WEB_PORTS);
  return [...CURATED_WEB_PORTS, ...generated.filter((w) => !urls.has(norm(w.webUrl)) && !ids.has(w.id))];
})();

/**
 * Retorna o diferencial real e pesquisado do port nativo em relação à versão web,
 * destacando mods, multiplayer, taxa de quadros, áudio e recursos que não existem no browser.
 */
export function getNativeDifferential(w: WebPortItem, desktopPort?: { name?: string; description?: string }): string {
  if (w.nativeDifferential) return w.nativeDifferential;
  if (desktopPort?.description) {
    return `${desktopPort.name ?? "Versão nativa"}: ${desktopPort.description}. Executa direto no processador com menor latência, suporte a controle com vibração e sem limites de memória do navegador.`;
  }
  return "Execução nativa direta no sistema operacional: suporte completo a controles com vibração, áudio de baixa latência, taxa de quadros desbloqueada e saves permanentes no disco.";
}
