import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { adUnitFor, testAdSize, GPT_TEST_UNIT, type AdsConfig } from "../landing/src/lib/ads.ts";

const slots = { catalog: "1234567890", port: "" };
const client = "ca-pub-0000000000000000";

test("site ads: real unit with an id, Google's test unit without one", () => {
  assert.deepEqual(adUnitFor({ client: "", test: true, slots }, "catalog"), { kind: "test", path: GPT_TEST_UNIT });
  assert.deepEqual(adUnitFor({ client: "", slots }, "catalog"), { kind: "house" });
  assert.deepEqual(adUnitFor({ client, test: true, slots }, "catalog"), { kind: "adsense", client, unit: "1234567890" });
});

test("site ads: a real id never falls back to test ads", () => {
  assert.deepEqual(adUnitFor({ client, test: true, slots }, "port"), { kind: "house" });
});

test("site ads: the test ad always fits its column", () => {
  assert.deepEqual(testAdSize(1000), [728, 90]);
  assert.deepEqual(testAdSize(328), [300, 250]);
  assert.equal(testAdSize(299), null);
});

test("site ads: the published config shows some Google ad in every slot", () => {
  const config = JSON.parse(readFileSync(new URL("../landing/src/lib/ads.config.json", import.meta.url), "utf8")) as AdsConfig;
  for (const slot of ["catalog", "port"] as const) assert.notEqual(adUnitFor(config, slot).kind, "house");
});
