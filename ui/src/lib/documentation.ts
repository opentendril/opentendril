import { extractMarkdownHeadings, extractMarkdownSectionSummary } from "../../scripts/markdown-structure.mjs";
export type DocumentationDocument = {
  id: string;
  title: string;
  path: string;
  markdown: string;
};

export type DocumentationTopic = {
  id: string;
  title: string;
  documentId: string;
  section: string;
};

export type DocumentationBundle = {
  schemaVersion: number;
  version: string;
  revision: string;
  development: boolean;
  identity: string;
  documents: DocumentationDocument[];
  topics: DocumentationTopic[];
};

export type DocumentationHeading = {
  level: number;
  title: string;
  id: string;
};

let bundleRequest: Promise<DocumentationBundle> | null = null;

export function loadDocumentationBundle(): Promise<DocumentationBundle> {
  if (!bundleRequest) {
    bundleRequest = fetch("/documentation-manifest.json", { cache: "no-store" }).then(async (response) => {
      if (!response.ok) throw new Error(`Bundled documentation could not be loaded (${response.status})`);
      const bundle = (await response.json()) as DocumentationBundle;
      if (
        bundle.schemaVersion !== 1 ||
        !Array.isArray(bundle.documents) ||
        !Array.isArray(bundle.topics) ||
        !bundle.documents.some((document) => document.id === "about")
      ) {
        throw new Error("Bundled documentation identity is invalid");
      }
      return bundle;
    }).catch((error: unknown) => {
      bundleRequest = null;
      throw error;
    });
  }
  return bundleRequest;
}

export function extractDocumentationHeadings(markdown: string): DocumentationHeading[] {
  return extractMarkdownHeadings(markdown);
}

export function extractSectionSummary(markdown: string, sectionId: string): string | null {
  return extractMarkdownSectionSummary(markdown, sectionId);
}

export function resolveInternalDocumentationLink(
  currentPath: string,
  href: string,
  documents: DocumentationDocument[],
): { documentId: string; section: string } | null {
  if (!href || href.startsWith("//")) return null;
  let target: URL;
  try {
    target = new URL(href, `https://documentation.invalid/${currentPath.replace(/^\/+/, "")}`);
  } catch {
    return null;
  }
  if (target.origin !== "https://documentation.invalid") return null;
  let pathName: string;
  try {
    pathName = decodeURIComponent(target.pathname).replace(/^\/+/, "");
  } catch {
    return null;
  }
  const document = documents.find((item) => item.path === pathName);
  if (!document) return null;
  return { documentId: document.id, section: target.hash.replace(/^#/, "") };
}

export function safeDocumentationUrl(value: string): string | null {
  if (!value || value.startsWith("//")) return null;
  if (value.startsWith("#")) return value;
  if (!/^[a-z][a-z0-9+.-]*:/i.test(value)) return value;
  try {
    const url = new URL(value);
    return ["https:", "http:", "mailto:"].includes(url.protocol) ? value : null;
  } catch {
    return null;
  }
}

export function resolveRepositorySourceLink(
  currentPath: string,
  href: string,
  revision: string,
): string | null {
  if (
    !href ||
    href.startsWith("//") ||
    href.startsWith("#") ||
    /^[a-z][a-z0-9+.-]*:/i.test(href) ||
    !/^[0-9a-f]{40,64}$/i.test(revision)
  ) {
    return null;
  }

  const rawPath = href.split(/[?#]/, 1)[0];
  if (!rawPath) return null;
  let pathStack = rawPath.startsWith("/")
    ? []
    : currentPath.replace(/^\/+/, "").split("/").slice(0, -1);
  try {
    for (const rawSegment of rawPath.split("/")) {
      const segment = decodeURIComponent(rawSegment);
      if (segment === "" || segment === ".") continue;
      if (segment === "..") {
        if (pathStack.length === 0) return null;
        pathStack = pathStack.slice(0, -1);
      } else if (segment.includes("/") || segment.includes("\\") || segment.includes("\0")) {
        return null;
      } else {
        pathStack.push(segment);
      }
    }
  } catch {
    return null;
  }
  if (pathStack.length === 0) return null;

  const repositoryPath = pathStack.map((segment) => encodeURIComponent(segment)).join("/");
  let target: URL;
  try {
    target = new URL(href, `https://documentation.invalid/${currentPath.replace(/^\/+/, "")}`);
  } catch {
    return null;
  }
  if (target.origin !== "https://documentation.invalid") return null;
  return `https://github.com/opentendril/opentendril/blob/${revision.toLowerCase()}/${repositoryPath}${target.search}${target.hash}`;
}
