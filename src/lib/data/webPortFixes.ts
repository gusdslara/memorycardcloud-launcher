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
  "classicube-web-2": "repete classicube-web (home do site)",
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

export const WEB_PORT_PATCH: Record<string, Partial<WebPortItem>> = {
  "open-fodder-web": { webUrl: "https://s3.amazonaws.com/openfodder/OpenFodder.html" },
  "advent-web": { webUrl: "https://quuxplusone.github.io/Advent/play.html" },
  "rocks-n-diamonds-web": { webUrl: "https://www.artsoft.org/rocksndiamonds/play/" },
  "javascript-delta-web": { webUrl: "https://jakesgordon.com/games/delta/" },
  "javascript-tower-platformer-web": { webUrl: "https://jakesgordon.com/games/tower-platformer/" },
  "cssdoom-web": { webUrl: "https://cssdoom.wtf/" },
  "redriver2-web": { webUrl: "https://opendriver2.github.io/webgame/" },
  "roller-web": { webUrl: "https://fatal.racing/play.html" },
  "gardens-of-kadesh-web": { webUrl: "https://gardens-of-kadesh.gitlab.io/gardens-of-kadesh/" },
  "inthecube-web": { webUrl: "https://arthursonzogni.com/InTheCube/play/" },
  "jazz2-resurrection-web": { webUrl: "https://de4th.dev/jazz2/wasm/" },
  "zquest-classic-web": { webUrl: "https://web.zquestclassic.com/play/" },
  "openlierox-web": { webUrl: "https://openlierox.net/web-demo/", githubRepo: "openlierox/openlierox" },
  "lode-runner-total-recall-web": { webUrl: "https://simonhung.github.io/LodeRunner_TotalRecall/lodeRunner.html" },
  "akhenaten-web": { webUrl: "https://dalerank.github.io/Akhenaten/play/" },
  "freerct-web": { webUrl: "https://freerct.net/play/play?guest=true" },
  "xrick-web": { webUrl: "https://www.rick-dangerous.org/player" },
  "syobonkz-web": { webUrl: "https://m0rekz.github.io/SyobonKZ/game.html" },
  "sdl-sopwith-web": { webUrl: "https://fragglet.github.io/sdl-sopwith-builds/tags/sdl-sopwith-2.9.0/sopwith.html" },
  "chocolate-stunts-web": { webUrl: "https://commonloon102.github.io/restunts-bb11/game/restunts.html" },
  "sdlpal-web": { webUrl: "https://sdlpal.github.io/demo/sdlpal.html" },
  "open-rsc-web": { webUrl: "https://rsc.vet/playnow" },
  "dink-smallwood-hd-web": { webUrl: "https://www.rtsoft.com/web/dink/" },
  "kotor-js-web": { webUrl: "https://play.swkotor.net/" },
  "miu2d-web": { webUrl: "https://miu2d.com/game/demo" },
  "lost-city-web": { webUrl: "https://2004.lostcity.rs/client" },
  "pixelsuft-web": { webUrl: "https://pixelsuft.github.io/hl/", githubRepo: "Pixelsuft/hl" },
  "diablo-web-web": { webUrl: "https://johnimril.github.io/diablo_web/", githubRepo: "JohnImril/diablo_web" },
  "grand-theft-auto-vice-city-web": { githubRepo: "joncodeofficial/gta-vice-city-wasm" },
  "webxash-web": { webUrl: "https://x8bitrain.github.io/webXash/", githubRepo: "x8BitRain/webXash" },
  "ra2web-react-web": { githubRepo: "huangkaoya/ts-redalert2" },
};

/** Tira os que não abrem o jogo e aplica as correções. */
export function applyWebPortFixes<T extends WebPortItem>(list: T[]): T[] {
  return list.filter((w) => !(w.id in WEB_PORT_DROP)).map((w) => (WEB_PORT_PATCH[w.id] ? { ...w, ...WEB_PORT_PATCH[w.id] } : w));
}
