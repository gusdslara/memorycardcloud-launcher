import { test, describe } from "node:test";
import assert from "node:assert/strict";
import { analyzeGameNeeds, needsSummary } from "../src/lib/services/gameNeeds.ts";
import type { PortItem, RomRequirement } from "../src/lib/types/ports.ts";

function port(console: PortItem["console"], rom: Partial<RomRequirement>, id = "x"): PortItem {
  return {
    id,
    name: "X",
    projectName: "X",
    console,
    portType: "recomp",
    description: "",
    author: "",
    supportedOs: ["windows"],
    downloadUrls: {},
    executableNames: {},
    romRequirements: { fileType: "file", extensions: [], fileDescription: "", instructions: "", ...rom },
  };
}

describe("game needs", () => {
  test("region, serial and unsupported formats from the project text", () => {
    const n = analyzeGameNeeds(
      port("PlayStation 2", {
        extensions: [".iso"],
        instructions: "Your own Ace Combat 04 PS2 disc (USA, SLUS-20152) as a 2048-byte-sector .iso; .bin/.cue isn't supported. Use a sua própria cópia; o port valida os arquivos e extrai o que precisa na primeira execução.",
      }),
    );
    assert.equal(n.kind, "disc");
    assert.deepEqual(n.regions, ["USA"]);
    assert.equal(n.regionLabel, "Só EUA (NTSC-U)");
    assert.deepEqual(n.serials, ["SLUS-20152"]);
    assert.ok(n.unsupported.includes("BIN") && n.unsupported.includes("CUE"));
    assert.equal(n.keep, "keep-file");
    assert.equal(n.keepSource, "console");
  });

  test("excluded region and PKG folder", () => {
    const n = analyzeGameNeeds(
      port("PlayStation 4", { fileType: "folder", extensions: ["Pasta do jogo extraída do PKG"], instructions: "CUSA00062 1.00 (EUR). The USA release is not supported." }),
    );
    assert.equal(n.kind, "pkg-folder");
    assert.ok(n.excludedRegions.includes("USA"));
    assert.ok(!n.regions.includes("USA"));
    assert.equal(n.keep, "keep-extracted");
  });

  test("Switch ExeFS + RomFS needs prod.keys and NSTool", () => {
    const n = analyzeGameNeeds(port("Nintendo Switch", { fileType: "folder", extensions: ["ExeFS + RomFS"], instructions: "version 1.0.0 with no update" }));
    assert.equal(n.kind, "exefs-romfs");
    assert.deepEqual(n.keys, ["switch-prod-keys"]);
    assert.equal(n.version, "1.0.0");
    assert.ok(n.prep.some((p) => p.tool === "nstool"));
    assert.ok(n.notes.some((x) => x.includes("Sem atualizações")));
  });

  test("o2r generation makes the ROM disposable; Portuguese 'usa' is not a region", () => {
    const n = analyzeGameNeeds(port("Nintendo 64", { extensions: [".z64"], instructions: "O port usa a ROM e gera o mk64.o2r na primeira execução." }));
    assert.equal(n.keep, "discard-after-setup");
    assert.equal(n.keepSource, "project");
    assert.deepEqual(n.regions, []);
  });

  test("region-free and nothing-needed", () => {
    assert.equal(analyzeGameNeeds(port("Xbox", { extensions: [".iso"], instructions: "the region-free version 1 release" })).regionFree, true);
    const none = analyzeGameNeeds(port("PC / Retro", { fileType: "folder", extensions: ["Arquivos do jogo original"], instructions: "Nothing from the player; the Windows installer brings the game's content." }));
    assert.equal(none.kind, "none");
    assert.equal(needsSummary(none), "Não precisa de arquivo seu");
  });

  test("PS1 BIOS detected, optional noted", () => {
    const n = analyzeGameNeeds(port("PlayStation 1", { extensions: [".cue", ".bin"], instructions: "Your own disc (USA). OpenBIOS is included; a retail BIOS is optional." }));
    assert.ok(n.keys.includes("ps1-bios"));
    assert.ok(n.notes.some((x) => x.includes("opcional")));
  });
});
