import { useEffect, useMemo, useRef, useState } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import {
  extractDocumentationHeadings,
  extractSectionSummary,
  loadDocumentationBundle,
  resolveInternalDocumentationLink,
  resolveRepositorySourceLink,
  safeDocumentationUrl,
  type DocumentationBundle,
} from "../lib/documentation";

export type DocumentationTarget = {
  documentId: string;
  section?: string;
};

function sourceUrl(bundle: DocumentationBundle, sourcePath: string): string | null {
  if (!/^[0-9a-f]{40,64}$/i.test(bundle.revision)) return null;
  return `https://github.com/opentendril/opentendril/blob/${bundle.revision}/${sourcePath.split("/").map(encodeURIComponent).join("/")}`;
}

export function DocumentationLibrary({
  initialDocumentId = "about",
  initialSection,
  onClose,
}: {
  initialDocumentId?: string;
  initialSection?: string;
  onClose: () => void;
}) {
  const [bundle, setBundle] = useState<DocumentationBundle | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [selectedDocumentId, setSelectedDocumentId] = useState(initialDocumentId);
  const [selectedSection, setSelectedSection] = useState(initialSection ?? "");
  const [anchorRequest, setAnchorRequest] = useState(0);
  const readerRef = useRef<HTMLElement>(null);

  useEffect(() => {
    let active = true;
    void loadDocumentationBundle().then(
      (next) => {
        if (active) setBundle(next);
      },
      (error: unknown) => {
        if (active) setLoadError(error instanceof Error ? error.message : String(error));
      },
    );
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    setSelectedDocumentId(initialDocumentId);
    setSelectedSection(initialSection ?? "");
    setAnchorRequest((value) => value + 1);
  }, [initialDocumentId, initialSection]);

  const selectedDocument = bundle?.documents.find((document) => document.id === selectedDocumentId) ??
    bundle?.documents.find((document) => document.id === "about") ?? null;
  const headings = useMemo(
    () => (selectedDocument ? extractDocumentationHeadings(selectedDocument.markdown) : []),
    [selectedDocument],
  );

  useEffect(() => {
    if (!selectedSection || !selectedDocument || !readerRef.current) return;
    const frame = window.requestAnimationFrame(() => {
      const target = readerRef.current?.querySelector<HTMLElement>(`[id="${CSS.escape(selectedSection)}"]`);
      target?.scrollIntoView({ block: "start", behavior: "auto" });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [selectedDocument, selectedSection, anchorRequest]);

  function selectTarget(target: DocumentationTarget) {
    setSelectedDocumentId(target.documentId);
    setSelectedSection(target.section ?? "");
    setAnchorRequest((value) => value + 1);
  }

  if (!bundle) {
    return (
      <section className="documentation-library" aria-labelledby="documentation-title" data-testid="documentation-library">
        <header className="documentation-heading">
          <div>
            <p className="page-eyebrow">OpenTendril help</p>
            <h1 id="documentation-title">Help</h1>
          </div>
          <button type="button" className="btn" aria-label="Return to previous view" onClick={onClose}>
            Return
          </button>
        </header>
        <p className={loadError ? "documentation-error" : "documentation-loading"} role={loadError ? "alert" : "status"}>
          {loadError ? `Bundled documentation is unavailable: ${loadError}` : "Opening bundled documentation…"}
        </p>
      </section>
    );
  }

  let headingCursor = 0;
  const components: Components = {
    h1({ children }) {
      const heading = headings[headingCursor++];
      return <h1 id={heading?.id}>{children}</h1>;
    },
    h2({ children }) {
      const heading = headings[headingCursor++];
      return <h2 id={heading?.id}>{children}</h2>;
    },
    h3({ children }) {
      const heading = headings[headingCursor++];
      return <h3 id={heading?.id}>{children}</h3>;
    },
    h4({ children }) {
      const heading = headings[headingCursor++];
      return <h4 id={heading?.id}>{children}</h4>;
    },
    h5({ children }) {
      const heading = headings[headingCursor++];
      return <h5 id={heading?.id}>{children}</h5>;
    },
    h6({ children }) {
      const heading = headings[headingCursor++];
      return <h6 id={heading?.id}>{children}</h6>;
    },
    img() {
      return null;
    },
    a({ href, children }) {
      const rawHref = href ?? "";
      const internal = selectedDocument
        ? resolveInternalDocumentationLink(selectedDocument.path, rawHref, bundle.documents)
        : null;
      if (internal) {
        return (
          <a
            href={`#${internal.documentId}${internal.section ? `:${internal.section}` : ""}`}
            onClick={(event) => {
              event.preventDefault();
              selectTarget(internal);
            }}
          >
            {children}
          </a>
        );
      }
      const safeHref = safeDocumentationUrl(rawHref);
      if (safeHref && /^[a-z][a-z0-9+.-]*:/i.test(safeHref)) {
        return (
          <a href={safeHref} target={safeHref.startsWith("mailto:") ? undefined : "_blank"} rel="noreferrer noopener">
            {children}
            {safeHref.startsWith("mailto:") ? null : <span className="external-link-mark" aria-hidden="true"> ↗</span>}
          </a>
        );
      }
      const repositorySource = selectedDocument
        ? resolveRepositorySourceLink(selectedDocument.path, rawHref, bundle.revision)
        : null;
      if (repositorySource) {
        return (
          <a href={repositorySource} target="_blank" rel="noreferrer noopener">
            {children}<span className="external-link-mark" aria-hidden="true"> ↗</span>
          </a>
        );
      }
      if (rawHref.startsWith("#")) {
        const section = rawHref.slice(1);
        return (
          <a href={rawHref} onClick={(event) => { event.preventDefault(); selectTarget({ documentId: selectedDocumentId, section }); }}>
            {children}
          </a>
        );
      }
      return <span className="documentation-blocked-link">{children}</span>;
    },
  };
  const currentSource = selectedDocument ? sourceUrl(bundle, selectedDocument.path) : null;

  return (
    <section className="documentation-library" aria-labelledby="documentation-title" data-testid="documentation-library">
      <header className="documentation-heading">
        <div>
          <p className="page-eyebrow">Release-matched reference</p>
          <h1 id="documentation-title">Help</h1>
          <p>Read canonical OpenTendril documentation without leaving this Greenhouse view.</p>
        </div>
        <button type="button" className="btn" aria-label="Return to previous view" onClick={onClose}>
          Return
        </button>
      </header>

      <div className="documentation-layout">
        <nav className="documentation-topics" aria-label="Documentation topics">
          <h2>Topics</h2>
          {bundle.documents.map((document) => (
            <button
              key={document.id}
              type="button"
              aria-current={selectedDocument?.id === document.id ? "page" : undefined}
              onClick={() => selectTarget({ documentId: document.id })}
            >
              {document.title}
            </button>
          ))}
        </nav>

        <article className="documentation-reader" ref={readerRef} aria-label={selectedDocument?.title ?? "Documentation"}>
          {selectedDocument ? (
            <>
              <header className="documentation-article-heading">
                <p className="page-eyebrow">{selectedDocument.path}</p>
                <h2>{selectedDocument.title}</h2>
                <p className="documentation-identity" data-testid="documentation-build-identity">
                  {bundle.identity}
                </p>
              </header>
              <div className="documentation-content" data-testid="documentation-content">
                <ReactMarkdown
                  remarkPlugins={[remarkGfm]}
                  skipHtml
                  disallowedElements={["img", "iframe", "video", "audio", "object", "embed", "script", "style"]}
                  urlTransform={(url) => safeDocumentationUrl(url)}
                  components={components}
                >
                  {selectedDocument.markdown}
                </ReactMarkdown>
              </div>
              <footer className="documentation-external-links">
                <a href="https://github.com/opentendril/opentendril" target="_blank" rel="noreferrer noopener">Repository ↗</a>
                <a href="https://github.com/opentendril/opentendril/releases" target="_blank" rel="noreferrer noopener">Releases ↗</a>
                <a href="https://github.com/opentendril/opentendril/issues" target="_blank" rel="noreferrer noopener">Report an issue ↗</a>
                {currentSource ? (
                  <a href={currentSource} target="_blank" rel="noreferrer noopener" data-testid="documentation-source-link">
                    Source at this revision ↗
                  </a>
                ) : null}
              </footer>
            </>
          ) : null}
        </article>

        <aside className="documentation-toc" aria-label="On this page">
          <h2>On this page</h2>
          {headings.filter((heading) => heading.level > 1 && heading.level < 5).map((heading) => (
            <button
              key={`${heading.id}-${heading.level}`}
              type="button"
              className={`documentation-toc-level-${heading.level}`}
              onClick={() => selectTarget({ documentId: selectedDocumentId, section: heading.id })}
            >
              {heading.title}
            </button>
          ))}
        </aside>
      </div>
    </section>
  );
}

export function HelpEntry({ onClick, active = false }: { onClick: () => void; active?: boolean }) {
  return (
    <button
      className={active ? "help-entry active" : "help-entry"}
      type="button"
      onClick={onClick}
      aria-label="Open Help"
      aria-current={active ? "page" : undefined}
    >
      <span aria-hidden="true">Help</span>
      <small>Release documentation</small>
    </button>
  );
}

export function ContextHelpButton({ topic, onClick }: { topic: string; onClick: () => void }) {
  return (
    <button className="context-help-button" type="button" onClick={onClick} aria-label={`Help with ${topic}`} title={`Help with ${topic}`}>
      ?
    </button>
  );
}

export function ContextualHelpPanel({
  topicId,
  relatedTopicIds = [],
  onLearnMore,
  onClose,
}: {
  topicId: string;
  relatedTopicIds?: string[];
  onLearnMore: (target: DocumentationTarget) => void;
  onClose: () => void;
}) {
  const [bundle, setBundle] = useState<DocumentationBundle | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  useEffect(() => {
    let active = true;
    void loadDocumentationBundle().then(
      (next) => { if (active) setBundle(next); },
      (error: unknown) => { if (active) setLoadError(error instanceof Error ? error.message : String(error)); },
    );
    return () => { active = false; };
  }, []);

  const topic = bundle?.topics.find((item) => item.id === topicId);
  const document = bundle?.documents.find((item) => item.id === topic?.documentId);
  const summary = topic && document ? extractSectionSummary(document.markdown, topic.section) : null;
  const relatedTopics = bundle?.topics.filter((item) => relatedTopicIds.includes(item.id)) ?? [];

  return (
    <section className="context-help-panel" aria-label="Contextual help" data-testid={`context-help-${topicId}`}>
      <button className="context-help-close" type="button" aria-label="Close contextual help" onClick={onClose}>×</button>
      <h2>{topic?.title ?? "Contextual Help"}</h2>
      {summary ? <p>{summary}</p> : <p>{loadError ? "Bundled help is unavailable." : "Loading the bundled explanation…"}</p>}
      {topic ? (
        <button
          className="context-help-learn-more"
          type="button"
          onClick={() => onLearnMore({ documentId: topic.documentId, section: topic.section })}
        >
          Learn more: {topic.title} <span aria-hidden="true">→</span>
        </button>
      ) : null}
      {relatedTopics.length > 0 ? (
        <nav className="context-help-related" aria-label="Related help topics">
          {relatedTopics.map((related) => (
            <button
              key={related.id}
              type="button"
              onClick={() => onLearnMore({ documentId: related.documentId, section: related.section })}
            >
              {related.title} →
            </button>
          ))}
        </nav>
      ) : null}
      <span className="context-help-note">Opens bundled documentation · returns to this view</span>
    </section>
  );
}

