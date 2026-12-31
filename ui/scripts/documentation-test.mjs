import assert from "node:assert/strict";
import { cp, mkdtemp, mkdir, readFile, rm } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { parseManifest } from "./prepareDocumentation.mjs";

const uiRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = path.resolve(uiRoot, "..");
const script = path.join(uiRoot, "scripts", "prepareDocumentation.mjs");
const temporaryRoot = await mkdtemp(path.join(os.tmpdir(), "opentendril-docs-test-"));

function headingIds(markdown) {
  const counts = new Map();
  const ids = new Set();
  for (const line of markdown.split(/\r?\n/)) {
    const match = /^ {0,3}(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line);
    if (!match) continue;
    const title = match[2]
      .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
      .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
      .replace(/`([^`]*)`/g, "$1")
      .replace(/<[^>]*>/g, "")
      .replace(/[\\*_~]/g, "")
      .normalize("NFKD")
      .replace(/\p{M}/gu, "")
      .toLowerCase()
      .replace(/[^\p{Letter}\p{Number}\s_-]/gu, "")
      .trim()
      .replace(/[\s]+/g, "-")
      .replace(/-+/g, "-");
    const count = counts.get(title) ?? 0;
    counts.set(title, count + 1);
    ids.add(count === 0 ? title : `${title}-${count}`);
  }
  return ids;
}

function runPrepare(sourceRoot, output) {
  return spawnSync(process.execPath, [script, "--source-root", sourceRoot, "--output", output], {
    cwd: repoRoot,
    encoding: "utf8",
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
  const result = runPrepare(repoRoot, output);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  const bundle = JSON.parse(await readFile(output, "utf8"));
  assert.deepEqual(bundle.documents.map((document) => document.path), manifest.documents.map((document) => document.sourcePath));
  assert.equal(bundle.documents.length, 7);
  assert.equal(bundle.topics.length, manifest.topics.length);
  for (const topic of bundle.topics) {
    const document = bundle.documents.find((item) => item.id === topic.documentId);
    assert.ok(document, `topic ${topic.id} references a bundled document`);
    assert.ok(headingIds(document.markdown).has(topic.section), `topic ${topic.id} references an existing heading`);
  }
  assert.match(bundle.identity, /OpenTendril/);
  assert.ok(bundle.revision === "development" || /^[0-9a-f]{40,64}$/.test(bundle.revision));
  assert.ok(bundle.documents.every((document) => document.markdown.length > 0));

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
  process.stdout.write("Documentation manifest, source identity, path safety, and missing-file checks passed.\n");
} finally {
  await rm(temporaryRoot, { recursive: true, force: true });
}
