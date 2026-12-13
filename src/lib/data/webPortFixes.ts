/**
 * Correções dos web ports gerados (webPorts.generated.ts), conferidas abrindo cada link num navegador em 2026-12-12.
 * build-web-ports.mjs aplica isto ao gerar e webPorts.ts aplica de novo ao juntar a lista, então vale mesmo
 * antes de regerar. Nos escolhidos à mão (CURATED_WEB_PORTS) a correção vai direto no item.
 *
 * - WEB_PORT_DROP: não é um web port jogável (link morto, página que não é do jogo, só download nativo).
 * - WEB_PORT_PATCH: webUrl trocada pela página que abre o jogo (era a home do projeto/artigo) e repositório
 *   GitHub achado ou renomeado.
 */
import type { WebPortItem } from "./webPorts.ts";

export const WEB_PORT_DROP: Record<string, string> = {
  "cataclysm-dark-days-ahead-web": "site do jogo, sem versão de navegador",
  "celeste-classic-web": "página do port para o console Gamebuino, não roda no navegador",
  "command-conquer-html5-web": "o jogo saiu do ar (link cai num anúncio de livro; demo dá 404)",
  "counter-strike-1-6-web": "csjs.live foi desativado pelo autor",
  "javascript-boulderdash-web": "a página do jogo diz que ele não funciona mais",
  "openjazz-web": "página de notícias; o build web do OpenJazz já está em openjazz-github-io-web",
  "classicube-web-2": "home do ClassiCube, cliente compatível com Minecraft Classic escrito do zero (não é port)",
  "uncharted-waters-2-remake-web": "virou um guia do jogo, sem o remake jogável",
  "ut-pieter-com-iourbanterror-webassembly-web": "home do Urban Terror (nativo); a versão web é ut-pieter-com-web",
  "hcemobile-web": "app para iOS/Android, não roda no navegador",
  "2006scape-web": "cliente Java para baixar",
  "2009scape-web": "cliente Java para baixar",
  "tyrian-remake-web": "applet Java, não abre em navegador atual",
  "dizgruntled-web": "post de fórum, sem jogo",
  "l-abbaye-des-morts-web": "só existe numa cópia do Web Archive de um post de blog",
  "new-utopia-web": "domínio fora do ar (só cópia no Web Archive)",
  "openroads-web": "domínio fora do ar (só cópia no Web Archive)",
  "iron-wolf-web": "domínio não responde",
  "html5-wolfenstein-3d-web": "a página abre em branco",
  "pro-evolution-soccer-6-web": "site de anúncios que hospeda o jogo comercial, sem projeto de port",
};

/**
 * Não é port de verdade (conferido em 2026-12-13 lendo repositório, README e a página de cada um). Port de verdade
 * roda o código do jogo original (decomp, recomp, port do código liberado, interpretador do bytecode original) ou é
 * uma reimplementação fiel da engine que carrega os dados do jogo original. Remake com arte refeita, clone,
 * "inspirado em" e réplica parcial ficam de fora. O robô de IA do admin (Robôs → IA → Web ports) refaz essa
 * análise e esconde os novos que não forem port.
 */
