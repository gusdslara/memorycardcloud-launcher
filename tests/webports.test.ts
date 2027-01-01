import { test, describe } from "node:test";
import assert from "node:assert/strict";
import { CURATED_WEB_PORTS, WEB_PORTS } from "../src/lib/data/webPorts.ts";
import { WEB_PORT_DROP, WEB_PORT_NOT_REAL, WEB_PORT_PATCH } from "../src/lib/data/webPortFixes.ts";
import { isPlayerMessage, resolveAgainst, sameOrigin, webPortTarget } from "../src/lib/webPortPlay.ts";

describe("Web ports: onde cada um abre", () => {
  test("hospedado por nós abre no app, com URL relativa resolvida contra o site", () => {
    const t = webPortTarget({ webUrl: "https://example.org", hostedUrl: "/play/sm64/", isHostedOnMCD: true }, "https://memorycard.cloud");
    assert.deepEqual(t, { url: "https://memorycard.cloud/play/sm64/", inApp: true, ownWindow: false });
    const dev = webPortTarget({ webUrl: "x", hostedUrl: "/play/gow-coo/", isHostedOnMCD: true }, "http://localhost:5174/");
    assert.equal(dev.url, "http://localhost:5174/play/gow-coo/");
  });

  test("URL hospedada absoluta é mantida", () => {
    assert.equal(resolveAgainst("https://cdn.example.com/play/x/", "https://memorycard.cloud"), "https://cdn.example.com/play/x/");
  });

  test("os demais abrem o site do projeto fora do app", () => {
    const t = webPortTarget({ webUrl: "https://armor-alley.net", isHostedOnMCD: false }, "https://memorycard.cloud");
    assert.deepEqual(t, { url: "https://armor-alley.net", inApp: false, ownWindow: false });
    // marcado como hospedado mas sem URL: não dá para abrir no app
    assert.equal(webPortTarget({ webUrl: "https://a.b", isHostedOnMCD: true }, "https://memorycard.cloud").inApp, false);
  });

  test("todo port hospedado tem hostedUrl sob /play/", () => {
    for (const w of WEB_PORTS.filter((w) => w.isHostedOnMCD)) {
      assert.ok(w.hostedUrl, `${w.id} está marcado como hospedado mas não tem hostedUrl`);
      assert.match(webPortTarget(w, "https://memorycard.cloud").url, /^https:\/\/memorycard\.cloud\/play\//);
    }
  });

  test("build com dados de jogo comercial não aparece no catálogo público", () => {
    const restricted = CURATED_WEB_PORTS.filter((w) => w.restricted).map((w) => w.id);
    assert.deepEqual(restricted.sort(), ["gow-coo-web", "sm64-web-native"]);
    for (const id of restricted) assert.ok(!WEB_PORTS.some((w) => w.id === id), `${id} não pode ser anunciado`);
  });

  test("port que precisa de cross-origin isolation abre em janela própria do app, não no iframe", () => {
    const gow = CURATED_WEB_PORTS.find((w) => w.id === "gow-coo-web");
    assert.ok(gow?.crossOriginIsolated, "God of War precisa de COOP/COEP (WASM com threads)");
    const t = webPortTarget(gow!, "https://memorycard.cloud");
    assert.equal(t.inApp, true);
    assert.equal(t.ownWindow, true);
    // isolado sem estar hospedado por nós não vira janela do app
    assert.equal(webPortTarget({ webUrl: "https://a.b", crossOriginIsolated: true }, "https://memorycard.cloud").ownWindow, false);
  });

  test("mensagens do player e checagem de origem", () => {
    assert.ok(isPlayerMessage({ type: "mcd-player:close" }));
    assert.ok(!isPlayerMessage({ type: "other" }));
    assert.ok(!isPlayerMessage(null));
    assert.ok(sameOrigin("https://memorycard.cloud/play/sm64/", "https://memorycard.cloud"));
    assert.ok(!sameOrigin("https://evil.example/play/", "https://memorycard.cloud/play/sm64/"));
    assert.ok(!sameOrigin("null", "https://memorycard.cloud"));
  });
});

describe("Web ports: links", () => {
  test("ids únicos", () => {
    const ids = WEB_PORTS.map((w) => w.id);
    assert.equal(new Set(ids).size, ids.length);
  });

  test("o link de jogar é uma URL pública, e não o repositório, quando o jogo não é hospedado por nós", () => {
    for (const w of WEB_PORTS) {
      const u = new URL(w.webUrl);
      assert.match(u.protocol, /^https?:$/, w.id);
      assert.ok(!/^(localhost|127\.|0\.0\.0\.0)/.test(u.hostname), `${w.id}: ${w.webUrl}`);
      if (!w.hostedUrl) assert.notEqual(u.hostname, "github.com", `${w.id}: webUrl tem que abrir o jogo, o código vai em githubRepo`);
    }
  });

  test("jogo publicado no GitHub Pages leva o repositório", () => {
    for (const w of WEB_PORTS) {
      if (/\.github\.io$/i.test(new URL(w.webUrl).hostname)) assert.ok(w.githubRepo, `${w.id}: ${w.webUrl} sem githubRepo`);
      if (w.githubRepo) assert.match(w.githubRepo, /^[\w.-]+\/[\w.-]+$/, w.id);
    }
  });

  test("as correções de webPortFixes valem na lista final", () => {
    const byId = new Map(WEB_PORTS.map((w) => [w.id, w]));
    for (const id of Object.keys(WEB_PORT_DROP)) assert.ok(!byId.has(id), `${id} devia ter saído`);
    for (const id of Object.keys(WEB_PORT_NOT_REAL)) assert.ok(!byId.has(id), `${id} não é port e devia ter saído`);
    for (const [id, patch] of Object.entries(WEB_PORT_PATCH)) {
      const w = byId.get(id);
      assert.ok(w, `${id} não existe mais: tire de WEB_PORT_PATCH`);
      for (const [k, v] of Object.entries(patch)) assert.equal(w[k as keyof typeof w], v, `${id}.${k}`);
    }
  });

  test("só port de verdade: a réplica em three.js de Hit & Run sai, o recomp em wasm fica", () => {
    const ids = new Set(WEB_PORTS.map((w) => w.id));
    assert.ok(!ids.has("web-port-web"));
    assert.ok(ids.has("the-simpsons-hit-run-web"));
    for (const id of Object.keys(WEB_PORT_NOT_REAL)) assert.ok(!(id in WEB_PORT_PATCH), `${id}: tire de WEB_PORT_PATCH`);
  });
});
