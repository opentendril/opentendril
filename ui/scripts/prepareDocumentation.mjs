import { extractMarkdownHeadings } from "./markdown-structure.mjs";
import { execFileSync } from "node:child_process";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const uiRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const defaultSourceRoot = path.resolve(uiRoot, "..");

function parseArgs(args) {
  const options = {};
  for (let index = 0; index < args.length; index += 1) {
    const argument = args[index];
    if (argument === "--source-root" || argument === "--output") {
      const value = args[index + 1];
      if (!value || value.startsWith("--")) throw new Error(`${argument} requires a path`);
      options[argument === "--source-root" ? "sourceRoot" : "output"] = value;
      index += 1;
    } else {
      throw new Error(`unsupported argument: ${argument}`);
    }
  }
  return options;
}

function parseManifest(text) {
  const documents = [];
  const topics = [];
  for (const [index, rawLine] of text.split(/\r?\n/).entries()) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const fields = line.split("|");
    if (fields[0] === "document" && fields.length === 4) {
      const [, id, title, sourcePath] = fields;
      documents.push({ id, title, sourcePath });
    } else if (fields[0] === "topic" && fields.length === 5) {
      const [, id, title, documentId, section] = fields;
      topics.push({ id, title, documentId, section });
    } else {
      throw new Error(`invalid documentation manifest line ${index + 1}`);
    }
  }

  const ids = new Set();
  const paths = new Set();
  for (const document of documents) {
    if (!/^[a-z0-9-]+$/.test(document.id) || ids.has(document.id)) {
      throw new Error(`invalid or duplicate document id: ${document.id}`);
    }
    if (!document.title || !document.sourcePath || path.posix.isAbsolute(document.sourcePath) ||
      path.posix.normalize(document.sourcePath) !== document.sourcePath ||
      document.sourcePath.split("/").includes("..")) {
      throw new Error(`unsafe or invalid document source path: ${document.sourcePath}`);
    }
    if (paths.has(document.sourcePath)) throw new Error(`duplicate document path: ${document.sourcePath}`);
    ids.add(document.id);
    paths.add(document.sourcePath);
  }

  const topicIds = new Set();
  for (const topic of topics) {
    if (!/^[a-z0-9-]+$/.test(topic.id) || topicIds.has(topic.id)) {
      throw new Error(`invalid or duplicate topic id: ${topic.id}`);
    }
    if (!ids.has(topic.documentId) || !topic.section) {
      throw new Error(`topic ${topic.id} references an unknown document or section`);
    }
    topicIds.add(topic.id);
  }
  if (documents.length === 0 || topics.length === 0) {
    throw new Error("documentation manifest must include documents and topics");
  }
  return { documents, topics };
}

function sourceRevision(sourceRoot) {
  if (process.env.OT_REVISION) {
    if (!/^[0-9a-f]{40,64}$/i.test(process.env.OT_REVISION)) {
      throw new Error("OT_REVISION must be a full 40- or 64-character source revision");
    }
    return process.env.OT_REVISION.toLowerCase();
  }
  try {
    const revision = execFileSync("git", ["rev-parse", "HEAD"], {
      cwd: sourceRoot,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    }).trim();
    if (/^[0-9a-f]{40,64}$/i.test(revision)) return revision.toLowerCase();
  } catch {
    // Source archives and isolated build contexts do not carry Git metadata.
  }
  return "development";
}

async function prepareDocumentation({ sourceRoot, output }) {
  const manifestText = await readFile(path.join(uiRoot, "documentation-manifest.txt"), "utf8");
  const manifest = parseManifest(manifestText);
  const documents = [];

  for (const entry of manifest.documents) {
    const absolutePath = path.resolve(sourceRoot, entry.sourcePath);
    const relativePath = path.relative(sourceRoot, absolutePath);
    if (relativePath.startsWith("..") || path.isAbsolute(relativePath)) {
      throw new Error(`documentation path escapes source root: ${entry.sourcePath}`);
    }
    let markdown;
    try {
      markdown = await readFile(absolutePath, "utf8");
    } catch (error) {
      throw new Error(`required documentation is missing: ${entry.sourcePath}`, { cause: error });
    }
    documents.push({
      id: entry.id,
      title: entry.title,
      path: entry.sourcePath,
      markdown,
    });
  }

  let version = process.env.OT_VERSION?.trim();
  if (!version) {
    try {
      version = (await readFile(path.join(sourceRoot, "VERSION"), "utf8")).trim();
    } catch {
      version = "development";
    }
  }
  const revision = sourceRevision(sourceRoot);
  const buildKind = process.env.OT_BUILD_KIND || "development";
  if (!["development", "release"].includes(buildKind)) {
    throw new Error("OT_BUILD_KIND must be development or release");
  }
  const development = buildKind === "development";
  if (!development && (!process.env.OT_VERSION?.trim() || revision === "development")) {
    throw new Error("release documentation identity requires explicit OT_VERSION and a full OT_REVISION");
  }

  for (const topic of manifest.topics) {
    const document = documents.find((item) => item.id === topic.documentId);
    if (!document || !extractMarkdownHeadings(document.markdown).some((heading) => heading.id === topic.section)) {
      throw new Error(`topic ${topic.id} references a missing Markdown heading: ${topic.section}`);
    }
  }

  const bundle = {
    schemaVersion: 1,
    version,
    revision,
    development,
    identity: `OpenTendril ${version} · ${buildKind} build${revision === "development" ? "" : ` · source ${revision.slice(0, 12)}`}`,
    documents,
    topics: manifest.topics,
  };

  await mkdir(path.dirname(output), { recursive: true });
  await writeFile(output, `${JSON.stringify(bundle)}\n`, "utf8");
  return bundle;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const options = parseArgs(process.argv.slice(2));
    const sourceRoot = path.resolve(
      options.sourceRoot || process.env.OT_DOCUMENTATION_SOURCE_ROOT || defaultSourceRoot,
    );
    const output = path.resolve(options.output || path.join(uiRoot, "public", "documentation-manifest.json"));
    const bundle = await prepareDocumentation({ sourceRoot, output });
    process.stdout.write(`Bundled ${bundle.documents.length} canonical documents for ${bundle.identity}\n`);
  } catch (error) {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 1;
  }
}

export { parseManifest, prepareDocumentation };
