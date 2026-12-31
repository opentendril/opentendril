export type MarkdownNode = {
  type: string;
  depth?: number;
  value?: string;
  alt?: string | null;
  children?: MarkdownNode[];
};

export type MarkdownHeading = {
  level: number;
  title: string;
  id: string;
};

export type MarkdownRoot = MarkdownNode & { children: MarkdownNode[] };

export function parseMarkdown(markdown: string): MarkdownRoot;
export function markdownNodeText(node: MarkdownNode): string;
export function extractMarkdownHeadings(markdown: string): MarkdownHeading[];
export function extractMarkdownSectionSummary(markdown: string, sectionId: string): string | null;
