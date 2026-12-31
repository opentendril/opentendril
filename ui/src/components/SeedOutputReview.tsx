import { useEffect, useState } from "react";
import {
  diagnosticLine,
  failureCategoryLabel,
  filesModifiedFromEvents,
  toolActivityFromEvents,
} from "../lib/observation";
import type { EventRecord, SproutRun } from "../lib/types";
import { useStem } from "../state/store";
import { FruitResult } from "./FruitResult";

type ReviewView = "summary" | "changes" | "logs" | "events" | "verification";

const reviewViews: Array<{ id: ReviewView; label: string }> = [
  { id: "summary", label: "Summary" },
  { id: "changes", label: "Changes" },
  { id: "logs", label: "Logs" },
  { id: "events", label: "Events" },
  { id: "verification", label: "Verification" },
];

function timeLabel(value?: string): string {
  if (!value) return "Not recorded";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "Unknown" : date.toLocaleString();
}

function associatedSprouts(runs: SproutRun[], runIds: Set<string>): SproutRun[] {
  return runs.filter((run) => runIds.has(run.runId));
}

function sproutEvidence(run: SproutRun) {
  return (
    <article className="tool-row" key={run.runId}>
      <strong>{run.transcript?.trim() || run.runId}</strong>
      <span>{run.status} · {run.outcome || "outcome not recorded"}</span>
      {run.failureCategory ? <span>{failureCategoryLabel(run.failureCategory)}</span> : null}
      {run.failureStage ? <span>Failure stage: {run.failureStage}</span> : null}
      {run.diagnosticCode ? <span>Diagnostic code: {run.diagnosticCode}</span> : null}
      {diagnosticLine(run) ? <p>{diagnosticLine(run)}</p> : null}
      {run.error ? <details><summary>Captured Sprout error</summary><pre className="log-block">{run.error}</pre></details> : null}
      {run.output !== undefined ? <details><summary>Captured Sprout output</summary><pre className="log-block">{run.output || "Captured Sprout output is empty."}</pre></details> : null}
    </article>
  );
}

function eventToolRows(events: EventRecord[]) {
  const tools = toolActivityFromEvents(events);
  return tools.length === 0 ? (
    <p className="engineering-empty">No tool activity was captured in these events.</p>
  ) : (
    <ul className="tool-list">
      {tools.map((tool, index) => (
        <li className="tool-row" key={tool.name + ":" + index}>
          <span className="tool-name">{tool.name}</span>
          <span>{tool.status}</span>
        </li>
      ))}
    </ul>
  );
}

