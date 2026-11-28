import { test } from "node:test";
import assert from "node:assert/strict";
import { estimateInstallSize, estimateGameBytes, formatApproxBytes, sizesMentioned } from "../src/lib/data/installSize.ts";
import { notificationText, relevantTo, newsSize, type NewsEntry } from "../src/lib/services/newsFormat.ts";
import { CURATED_PORTS } from "../src/lib/data/curatedPorts.ts";
import type { PortItem } from "../src/lib/types/ports.ts";

const port = (over: Partial<PortItem>): PortItem => ({
  id: "x",
  name: "X",
  projectName: "X",
  console: "Xbox 360",
  portType: "recomp",
  description: "",
  author: "a",
  supportedOs: ["windows", "android"],
  downloadUrls: {},
  executableNames: {},
  romRequirements: { fileType: "file", extensions: [".iso"], fileDescription: "ISO do jogo", instructions: "Use a sua cópia." },
  ...over,
});

const entry = (over: Partial<NewsEntry>): NewsEntry => ({
  id: 1,
  portId: "p",
  name: "P",
  game: "Game",
  console: "Xbox 360",
  portType: "recomp",
  repo: "a/b",
  coverUrl: "",
  source: "hunter",
  stars: 10,
  platforms: ["android"],
  portSizes: {},
  createdAt: "2026-11-25T12:00:00Z",
  ...over,
});

test("game size: console typical when the project says nothing", () => {
  const g = estimateGameBytes(port({}));
  assert.equal(g.bytes, 7e9);
  assert.equal(g.fromText, false);
});

test("game size: sizes written by the project win, RAM is not game data", () => {
  const g = estimateGameBytes(
    port({ romRequirements: { fileType: "file", extensions: [".iso"], fileDescription: "Disco 1", instructions: "Import disc 1 (cerca de 5,5 GB extraídos) e disc 2 (1,2 GB). Requer 4 GB de RAM." } }),
  );
  assert.equal(g.fromText, true);
  assert.equal(Math.round(g.bytes / 1e8), 67);
});

test("sizesMentioned reads GB and MB with comma or dot", () => {
  assert.deepEqual(sizesMentioned("about 9.70 GB and 650 MB"), [9.7e9, 650e6]);
});

test("install size: release size unpacked + game data", () => {
  const e = estimateInstallSize(port({ console: "Nintendo 64", romRequirements: { fileType: "file", extensions: [".z64"], fileDescription: "ROM", instructions: "" } }), "windows", 40e6, "Game-windows.zip");
  assert.equal(e.portBytes, 88e6);
  assert.equal(e.gameBytes, 32e6);
  assert.equal(e.totalBytes, 120e6);
  assert.equal(e.confidence, "estimate");
});

test("every curated port gets a positive estimate on each of its platforms", () => {
  for (const p of CURATED_PORTS) {
    for (const os of p.supportedOs) {
      const e = estimateInstallSize(p, os);
      assert.ok(e.totalBytes > 0 && Number.isFinite(e.totalBytes), `${p.id} ${os}`);
    }
  }
});

test("formatApproxBytes uses the pt-BR comma", () => {
  assert.equal(formatApproxBytes(7.4e9), "~7,4 GB");
  assert.equal(formatApproxBytes(85e6), "~85 MB");
  assert.equal(formatApproxBytes(14e9), "~14 GB");
});

test("news: only what runs on this device", () => {
  const items = [entry({ id: 1, platforms: ["windows"] }), entry({ id: 2, platforms: ["android", "windows"] })];
  assert.deepEqual(relevantTo(items, "android").map((n) => n.id), [2]);
});

test("notification: one game is specific, many are grouped in one line", () => {
  const one = notificationText([entry({ game: "BioShock Classic", console: "PC / Retro" })], "android", () => "~10 GB");
  assert.equal(one.title, "Jogo novo para Android: BioShock Classic");
  assert.equal(one.body, "Port de PC / Retro · ~10 GB instalado");

  const many = notificationText(["A", "B", "C", "D", "E"].map((g, i) => entry({ id: i, game: g })), "windows");
  assert.equal(many.title, "5 jogos novos para Windows");
  assert.equal(many.body, "A, B, C e mais 2");

  const two = notificationText([entry({ id: 1, game: "A" }), entry({ id: 2, game: "B" })], "windows");
  assert.equal(two.body, "A e B");
});

test("news size uses the release size from the hunter when the app does not know the port", () => {
  const e = newsSize(entry({ portSizes: { android: 100e6 } }), "android");
  assert.equal(e.portBytes, 130e6);
  assert.equal(e.gameBytes, 7e9);
});

test("the PC → Android ports of phys-winner are separate games from their console versions", () => {
  const ids = new Map(CURATED_PORTS.map((p) => [p.id, p]));
  for (const id of ["pc-decomp-bs1", "pc-decomp-frostpunk", "pc-decomp-grief-syndrome", "pc-decomp-the-void"]) {
    const p = ids.get(id);
    assert.ok(p, id);
    assert.equal(p.console, "PC / Retro");
    assert.deepEqual(p.supportedOs, ["android"]);
  }
  assert.equal(ids.get("pc-decomp-bs1")?.projectName, "BioShock Classic");
});
