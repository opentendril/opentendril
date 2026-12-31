import assert from "node:assert/strict";
import { cp, mkdtemp, mkdir, readFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { parseManifest } from "./prepareDocumentation.mjs";
import { extractMarkdownHeadings, extractMarkdownSectionSummary } from "./markdown-structure.mjs";

const uiRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = path.resolve(uiRoot, "..");
const script = path.join(uiRoot, "scripts", "prepareDocumentation.mjs");
const temporaryRoot = await mkdtemp(path.join(os.tmpdir(), "opentendril-docs-test-"));

function runPrepare(sourceRoot, output, environment = {}) {
  return spawnSync(process.execPath, [script, "--source-root", sourceRoot, "--output", output], {
    cwd: repoRoot,
    encoding: "utf8",
    env: { ...process.env, ...environment },
  });
}

try {
  const manifest = parseManifest(await readFile(path.join(uiRoot, "documentation-manifest.txt"), "utf8"));
  assert.deepEqual(manifest.documents.map((document) => document.sourcePath), [
    "README.md",
    "docs/GUIDE-QUICKSTART.md",
    "docs/GREENHOUSE.md",
    "GLOSSARY.md",
    "CAPABILITIES.md",
    "ARCHITECTURE.md",
    "SYNTHETIC-TAXONOMY.md",
  ]);
  assert.throws(
    () => parseManifest("document|unsafe|Unsafe|../README.md\n"),
    /unsafe or invalid document source path/,
  );

  const output = path.join(temporaryRoot, "bundle.json");
  const result = runPrepare(repoRoot, output, { OT_BUILD_KIND: "development" });
  assert.equal(result.status, 0, result.stderr || result.stdout);
  const bundle = JSON.parse(await readFile(output, "utf8"));
  assert.deepEqual(bundle.documents.map((document) => document.path), manifest.documents.map((document) => document.sourcePath));
  assert.equal(bundle.documents.length, 7);
  assert.equal(bundle.topics.length, manifest.topics.length);
  for (const topic of bundle.topics) {
    const document = bundle.documents.find((item) => item.id === topic.documentId);
    assert.ok(document, `topic ${topic.id} references a bundled document`);
    assert.ok(
      extractMarkdownHeadings(document.markdown).some((heading) => heading.id === topic.section),
      `topic ${topic.id} references an existing parsed Markdown heading`,
    );
  }
  assert.match(bundle.identity, /OpenTendril/);
  assert.equal(bundle.development, true);
  assert.match(bundle.identity, /development build/);
  assert.ok(bundle.revision === "development" || /^[0-9a-f]{40,64}$/.test(bundle.revision));
  assert.ok(bundle.documents.every((document) => document.markdown.length > 0));

  const readme = bundle.documents.find((document) => document.path === "README.md");
  assert.ok(readme, "the canonical README is in the actual documentation bundle");
  assert.equal(readme.markdown, await readFile(path.join(repoRoot, "README.md"), "utf8"));
  assert.deepEqual(extractMarkdownHeadings(readme.markdown), [
    { level: 1, title: "🌱 OpenTendril", id: "opentendril" },
    { level: 3, title: "The Taxonomy (Biological to IT Mapping)", id: "the-taxonomy-biological-to-it-mapping" },
    { level: 3, title: "What does this actually mean for developers?", id: "what-does-this-actually-mean-for-developers" },
    { level: 2, title: "🚀 Installing", id: "installing" },
    { level: 3, title: "Local / evaluation", id: "local-evaluation" },
    { level: 3, title: "Governed", id: "governed" },
    { level: 3, title: "Hardened / manual reference", id: "hardened-manual-reference" },
    { level: 2, title: "🏗️ Architecture", id: "architecture" },
    { level: 2, title: "🔌 Client Integrations", id: "client-integrations" },
    { level: 3, title: "1. Claude Code, Claude Desktop & Cursor (via MCP)", id: "1-claude-code-claude-desktop-cursor-via-mcp" },
    { level: 3, title: "2. Aider & CodexCLI (via OpenAI API)", id: "2-aider-codexcli-via-openai-api" },
    { level: 3, title: "3. The Greenhouse (Command Center UI)", id: "3-the-greenhouse-command-center-ui" },
    { level: 2, title: "🛠️ Development Commands", id: "development-commands" },
    { level: 2, title: "License", id: "license" },
  ]);
  assert.ok(!extractMarkdownHeadings(readme.markdown).some((heading) => heading.title.includes("read install.sh")));

  const structuredMarkdown = [
    "## Safe heading",
    "",
    "```sh",
    "# Do not render or index this command comment",
    "echo safe",
    "```",
    "",
    "Actual summary text comes from the parsed paragraph.",
    "",
    "### Child heading",
    "",
    "Child section text.",
  ].join("\n");
  assert.deepEqual(extractMarkdownHeadings(structuredMarkdown), [
    { level: 2, title: "Safe heading", id: "safe-heading" },
    { level: 3, title: "Child heading", id: "child-heading" },
  ]);
  assert.equal(
    extractMarkdownSectionSummary(structuredMarkdown, "safe-heading"),
    "Actual summary text comes from the parsed paragraph.",
  );
  assert.equal(extractMarkdownSectionSummary(structuredMarkdown, "missing-heading"), null);

  const developmentRevision = "b".repeat(40);
  const developmentOutput = path.join(temporaryRoot, "development.json");
  const developmentResult = runPrepare(repoRoot, developmentOutput, {
    OT_BUILD_KIND: "development",
    OT_VERSION: "0.6.0",
    OT_REVISION: developmentRevision,
  });
  assert.equal(developmentResult.status, 0, developmentResult.stderr || developmentResult.stdout);
  const developmentBundle = JSON.parse(await readFile(developmentOutput, "utf8"));
  assert.equal(developmentBundle.version, "0.6.0");
  assert.equal(developmentBundle.revision, developmentRevision);
  assert.equal(developmentBundle.development, true);
  assert.equal(developmentBundle.identity, `OpenTendril 0.6.0 · development build · source ${developmentRevision.slice(0, 12)}`);

  const releaseRevision = "c".repeat(40);
  const releaseOutput = path.join(temporaryRoot, "release.json");
  const releaseResult = runPrepare(repoRoot, releaseOutput, {
    OT_BUILD_KIND: "release",
    OT_VERSION: "0.6.0",
    OT_REVISION: releaseRevision,
  });
  assert.equal(releaseResult.status, 0, releaseResult.stderr || releaseResult.stdout);
  const releaseBundle = JSON.parse(await readFile(releaseOutput, "utf8"));
  assert.equal(releaseBundle.version, "0.6.0");
  assert.equal(releaseBundle.revision, releaseRevision);
  assert.equal(releaseBundle.development, false);
  assert.equal(releaseBundle.identity, `OpenTendril 0.6.0 · release build · source ${releaseRevision.slice(0, 12)}`);
  const invalidRelease = runPrepare(repoRoot, path.join(temporaryRoot, "invalid-release.json"), {
    OT_BUILD_KIND: "release",
    OT_VERSION: "0.6.0",
    GIT_DIR: path.join(temporaryRoot, "source-archive-without-git-metadata"),
  });
  assert.notEqual(invalidRelease.status, 0, "release provenance must fail closed without a full revision");

  const packageLock = JSON.parse(await readFile(path.join(uiRoot, "package-lock.json"), "utf8"));
  const thirdPartyNotices = await readFile(path.join(uiRoot, "THIRD-PARTY-NOTICES.txt"), "utf8");
  for (const [installPath, dependency] of Object.entries(packageLock.packages)) {
    if (!installPath.startsWith("node_modules/") || dependency.dev || !dependency.version) continue;
    const packageName = installPath.slice(installPath.lastIndexOf("node_modules/") + "node_modules/".length);
    assert.ok(
      thirdPartyNotices.includes(`${packageName}@${dependency.version} (`),
      `production package notice is present for ${packageName}@${dependency.version}`,
    );
  }

  const missingRoot = path.join(temporaryRoot, "missing-source");
  await mkdir(missingRoot, { recursive: true });
  await cp(path.join(repoRoot, "VERSION"), path.join(missingRoot, "VERSION"));
  for (const document of manifest.documents) {
    if (document.sourcePath === "docs/GREENHOUSE.md") continue;
    const source = path.join(repoRoot, document.sourcePath);
    const destination = path.join(missingRoot, document.sourcePath);
    await mkdir(path.dirname(destination), { recursive: true });
    await cp(source, destination);
  }
  const missingResult = runPrepare(missingRoot, path.join(temporaryRoot, "missing.json"));
  assert.notEqual(missingResult.status, 0, "missing required documentation must fail the build step");
  assert.match(missingResult.stderr, /required documentation is missing: docs\/GREENHOUSE\.md/);
  process.stdout.write("Documentation AST, bundled README headings and anchors, build provenance, Markdown safety, production notices, and missing-file checks passed.\n");
} finally {
  await rm(temporaryRoot, { recursive: true, force: true });
}
