import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = (p: string) => readFileSync(new URL(`../src/${p}`, import.meta.url), "utf8");
const page = read("routes/+page.svelte");
const footer = page.match(/<nav\s+aria-label="Navegação mobile"[\s\S]*?<\/nav>/)?.[0] ?? "";

test("Mais opções é o último botão da barra de baixo e saiu do topo", () => {
  assert.ok(footer, "barra de baixo não encontrada");
  const lastButton = footer.slice(footer.lastIndexOf("<button"));
  assert.match(lastButton, /aria-label="Mais opções"/);
  assert.match(lastButton, /showMoreSheet = true/);
  assert.doesNotMatch(read("lib/components/Header.svelte"), /Mais opções|openMore/);
});

test("a navegação tem Ports, sem aba Jogos", () => {
  assert.match(page, /key: "games" as NavKey, label: "Ports", fullLabel: "Ports"/);
  assert.doesNotMatch(page, /[lL]abel: "Jogos"/);
  assert.doesNotMatch(read("lib/components/GamesView.svelte"), /<Segmented|tab = "native"\)/);
});

test("o site usa os mesmos nomes do app: Ports, sem seção Jogos", () => {
  const site = (p: string) => readFileSync(new URL(`../landing/src/${p}`, import.meta.url), "utf8");
  const layout = site("routes/+layout.svelte");
  assert.match(layout, /href: "\/ports\/", label: "Ports"/);
  for (const p of ["routes/+layout.svelte", "routes/+page.svelte", "routes/jogo/+page.svelte", "routes/baixar/+page.svelte", "lib/components/CatalogBrowser.svelte"]) {
    assert.doesNotMatch(site(p), /href="\/games\/|"\/games\/|[Ll]abel: "Jogos"|>Jogos<|nativos"/, p);
  }
});