export const WEB_PORT_NOT_REAL: Record<string, string> = {
  "web-port-web": "réplica em three.js de algumas fases de Hit & Run; o port de verdade é the-simpsons-hit-run-web",
  "armor-alley-remastered-web": "remake/reinterpretação, não usa o código original",
  "vectoroids-web": "clone de Asteroids",
  "balloon-fight-web": "remake feito no DIV Games Studio",
  "battlecity-web": "remake em JavaScript",
  "browser-reimplementation-web": "reimplementação do zero, não roda o código nem os dados do jogo",
  "orona-web": "Bolo reescrito do zero para navegador",
  "mr-bomber-web": "jogo no estilo Bomberman (implementação de Mr. Boom), não é Bomberman",
  "digger-web": "Digger é outro jogo, não Boulder Dash",
  "minerbold-web": "remake de Boulder Dash para a engine INSTEAD",
  "rocks-n-diamonds-web": "jogo próprio no estilo Boulder Dash",
  "block-shooter-web": "remake",
  "archaos-web": "remake moderno feito em Phaser",
  "circuslinux-web": "Circus Linux é um clone de Circus Atari",
  "div-columns-web": "clone de Columns feito no DIV Games Studio",
  "ra2web-react-web": "réplica em three.js de Red Alert 2 que não usa o código original",
  "crystalquest-web": "remake em canvas",
  "javascript-delta-web": "homenagem a Delta, jogo novo",
  "cssdoom-web": "recriação de Doom renderizada em CSS (experimento), não é um port da engine",
  "duck-hunt-js-web": "remake em PixiJS",
  "duckhunt-web": "remake em canvas",
  "openetg-web": "jogo de cartas inspirado em Elements, reescrito",
  "elifoot98web-web": "versão refeita para navegador, não roda o Elifoot 98 original",
  "encounter-web": "remake em WebGL",
  "enduro-tribute-web": "remake/tributo",
  "exolon-web": "remake em melonJS",
  "gift-grabber-web": "jogo baseado em Flag Catcher",
  "clumsy-bird-web": "clone de Flappy Bird",
  "crappybird-web": "clone de Flappy Bird",
  "gikopoi-com-web": "remake não oficial de chat",
  "gikopoipoi-web": "remake não oficial de chat",
  "openguimo-web": "remake",
  "halo-combat-evolved-web": "projeto de fã (Combat Lab), não é port de Halo",
  "jy2-copy-web": "remake (复刻)",
  "miu2d-web": "engine nova com remake do jogo",
  "zquest-classic-web": "engine para criar jogos parecidos com Zelda, não é port",
  "rock-raiders-remake-web": "remake parcial em HTML5",
  "openlierox-web": "clone de Liero",
  "lode-runner-2020-web": "remake",
  "lode-runner-total-recall-web": "remake em HTML5",
  "orbium-web": "versão moderna inspirada em Log!cal",
  "lunatic-fringe-web": "remake em JavaScript",
  "rot-magus-web": "remake estendido",
  "minimetroid-web": "jogo inspirado em Metroid",
  "ebiten-mines-web": "clone de Campo Minado",
  "minesweeper-douglasmeyer-web": "clone de Campo Minado",
  "morpheus-web-remake-web": "build web antigo que o próprio projeto diz não ter mais suporte",
  "mk-js-web": "jogo de luta em canvas inspirado em Mortal Kombat",
  "javascript-tower-platformer-web": "protótipo inspirado em Nebulus",
  "div-pacman2600-web": "remake feito no DIV Games Studio",
  "google-pacman-web": "recriação do doodle do Google",
  "jspacman-canvas-web": "clone de Pac-Man",
  "pacman-canvas-web": "clone de Pac-Man",
  "pacman-harto-web": "clone de Pac-Man",
  "pacman-c-web": "clone de Pac-Man",
  "pacman-zig-web": "clone de Pac-Man",
  "open-panzer-web": "reescrita em HTML5, não roda Panzer General",
  "div-pitfall-web": "remake feito no DIV Games Studio",
  "fluid-table-tennis-web": "demo inspirada em Plasma Pong",
  "reqbert-web": "remake em HTML5",
  "freerct-web": "jogo próprio no estilo RollerCoaster Tycoon",
  "fan-browser-game-web": "jogo de fã, não é Skate 3",
  "skifree-js-web": "recriação em JavaScript",
  "div-spaceinvaders2600-web": "clone feito no DIV Games Studio",
  "html5-space-invaders-web": "clone em HTML5",
  "space-invaders-web": "reimaginação em BabylonJS",
  "spelunkypsp-web": "Spelunky reescrito do zero",
  "stuntcarremake-web": "port de um remake de Stunt Car Racer",
  "supaxl-web": "remake em PixiJS",
  "mini-mario-web": "jogo inspirado em Super Mario Bros.",
  "super-star-trek-meets-25th-anniversary-web": "jogo novo de fã",
  "survivor-web": "remake em HTML/CSS",
  "arashi-js-web": "clone de Tempest",
  "spacetwitch-web": "remake de Tempest",
  "tron-web": "remake",
  "xit-web": "reescrita em JavaScript",
  "robbo-web": "reimplementação em JavaScript",
  "ladder-web": "reescrito em Java/JavaScript",
  "type-pal-web": "remake em TypeScript escrito do zero",
  "1jetpack-exe-web": "jogo novo, não é Jetpack",
};

export const WEB_PORT_PATCH: Record<string, Partial<WebPortItem>> = {
  "open-fodder-web": { webUrl: "https://s3.amazonaws.com/openfodder/OpenFodder.html" },
  "advent-web": { webUrl: "https://quuxplusone.github.io/Advent/play.html" },
  "redriver2-web": { webUrl: "https://opendriver2.github.io/webgame/" },
  "roller-web": { webUrl: "https://fatal.racing/play.html" },
  "gardens-of-kadesh-web": { webUrl: "https://gardens-of-kadesh.gitlab.io/gardens-of-kadesh/" },
  "inthecube-web": { webUrl: "https://arthursonzogni.com/InTheCube/play/" },
  "jazz2-resurrection-web": { webUrl: "https://de4th.dev/jazz2/wasm/" },
  "akhenaten-web": { webUrl: "https://dalerank.github.io/Akhenaten/play/" },
  "xrick-web": { webUrl: "https://www.rick-dangerous.org/player" },
  "syobonkz-web": { webUrl: "https://m0rekz.github.io/SyobonKZ/game.html" },
  "sdl-sopwith-web": { webUrl: "https://fragglet.github.io/sdl-sopwith-builds/tags/sdl-sopwith-2.9.0/sopwith.html" },
  "chocolate-stunts-web": { webUrl: "https://commonloon102.github.io/restunts-bb11/game/restunts.html" },
  "sdlpal-web": { webUrl: "https://sdlpal.github.io/demo/sdlpal.html" },
  "open-rsc-web": { webUrl: "https://rsc.vet/playnow" },
  "dink-smallwood-hd-web": { webUrl: "https://www.rtsoft.com/web/dink/" },
  "kotor-js-web": { webUrl: "https://play.swkotor.net/" },
  "lost-city-web": { webUrl: "https://2004.lostcity.rs/client" },
  "pixelsuft-web": { webUrl: "https://pixelsuft.github.io/hl/", githubRepo: "Pixelsuft/hl" },
  "diablo-web-web": { webUrl: "https://johnimril.github.io/diablo_web/", githubRepo: "JohnImril/diablo_web" },
  "grand-theft-auto-vice-city-web": { githubRepo: "joncodeofficial/gta-vice-city-wasm" },
  "webxash-web": { webUrl: "https://x8bitrain.github.io/webXash/", githubRepo: "x8BitRain/webXash" },
  "maelstrom-web": { projectName: "Maelstrom", description: "Maelstrom 4.0, o código original liberado pela Ambrosia, rodando direto no navegador." },
};

/** Tira os que não abrem o jogo e os que não são port de verdade, e aplica as correções. */
export function applyWebPortFixes<T extends WebPortItem>(list: T[]): T[] {
  return list.filter((w) => !(w.id in WEB_PORT_DROP) && !(w.id in WEB_PORT_NOT_REAL)).map((w) => (WEB_PORT_PATCH[w.id] ? { ...w, ...WEB_PORT_PATCH[w.id] } : w));
}