export function SeedOutputReview({
  onOpenFruit,
}: {
  onOpenFruit: (fruitId: string) => void;
}) {
  const phytomerId = useStem((state) => state.seedReviewPhytomerId);
  const seedRun = useStem((state) =>
    state.seedReviewPhytomerId ? state.seedRunByPhytomer[state.seedReviewPhytomerId] : undefined,
  );
  const observation = useStem((state) =>
    state.seedReviewPhytomerId ? state.observationByPhytomer[state.seedReviewPhytomerId] : undefined,
  );
  const status = useStem((state) =>
    state.seedReviewPhytomerId ? state.seedReviewStatusByPhytomer[state.seedReviewPhytomerId] : undefined,
  );
  const events = useStem((state) =>
    state.seedReviewPhytomerId ? state.eventsBySession[state.seedReviewPhytomerId] ?? [] : [],
  );
  const eventsStatus = useStem((state) =>
    state.seedReviewPhytomerId ? state.eventsStatusBySession[state.seedReviewPhytomerId] : undefined,
  );
  const runs = useStem((state) =>
    state.seedReviewPhytomerId ? state.runsBySession[state.seedReviewPhytomerId] ?? [] : [],
  );
  const sessions = useStem((state) => state.sessions);
  const activeSessionId = useStem((state) => state.activeSessionId);
  const activeSeed = useStem((state) =>
    state.activeSessionId ? state.seedRunByPhytomer[state.activeSessionId] : undefined,
  );
  const closeReview = useStem((state) => state.closeDrilldown);
  const [view, setView] = useState<ReviewView>("summary");

  useEffect(() => {
    setView("summary");
  }, [phytomerId]);

  if (!phytomerId) return null;

  const eventsReady = eventsStatus === "ready";
  const eventsError = eventsStatus === "error";
  const diagnostics = observation?.verificationDiagnostics ?? seedRun?.verificationDiagnostics;
  const filesModified = eventsReady ? filesModifiedFromEvents(events) : undefined;
  const tools = eventsReady ? toolActivityFromEvents(events) : [];
  const runIds = new Set((observation?.sprouts ?? []).flatMap((sprout) => sprout.runId ? [sprout.runId] : []));
  const sprouts = associatedSprouts(runs, runIds);
  const activeSession = sessions.find((session) => session.sessionId === activeSessionId);
  const activeLabel =
    activeSeed?.goal?.trim() || activeSession?.preferences?.substrate || activeSessionId || "No active Phytomer";
  const title = seedRun?.goal?.trim() || "Engineering output review";
  const reviewPhase = status?.phase ?? (seedRun ? "ready" : "loading");
  const reviewMessage =
    reviewPhase === "loading"
      ? "Reading captured Seed evidence from the Stem..."
      : reviewPhase === "ready"
        ? "Captured Seed evidence loaded."
        : status?.message || "Seed evidence is unavailable.";

  return (
    <section className="run-review glass" role="dialog" aria-label="Engineering output review" data-testid="engineering-review">
      <div className="drawer-head">
        <div className="drawer-title">
          <span className={`status-chip ${seedRun?.status || "unknown"}`}>{seedRun?.status || "Seed review"}</span>
          <h2 title={seedRun?.handle || phytomerId}>{title}</h2>
          <p>Seed result · captured evidence</p>
        </div>
        <button type="button" className="btn-ghost" onClick={closeReview} aria-label="Close review">
          Close review
        </button>
      </div>

      <div className="drawer-body">
        <div className="review-context" data-testid="review-active-context">
          <div className="review-context-copy">
            <strong>Active Workbench · {activeLabel}</strong>
            <span>{activeSessionId || "No Phytomer selected"}</span>
            <p>Reviewing a result never changes the active Phytomer or execution context.</p>
          </div>
          <button type="button" className="btn-quiet" onClick={closeReview} aria-label="Return to Workbench and Garden">
            Return to Workbench
          </button>
        </div>

        <div
          className={`run-evidence-state ${reviewPhase}`}
          data-testid="seed-review-evidence"
          data-evidence-state={reviewPhase}
          role={reviewPhase === "error" ? "alert" : "status"}
          aria-live="polite"
        >
          {reviewMessage}
        </div>

        <div className="engineering-tabs" role="group" aria-label="Engineering output views">
          {reviewViews.map((item) => (
            <button
              key={item.id}
              type="button"
              aria-pressed={view === item.id}
              data-testid={`engineering-tab-${item.id}`}
              onClick={() => setView(item.id)}
            >
              {item.label}
            </button>
          ))}
        </div>

        {view === "summary" ? (
          <div className="engineering-panel" data-testid="engineering-panel-summary" aria-label="Summary">
            <section className="drawer-section">
              <h3>Recorded task</h3>
              <p className="observation-lead" data-testid="seed-review-goal">
                {seedRun?.goal || "Seed goal was not recorded."}
              </p>
              {seedRun ? (
                <div className="fact-grid">
                  <div className="fact"><div className="k">Seed lifecycle status</div><div className="v">{seedRun.status || "Not recorded"}</div></div>
                  <div className="fact"><div className="k">Execution outcome</div><div className="v">{observation?.executionOutcome ?? seedRun.executionOutcome ?? "Not recorded"}</div></div>
                  <div className="fact"><div className="k">Verification outcome</div><div className="v">{observation?.verificationOutcome ?? seedRun.verificationOutcome ?? "Not recorded"}</div></div>
                  <div className="fact"><div className="k">Iterations</div><div className="v">{seedRun.iterations}</div></div>
                  <div className="fact"><div className="k">Started</div><div className="v">{timeLabel(seedRun.startedAt)}</div></div>
                  <div className="fact"><div className="k">Finished</div><div className="v">{timeLabel(seedRun.finishedAt)}</div></div>
                </div>
              ) : (
                <p className="engineering-empty" data-testid="seed-result-unavailable">
                  The Stem has not provided a captured Seed result for this Phytomer.
                </p>
              )}
            </section>

            {seedRun ? (
              <FruitResult run={seedRun} observation={observation} showCapturedContent={false} onOpenFruit={onOpenFruit} />
            ) : null}

            <details className="run-observation" data-testid="seed-sprout-evidence">
              <summary>Captured Sprout transcripts and diagnostics ({sprouts.length})</summary>
              {sprouts.length === 0 ? (
                <p className="engineering-empty">No related Sprout transcript or diagnostic evidence was captured.</p>
              ) : (
                <div className="tool-list">{sprouts.map(sproutEvidence)}</div>
              )}
            </details>
          </div>
        ) : null}

        {view === "changes" ? (
          <div className="engineering-panel" data-testid="engineering-panel-changes" aria-label="Changes">
            <section className="drawer-section">
              <h3>Captured changed files</h3>
              {filesModified === undefined ? (
                <p className="engineering-empty">
                  {eventsStatus === "loading"
                    ? "Changed-file evidence is loading."
                    : eventsError
                      ? "Changed-file evidence is unavailable because persisted events could not be read."
                      : "No changed-file paths were captured for this Seed."}
                </p>
              ) : filesModified.length === 0 ? (
                <p className="engineering-empty">Captured event evidence reports no changed files.</p>
              ) : (
                <ul className="tool-list" data-testid="changed-file-paths">
                  {filesModified.map((file) => <li className="tool-row" data-testid="changed-file" key={file}><span className="tool-name">{file}</span></li>)}
                </ul>
              )}
            </section>
            <section className="drawer-section">
              <h3>Captured unified diff</h3>
              {seedRun?.diff === undefined ? (
                <p className="engineering-empty" data-testid="seed-diff-unavailable">Unified diff evidence was not captured.</p>
              ) : (
                <pre className="log-block engineering-diff" data-testid="captured-diff">
                  {seedRun.diff || "Captured diff is empty."}
                </pre>
              )}
            </section>
          </div>
        ) : null}

        {view === "logs" ? (
          <div className="engineering-panel" data-testid="engineering-panel-logs" aria-label="Logs">
            <section className="drawer-section">
              <h3>Captured Seed logs</h3>
              {seedRun?.logs === undefined ? (
                <p className="engineering-empty" data-testid="seed-logs-unavailable">Seed log evidence was not captured.</p>
              ) : (
                <pre className="log-block" data-testid="captured-logs">{seedRun.logs || "Captured Seed logs are empty."}</pre>
              )}
            </section>
            <details className="run-observation" data-testid="seed-sprout-output">
              <summary>Related Sprout output</summary>
              {sprouts.length === 0 ? (
                <p className="engineering-empty">No related Sprout output was captured.</p>
              ) : (
                <div className="tool-list">
                  {sprouts.map((sprout) => (
                    <article className="tool-row" key={sprout.runId}>
                      <strong>{sprout.transcript || sprout.runId}</strong>
                      {sprout.output !== undefined ? <pre className="log-block">{sprout.output || "Captured Sprout output is empty."}</pre> : <p>Sprout output was not captured.</p>}
                    </article>
                  ))}
                </div>
              )}
            </details>
          </div>
        ) : null}

        {view === "events" ? (
          <div className="engineering-panel" data-testid="engineering-panel-events" aria-label="Events">
            <section className="drawer-section">
              <h3>Persisted Phytomer events</h3>
              {eventsStatus === "loading" ? (
                <p className="engineering-empty">Persisted event evidence is loading.</p>
              ) : eventsError ? (
                <p className="engineering-empty" role="alert">Persisted event evidence is unavailable.</p>
              ) : events.length === 0 ? (
                <p className="engineering-empty">No persisted events were captured for this Phytomer.</p>
              ) : (
                <div className="engineering-event-list" data-testid="captured-events">
                  {events.map((event) => (
                    <details className="event-row" key={event.id}>
                      <summary><span className="e-type">{event.type}</span><span className="e-data">{timeLabel(event.createdAt)}</span></summary>
                      <pre className="log-block">{event.data ? JSON.stringify(event.data, null, 2) : "No event details were recorded."}</pre>
                    </details>
                  ))}
                </div>
              )}
            </section>
            <details className="run-tool-activity" data-testid="seed-tool-activity">
              <summary>Recorded tool activity ({tools.length})</summary>
              {eventsReady ? eventToolRows(events) : <p className="engineering-empty">Tool activity is unavailable until persisted events are read.</p>}
            </details>
          </div>
        ) : null}

        {view === "verification" ? (
          <div className="engineering-panel" data-testid="engineering-panel-verification" aria-label="Verification">
            {seedRun ? (
              <section className="drawer-section">
                <h3>Recorded Seed verification</h3>
                <div className="fact-grid">
                  <div className="fact"><div className="k">Verification outcome</div><div className="v">{observation?.verificationOutcome ?? seedRun.verificationOutcome ?? "Not recorded"}</div></div>
                  <div className="fact"><div className="k">Execution outcome</div><div className="v">{observation?.executionOutcome ?? seedRun.executionOutcome ?? "Not recorded"}</div></div>
                </div>
                {diagnostics === undefined ? (
                  <p className="engineering-empty">Per-iteration verification diagnostics were not captured.</p>
                ) : diagnostics.length === 0 ? (
                  <p className="engineering-empty">No per-iteration verification diagnostics were recorded.</p>
                ) : (
                  <ul className="verification-list" data-testid="verification-diagnostics">
                    {diagnostics.map((item) => (
                      <li key={item.iteration + ":" + item.outcome}>Iteration {item.iteration}: {item.outcome}{item.timedOut ? ", timed out" : ""}{typeof item.exitCode === "number" ? ", exit " + item.exitCode : ""}{item.message ? ". " + item.message : ""}</li>
                    ))}
                  </ul>
                )}
              </section>
            ) : (
              <p className="engineering-empty">Seed verification evidence was not captured.</p>
            )}
            <section className="drawer-section">
              <h3>Execution observation</h3>
              <p>Reported lifecycle status: {observation?.status || "Not recorded"}.</p>
              {observation?.publicationDiagnostic ? <pre className="log-block">{JSON.stringify(observation.publicationDiagnostic, null, 2)}</pre> : null}
            </section>
          </div>
        ) : null}
      </div>
    </section>
  );
}
