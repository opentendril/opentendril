// Welcome flow: a non-technical operator points the Command Center at a Stem
// and pastes the operator key — no .env editing. The key is verified live
// against /health (no auth) and /v1/sessions (bearer-authenticated) before we
// let them in, then persisted to localStorage.

import { useState } from "react";
import { stemApi, StemApiError } from "../lib/api";
import { useConnection } from "../state/connection";
import { TendrilMark } from "./TendrilMark";
import { DocumentationLibrary, HelpEntry, type DocumentationTarget } from "./DocumentationLibrary";

type Status =
  | { kind: "idle" }
  | { kind: "busy"; text: string }
  | { kind: "err"; text: string }
  | { kind: "ok"; text: string };

const greenhouseUnreachable =
  "Greenhouse cannot reach the configured Stem transport";

/** Classify a /health failure without treating transport errors as auth failures. */
export function diagnoseHealthFailure(err: unknown): string {
  if (err instanceof StemApiError && err.status === 503) {
    return "Stem answered but reports degraded health";
  }
  return greenhouseUnreachable;
}

export function Onboarding() {
  const configure = useConnection((s) => s.configure);
  const [operatorName, setOperatorName] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [status, setStatus] = useState<Status>({ kind: "idle" });
  const [helpTarget, setHelpTarget] = useState<DocumentationTarget | null>(null);

  async function takeRoot() {
    const conn = { baseUrl: baseUrl.trim().replace(/\/+$/, ""), apiKey: apiKey.trim() };
    if (!conn.apiKey) {
      setStatus({ kind: "err", text: "Enter your Botanist key to continue" });
      return;
    }

    setStatus({ kind: "busy", text: "Reaching the Stem…" });
    try {
      await stemApi.health(conn);
    } catch (err) {
      setStatus({ kind: "err", text: diagnoseHealthFailure(err) });
      return;
    }

    setStatus({ kind: "busy", text: "Verifying operator key…" });
    try {
      await stemApi.listSessions(conn);
    } catch (err) {
      if (err instanceof StemApiError && err.status === 401) {
        setStatus({
          kind: "err",
          text: "Botanist key rejected",
        });
        return;
      }
      setStatus({ kind: "err", text: `Could not list sessions: ${String(err)}` });
      return;
    }

    setStatus({ kind: "ok", text: "Rooted. Entering the garden…" });
    window.setTimeout(
      () => configure({ baseUrl: conn.baseUrl, apiKey: conn.apiKey, operatorName: operatorName.trim() }),
      450,
    );
  }

  const busy = status.kind === "busy";

  if (helpTarget) {
    return (
      <div className="onboard-stage onboard-help-stage">
        <DocumentationLibrary
          initialDocumentId={helpTarget.documentId}
          initialSection={helpTarget.section}
          onClose={() => setHelpTarget(null)}
        />
      </div>
    );
  }

  return (
    <div className="onboard-stage">
      <HelpEntry onClick={() => setHelpTarget({ documentId: "about" })} />
      <form
        className="onboard glass"
        onSubmit={(e) => {
          e.preventDefault();
          void takeRoot();
        }}
      >
        <TendrilMark className="onboard-mark" />
        <h1>
          Welcome to the <em>OpenTendril</em> Command Center
        </h1>
        <p className="lede">
          One living view of every Tendril your Stem is growing. Tell the
          garden where its roots are — you will only do this once.
        </p>

        <div className="field">
          <label htmlFor="ob-name">Your name (optional)</label>
          <input
            id="ob-name"
            value={operatorName}
            onChange={(e) => setOperatorName(e.target.value)}
            placeholder="Operator"
            autoComplete="name"
          />
        </div>

        <div className="field">
          <label htmlFor="ob-url">Stem address</label>
          <input
            id="ob-url"
            value={baseUrl}
            onChange={(e) => setBaseUrl(e.target.value)}
            placeholder="Leave empty for this origin (recommended)"
            spellCheck={false}
          />
          <span className="hint">
            Empty uses this page's origin — the normal Greenhouse path.
            The browser talks only to this origin. Set a full URL only if you
            intentionally reach a separate Stem that allows cross-origin
            requests.
          </span>
        </div>

        <div className="field">
          <label htmlFor="ob-key">Botanist key</label>
          <input
            id="ob-key"
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="BOTANIST_KEY"
            spellCheck={false}
            autoComplete="off"
            required
          />
          <span className="hint">
            Required. Stored in this browser after successful onboarding and
            presented to the Stem for Botanist authentication.
          </span>
        </div>

        <div
          className={`onboard-status ${status.kind === "err" ? "err" : status.kind === "ok" ? "ok" : status.kind === "busy" ? "busy" : ""}`}
        >
          {status.kind !== "idle" ? status.text : ""}
        </div>

        <button className="btn-primary" type="submit" disabled={busy}>
          {busy ? "Taking root…" : "Take root"}
        </button>
      </form>
    </div>
  );
}
