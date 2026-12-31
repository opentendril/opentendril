// Captured engineering review for one historical Sprout run. All panels read
// evidence already held by the store; changing the selected panel is local-only.

import { useEffect, useState } from "react";
import {
  diagnosticLine,
  failureCategoryLabel,
  filesModifiedFromEvents,
  observationLead,
  providerRequestLabel,
  resolvedProvider,
  toolActivityFromEvents,
  toolInvocationCount,
} from "../lib/observation";
import { terrariumProviderFact } from "../lib/terrarium";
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

function fmt(iso?: string): string {
  if (!iso) return "Not recorded";
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? "Unknown" : date.toLocaleString();
}

function durationOf(start: string, end?: string): string {
  if (!end) return "still growing";
  const ms = Date.parse(end) - Date.parse(start);
  if (!Number.isFinite(ms) || ms < 0) return "Unknown";
  if (ms < 1000) return `${ms}ms`;
  const seconds = ms / 1000;
  return seconds < 60 ? `${seconds.toFixed(1)}s` : `${Math.floor(seconds / 60)}m ${Math.round(seconds % 60)}s`;
}

export function DrilldownDrawer({ onOpenFruit }: { onOpenFruit: (fruitId: string) => void }) {
  const drilldown = useStem((state) => state.drilldown);
  const closeDrilldown = useStem((state) => state.closeDrilldown);
  const seedRun = useStem((state) => {
    const phytomerId = state.drilldown?.run.sessionId;
    return phytomerId ? state.seedRunByPhytomer[phytomerId] : undefined;
  });
  const seedObservation = useStem((state) => {
    const phytomerId = state.drilldown?.run.sessionId;
    return phytomerId ? state.observationByPhytomer[phytomerId] : undefined;
  });
  const activeSessionId = useStem((state) => state.activeSessionId);
  const activeSession = useStem((state) =>
    state.sessions.find((session) => session.sessionId === state.activeSessionId),
  );
  const activeSeedRun = useStem((state) =>
    state.activeSessionId ? state.seedRunByPhytomer[state.activeSessionId] : undefined,
  );
  const [view, setView] = useState<ReviewView>("summary");

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") closeDrilldown();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [closeDrilldown]);

  useEffect(() => {
    setView("summary");
  }, [drilldown?.run.runId, drilldown?.run.sessionId]);

  if (!drilldown) return null;
  const { run, events, evidenceState, evidenceError } = drilldown;
  const relatedSeed =
    seedRun &&
    seedObservation &&
    run.sessionId &&
    seedRun.phytomerId === run.sessionId &&
    seedObservation.phytomerId === run.sessionId &&
    (!seedObservation.handle || seedObservation.handle === seedRun.handle) &&
    seedObservation.sprouts?.some((sprout) => sprout.runId === run.runId)
      ? seedRun
      : undefined;
  const relatedObservation = relatedSeed ? seedObservation : undefined;
  const filesModified = filesModifiedFromEvents(events);
  const tools = toolActivityFromEvents(events);
  const toolCount = toolInvocationCount(run);
  const terrarium = terrariumProviderFact(run.terrariumProvider);
  const activeLabel =
    activeSeedRun?.goal?.trim() || activeSession?.preferences?.substrate || activeSessionId || "No active Phytomer";

  return (
    <section className="run-review glass" role="dialog" aria-label="Engineering output review" data-testid="engineering-review">
      <div className="drawer-head">
        <div className="drawer-title">
          <span className={`status-chip ${run.status}`}>{run.status}</span>
          <h2 title={run.runId}>{run.transcript || run.runId}</h2>
        </div>
        <button className="btn-ghost" onClick={closeDrilldown} aria-label="Close review">
          Close review
        </button>
      </div>

      <div className="drawer-body">
        <div className="review-context" data-testid="review-active-context">
          <div className="review-context-copy">
            <strong>Active Workbench · {activeLabel}</strong>
            <span>{activeSessionId || "No Phytomer selected"}</span>
            <p>Historical review does not change the active Phytomer or execution context.</p>
          </div>
          <button
            type="button"
            className="btn-quiet"
            onClick={closeDrilldown}
            aria-label="Return to Workbench and Garden"
          >
            Return to Workbench
          </button>
        </div>

        <div
          className={`run-evidence-state ${evidenceState}`}
          data-testid="run-evidence"
          data-evidence-state={evidenceState}
          role={evidenceState === "error" ? "alert" : "status"}
          aria-live="polite"
        >
          {evidenceState === "loading"
            ? "Loading persisted observation evidence..."
            : evidenceState === "error"
              ? evidenceError || "Persisted observation evidence could not be loaded."
              : "Persisted observation evidence loaded."}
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
            <div className="drawer-section">
              <h3>Recorded task</h3>
              <p className="observation-lead">{observationLead(run)}</p>
              <div className="fact-grid">
                <div className="fact">
                  <div className="k">Execution outcome</div>
                  <div className="v">{run.outcome || "Not recorded"}</div>
                </div>
                <div className="fact">
                  <div className="k">Provider</div>
                  <div className="v">{resolvedProvider(run) || "Not recorded"}</div>
                </div>
                <div className="fact">
                  <div className="k">Provider request</div>
                  <div className="v">{providerRequestLabel(run)}</div>
                </div>
                <div className="fact">
                  <div className="k">Recorded tool invocations</div>
                  <div className="v">{toolCount}</div>
                </div>
                <div className="fact">
                  <div className="k">Terrarium provider</div>
                  <div className="v" data-testid="run-terrarium-provider" title={terrarium.note || terrarium.label}>{terrarium.label}</div>
                </div>
                <div className="fact">
                  <div className="k">Duration</div>
                  <div className="v">{durationOf(run.startedAt, run.finishedAt)}</div>
                </div>
                <div className="fact">
                  <div className="k">Started</div>
                  <div className="v">{fmt(run.startedAt)}</div>
                </div>
              </div>
              {tools.length > 0 ? (
                <p>{tools.length} tool activity row{tools.length === 1 ? "" : "s"} recorded in related events.</p>
              ) : null}
            </div>

            {relatedSeed ? (
              <FruitResult run={relatedSeed} observation={relatedObservation} showCapturedContent={false} onOpenFruit={onOpenFruit} />
            ) : (
              <p className="engineering-empty" data-testid="seed-result-unavailable">
                No exact Seed result is attached to this Sprout. Git provenance and Seed-level verification are not inferred.
              </p>
            )}

            <details className="run-observation" data-testid="run-observation">
              <summary>Captured Sprout observations and diagnostics</summary>
              <div className="drawer-section">
                <p>{observationLead(run)}</p>
                <div className="fact-grid">
                  <div className="fact">
                    <div className="k">Execution outcome</div>
                    <div className="v">{run.outcome || "Not recorded"}</div>
                  </div>
                  <div className="fact">
                    <div className="k">Provider request</div>
                    <div className="v">{providerRequestLabel(run)}</div>
                  </div>
                  {run.failureCategory ? (
                    <div className="fact">
                      <div className="k">Failure category</div>
                      <div className="v">{failureCategoryLabel(run.failureCategory)}</div>
                    </div>
                  ) : null}
                  {run.failureStage ? (
                    <div className="fact">
                      <div className="k">Failure stage</div>
                      <div className="v">{run.failureStage}</div>
                    </div>
                  ) : null}
                  {run.diagnosticCode ? (
                    <div className="fact">
                      <div className="k">Diagnostic code</div>
                      <div className="v">{run.diagnosticCode}</div>
                    </div>
                  ) : null}
                </div>
                {run.providerDiagnostic ? (
                  <pre className="log-block diagnostic">{JSON.stringify(run.providerDiagnostic, null, 2)}</pre>
                ) : null}
                {diagnosticLine(run) ? <p>{diagnosticLine(run)}</p> : null}
                {filesModified === undefined ? (
                  <p className="engineering-empty">Changed-file paths were not captured for this Sprout.</p>
                ) : filesModified.length === 0 ? (
                  <p className="engineering-empty">Captured event evidence reports no changed files.</p>
                ) : (
                  <ul className="tool-list">
                    {filesModified.map((file) => <li className="tool-row" key={file}>{file}</li>)}
                  </ul>
                )}
              </div>
            </details>

            <details className="run-tool-activity" data-testid="run-tool-activity">
              <summary>Captured tool activity ({tools.length})</summary>
              {evidenceState === "loading" ? (
                <p className="engineering-empty">Tool activity evidence is loading.</p>
              ) : evidenceState === "error" ? (
                <p className="engineering-empty">Tool activity evidence is unavailable.</p>
              ) : tools.length === 0 ? (
                <p className="engineering-empty">No tool activity was captured for this Sprout.</p>
              ) : (
                <ul className="tool-list">
                  {tools.map((tool, index) => (
                    <li className="tool-row" key={tool.name + ":" + index}>
                      <span className="tool-name">{tool.name}</span>
                      <span>{tool.status}</span>
                    </li>
                  ))}
                </ul>
              )}
            </details>

            <details className="run-telemetry" data-testid="run-telemetry">
              <summary>Raw telemetry and output (secondary)</summary>
              {run.error ? (
                <div>
                  <h4>Raw error (secondary)</h4>
                  <pre className="log-block scorched">{run.error}</pre>
                </div>
              ) : null}
              {run.output !== undefined ? (
                <pre className="log-block">{run.output || "Captured Sprout output is empty."}</pre>
              ) : null}
              {run.usage ? (
                <pre className="log-block">{JSON.stringify(run.usage, null, 2)}</pre>
              ) : null}
            </details>
          </div>
        ) : null}

        {view === "changes" ? (
          <div className="engineering-panel" data-testid="engineering-panel-changes" aria-label="Changes">
            <section className="drawer-section">
              <h3>Captured changed files</h3>
              {filesModified === undefined ? (
                <p className="engineering-empty">
                  {evidenceState === "loading"
                    ? "Changed-file evidence is loading."
                    : evidenceState === "error"
                      ? "Changed-file evidence is unavailable because persisted events could not be read."
                      : "No changed-file paths were captured for this Sprout."}
                </p>
              ) : filesModified.length === 0 ? (
                <p className="engineering-empty">Captured event evidence reports no changed files.</p>
              ) : (
                <ul className="tool-list" data-testid="changed-file-paths">
                  {filesModified.map((path) => (
                    <li className="tool-row" data-testid="changed-file" key={path}>
                      <span className="tool-name">{path}</span>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section className="drawer-section">
              <h3>Captured unified diff</h3>
              {relatedSeed?.diff !== undefined ? (
                <pre className="log-block engineering-diff" data-testid="captured-diff">
                  {relatedSeed.diff || "Captured diff is empty."}
                </pre>
              ) : (
                <p className="engineering-empty">No unified diff was captured for the exact Seed result associated with this Sprout.</p>
              )}
            </section>
          </div>
        ) : null}

        {view === "logs" ? (
          <div className="engineering-panel" data-testid="engineering-panel-logs" aria-label="Logs">
            <section className="drawer-section">
              <h3>{relatedSeed?.logs !== undefined ? "Captured Seed logs" : "Captured Sprout output"}</h3>
              {relatedSeed?.logs !== undefined ? (
                <pre className="log-block" data-testid="captured-logs">
                  {relatedSeed.logs || "Captured Seed logs are empty."}
                </pre>
              ) : run.output !== undefined ? (
                <pre className="log-block" data-testid="captured-logs">
                  {run.output || "Captured Sprout output is empty."}
                </pre>
              ) : (
                <p className="engineering-empty" data-testid="logs-unavailable">
                  No log or output evidence was captured for this run.
                </p>
              )}
            </section>
          </div>
        ) : null}

        {view === "events" ? (
          <div className="engineering-panel" data-testid="engineering-panel-events" aria-label="Events">
            <section className="drawer-section">
              <h3>Correlated persisted events</h3>
              {evidenceState === "loading" ? (
                <p className="engineering-empty">Persisted event evidence is loading.</p>
              ) : evidenceState === "error" ? (
                <p className="engineering-empty" role="alert">Persisted event evidence is unavailable.</p>
              ) : events.length === 0 ? (
                <p className="engineering-empty">No persisted events share this run's captured step identity.</p>
              ) : (
                <div className="engineering-event-list" data-testid="captured-events">
                  {events.map((event) => (
                    <details className="event-row" key={event.id}>
                      <summary>
                        <span className="e-type">{event.type}</span>
                        <span className="e-data">{fmt(event.createdAt)}</span>
                      </summary>
                      <pre className="log-block">{event.data ? JSON.stringify(event.data, null, 2) : "No event details were recorded."}</pre>
                    </details>
                  ))}
                </div>
              )}
            </section>
          </div>
        ) : null}

        {view === "verification" ? (
          <div className="engineering-panel" data-testid="engineering-panel-verification" aria-label="Verification">
            {relatedSeed ? (
              <section className="drawer-section">
                <h3>Recorded Seed verification</h3>
                <div className="fact-grid">
                  <div className="fact">
                    <div className="k">Verification outcome</div>
                    <div className="v">{relatedObservation?.verificationOutcome || relatedSeed.verificationOutcome || "Not recorded"}</div>
                  </div>
                  <div className="fact">
                    <div className="k">Execution outcome</div>
                    <div className="v">{relatedObservation?.executionOutcome || relatedSeed.executionOutcome || "Not recorded"}</div>
                  </div>
                </div>
                {relatedSeed.verificationDiagnostics === undefined ? (
                  <p className="engineering-empty">Per-iteration verification diagnostics were not captured.</p>
                ) : relatedSeed.verificationDiagnostics.length === 0 ? (
                  <p className="engineering-empty">No per-iteration verification diagnostics were recorded.</p>
                ) : (
                  <ul className="verification-list" data-testid="verification-diagnostics">
                    {relatedSeed.verificationDiagnostics.map((item) => (
                      <li key={`${item.iteration}-${item.outcome}`}>
                        Iteration {item.iteration}: {item.outcome}
                        {item.timedOut ? ", timed out" : ""}
                        {typeof item.exitCode === "number" ? `, exit ${item.exitCode}` : ""}
                        {item.message ? `. ${item.message}` : ""}
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            ) : (
              <p className="engineering-empty" data-testid="verification-unavailable">
                Seed verification evidence is unavailable for this Sprout. Execution observations are shown separately and are not treated as verification.
              </p>
            )}
            <section className="drawer-section">
              <h3>Sprout execution observations</h3>
              <div className="fact-grid">
                <div className="fact">
                  <div className="k">Recorded outcome</div>
                  <div className="v">{run.outcome || "Not recorded"}</div>
                </div>
                {run.failureCategory ? (
                  <div className="fact">
                    <div className="k">Failure category</div>
                    <div className="v">{failureCategoryLabel(run.failureCategory)}</div>
                  </div>
                ) : null}
                {run.failureStage ? (
                  <div className="fact">
                    <div className="k">Failure stage</div>
                    <div className="v">{run.failureStage}</div>
                  </div>
                ) : null}
                {run.diagnosticCode ? (
                  <div className="fact">
                    <div className="k">Diagnostic code</div>
                    <div className="v">{run.diagnosticCode}</div>
                  </div>
                ) : null}
              </div>
              {diagnosticLine(run) ? <pre className="log-block diagnostic">{diagnosticLine(run)}</pre> : null}
              {run.error ? <pre className="log-block scorched">{run.error}</pre> : null}
            </section>
          </div>
        ) : null}
      </div>
    </section>
  );
}
