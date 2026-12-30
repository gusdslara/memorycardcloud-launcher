import { test } from "node:test";
import assert from "node:assert/strict";
import { noteArtReview, serverCoverFit } from "../src/lib/artReview.ts";

test("capa do servidor marcada como contain aparece inteira; sem marca, preenche o card", () => {
  noteArtReview({ cover: "/a", coverFit: "contain" });
  noteArtReview({ cover: "/b", coverFit: "cover" });
  assert.equal(serverCoverFit("/a"), "contain");
  assert.equal(serverCoverFit("/b"), "cover");
  noteArtReview({ cover: "/a" });
  assert.equal(serverCoverFit("/a"), "cover");
});
