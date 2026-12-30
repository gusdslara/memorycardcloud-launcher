import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { projectLinks } from "../src/lib/services/projectLinks.ts";
import { ALL_PORTS } from "../src/lib/data/defaultPorts.ts";
import { DEFAULT_EMULATORS } from "../src/lib/data/defaultEmulators.ts";

const base = { name: "Port", author: "Fulano" };

test("autor, repositório, releases e problemas apontam para o projeto original", () => {
  const l = projectLinks({ ...base, githubRepo: "HarbourMasters/Shipwright" });
  assert.equal(l.hostLabel, "GitHub");
  assert.equal(l.ownerUrl, "https://github.com/HarbourMasters");
  assert.equal(l.repoUrl, "https://github.com/HarbourMasters/Shipwright");
  assert.equal(l.releasesUrl, "https://github.com/HarbourMasters/Shipwright/releases");
  assert.equal(l.issuesUrl, "https://github.com/HarbourMasters/Shipwright/issues");
  assert.match(l.avatarUrl!, /^https:\/\/github\.com\/HarbourMasters\.png/);
});

test("sistema atendido por outro projeto mostra o autor e o repositório desse projeto", () => {
  const item = { ...base, githubRepo: "a/pc", platformProjects: { android: { name: "Mobile", author: "Beltrano", repo: "b/mobile" } } };
  const l = projectLinks(item, "android");
  assert.deepEqual([l.name, l.author, l.repo], ["Mobile", "Beltrano", "b/mobile"]);
  assert.equal(projectLinks(item, "windows").repo, "a/pc");
});

test("binários em outro repositório: o código é o original, as releases são as dos binários", () => {
  const l = projectLinks({ ...base, githubRepo: "RPCS3/rpcs3", release: { provider: "github", repo: "RPCS3/rpcs3", assets: {}, platformRepos: { windows: "RPCS3/rpcs3-binaries-win" } } }, "windows");
  assert.equal(l.repo, "RPCS3/rpcs3");
  assert.equal(l.releasesUrl, "https://github.com/RPCS3/rpcs3-binaries-win/releases");
});

test("GitLab, Gitea e projeto sem código", () => {
  const lab = projectLinks({ ...base, websiteUrl: "https://gitlab.com/sonicdcer/ExtremeGRecomp" });
  assert.equal(lab.hostLabel, "GitLab");
  assert.equal(lab.releasesUrl, "https://gitlab.com/sonicdcer/ExtremeGRecomp/-/releases");
  assert.equal(lab.websiteUrl, undefined);
  const tea = projectLinks({ ...base, release: { provider: "gitea", host: "git.eden-emu.dev", repo: "eden-emu/eden", assets: {} } });
  assert.equal(tea.repoUrl, "https://git.eden-emu.dev/eden-emu/eden");
  const closed = projectLinks({ ...base, websiteUrl: "https://redream.io" });
  assert.equal(closed.repoUrl, undefined);
  assert.equal(closed.websiteUrl, "https://redream.io");
});

test("link malicioso de port da comunidade não vira link", () => {
  for (const bad of ["javascript:alert(1)", "https://evil.com/a/b", "a/b/../../c", "../x"]) {
    const l = projectLinks({ ...base, githubRepo: bad, websiteUrl: bad.startsWith("java") ? bad : undefined });
    assert.equal(l.repoUrl, undefined, bad);
    assert.equal(l.websiteUrl, undefined, bad);
  }
});

test("todo port do catálogo abre um repositório", () => {
  const without = ALL_PORTS.filter((p) => !projectLinks(p).repoUrl).map((p) => p.id);
  assert.deepEqual(without, []);
  const emus = DEFAULT_EMULATORS.filter((e) => !projectLinks(e).repoUrl && !e.websiteUrl).map((e) => e.id);
  assert.ok(emus.length <= 3, `emuladores sem nenhum link: ${emus}`);
});

test("app e site mostram o mesmo cartão do projeto; o site baixa da origem e o app pela ponte", () => {
  const read = (p: string) => readFileSync(new URL(`../${p}`, import.meta.url), "utf8");
  for (const p of ["src/lib/components/PortInstallModal.svelte", "src/lib/components/EmulatorInstallModal.svelte", "landing/src/routes/ports/[id]/+page.svelte", "landing/src/routes/emuladores/[id]/+page.svelte"])
    assert.match(read(p), /<ProjectSource/, p);
  assert.doesNotMatch(read("landing/src/lib/downloads.ts"), /API_BASE\}\/catalog\/mirror/);
  assert.match(read("src/lib/services/installService.ts"), /ponte=1/);
});
