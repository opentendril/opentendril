import remarkGfm from "remark-gfm";
import remarkParse from "remark-parse";
import { unified } from "unified";

const markdownParser = unified().use(remarkParse).use(remarkGfm);

export function parseMarkdown(markdown) {
  return markdownParser.parse(markdown);
}

export function markdownNodeText(node) {
  if (node.type === "text" || node.type === "inlineCode") return node.value ?? "";
  if (node.type === "image" || node.type === "imageReference") return node.alt ?? "";
  if (node.type === "break") return " ";
  if (node.type === "html") return "";
  return (node.children ?? []).map(markdownNodeText).join("");
}

function slugBase(title) {
  return markdownNodeText(title)
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^\p{Letter}\p{Number}\s_-]/gu, "")
    .trim()
    .replace(/[\s]+/g, "-")
    .replace(/-+/g, "-");
}

function collectHeadings(root) {
  const headings = [];
  const counts = new Map();
  const visit = (node) => {
    if (node.type === "heading" && typeof node.depth === "number") {
      const title = markdownNodeText(node).replace(/\s+/g, " ").trim();
      const base = slugBase(node) || "section";
      const count = counts.get(base) ?? 0;
      counts.set(base, count + 1);
      headings.push({ node, level: node.depth, title, id: count === 0 ? base : `${base}-${count}` });
    }
    for (const child of node.children ?? []) visit(child);
  };
  visit(root);
  return headings;
}

export function extractMarkdownHeadings(markdown) {
  return collectHeadings(parseMarkdown(markdown)).map(({ level, title, id }) => ({ level, title, id }));
}

function findSiblingContext(nodes, target) {
  for (let index = 0; index < nodes.length; index += 1) {
    const node = nodes[index];
    if (node === target) return { nodes, index };
    const context = findSiblingContext(node.children ?? [], target);
    if (context) return context;
  }
  return null;
}

export function extractMarkdownSectionSummary(markdown, sectionId) {
  const root = parseMarkdown(markdown);
  const heading = collectHeadings(root).find((item) => item.id === sectionId);
  if (!heading) return null;
  const context = findSiblingContext(root.children, heading.node);
  if (!context) return null;

  for (const node of context.nodes.slice(context.index + 1)) {
    if (node.type === "heading" && (node.depth ?? 6) <= heading.level) break;
    if (node.type === "paragraph") {
      const summary = markdownNodeText(node).replace(/\s+/g, " ").trim();
      if (summary) return summary;
    }
  }
  return null;
}
