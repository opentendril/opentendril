import { useStem } from "../state/store";
import type { Session, SproutRun } from "../lib/types";

function relativeTime(iso: string): string {
  const delta = Date.now() - Date.parse(iso);
  if (!Number.isFinite(delta)) return "";
  const mins = Math.floor(delta / 60_000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}

function shortId(session: Session): string {
  return session.sessionId.replace(/^tendril-/, "");
}

function primaryLabel(goal: string | undefined, runs: SproutRun[]): string {
  const durableGoal = goal?.trim();
  if (durableGoal) return durableGoal;
  const transcript = [...runs]
    .sort((left, right) => {
      const leftTime = Date.parse(left.startedAt);
      const rightTime = Date.parse(right.startedAt);
      const safeLeft = Number.isFinite(leftTime) ? leftTime : Number.NEGATIVE_INFINITY;
      const safeRight = Number.isFinite(rightTime) ? rightTime : Number.NEGATIVE_INFINITY;
      if (safeLeft !== safeRight) return safeRight - safeLeft;
      return right.runId.localeCompare(left.runId);
    })
    .map((run) => run.transcript?.trim() ?? "")
    .find((text) => text.length > 0);
  return transcript || "Phytomer";
}

export function SessionRail() {
  const sessions = useStem((s) => s.sessions);
  const activeSessionId = useStem((s) => s.activeSessionId);
  const runsBySession = useStem((s) => s.runsBySession);
  const seedRunByPhytomer = useStem((s) => s.seedRunByPhytomer);
  const selectedRunId = useStem((s) => s.drilldown?.run.runId);
  const selectedRunSessionId = useStem((s) => s.drilldown?.run.sessionId);
  const seedReviewPhytomerId = useStem((s) => s.seedReviewPhytomerId);
  const seedReviewStatusByPhytomer = useStem((s) => s.seedReviewStatusByPhytomer);
  const selectSession = useStem((s) => s.selectSession);
  const openSeedReview = useStem((s) => s.openSeedReview);
  const openDrilldown = useStem((s) => s.openDrilldown);

  return (
    <aside className="rail glass">
      <div className="rail-head">
        <h2 className="panel-title">Phytomers</h2>
      </div>

      <div className="rail-list">
        {sessions.length === 0 ? (
          <p className="rail-empty">
            No work observed yet. Start new work in the Workbench, or activity
            from CLI, MCP, and REST will appear here.
          </p>
        ) : (
          sessions.map((session) => {
            const runs = runsBySession[session.sessionId] ?? [];
            const label = primaryLabel(seedRunByPhytomer[session.sessionId]?.goal, runs);
            return (
            <div
              key={session.sessionId}
              className="session-group"
              role="group"
              aria-label={`Phytomer ${shortId(session)}`}
            >
              <button
                className={`session-card ${session.sessionId === activeSessionId ? "active" : ""}`}
                onClick={() => selectSession(session.sessionId)}
              >
                <span className="phytomer-label" data-testid="phytomer-label" title={label}>
                  {label}
                </span>
                <span className="sid" title={session.sessionId}>
                  {shortId(session)}
                </span>
                <span className="meta">
                  <span className="origin-chip">{session.origin}</span>
                  <span>{relativeTime(session.lastActiveAt)}</span>
                </span>
                <span
                  className={`substrate-chip ${session.preferences?.substrate ? "set" : "unset"}`}
                  title={
                    session.preferences?.substrate
                      ? `Substrate ${session.preferences.substrate}`
                      : "No Substrate bound"
                  }
                >
                  {session.preferences?.substrate || "no substrate"}
                </span>
              </button>
              {(runsBySession[session.sessionId] ?? []).length > 0 ? (
                <div className="session-runs" aria-label={`Sprout runs for ${shortId(session)}`}>
                  {(runsBySession[session.sessionId] ?? []).map((run) => {
                    const target = {
                      ...run,
                      sessionId: run.sessionId ?? session.sessionId,
                    };
                    return (
                      <button
                        className={`session-run-row${selectedRunId === run.runId && selectedRunSessionId === session.sessionId ? " active" : ""}`}
                        key={run.runId}
                        aria-label={`Open Sprout run ${run.transcript || run.runId} in Phytomer ${shortId(session)}`}
                        onClick={() => openDrilldown(target)}
                      >
                        <span className={`session-run-dot ${run.status}`} />
                        <span className="session-run-task" title={run.transcript}>
                          {run.transcript || run.runId}
                        </span>
                        <span className="session-run-status">{run.status}</span>
                      </button>
                    );
                  })}
                </div>
              ) : null}
              {runs.length > 0 || seedRunByPhytomer[session.sessionId] ? (
                <button
                  type="button"
                  className="btn-quiet seed-review-entry"
                  data-testid="review-seed-output"
                  aria-label={`Review Seed output for Phytomer ${shortId(session)}`}
                  aria-pressed={seedReviewPhytomerId === session.sessionId}
                  disabled={seedReviewStatusByPhytomer[session.sessionId]?.phase === "loading"}
                  onClick={() => openSeedReview(session.sessionId)}
                >
                  {seedReviewStatusByPhytomer[session.sessionId]?.phase === "loading"
                    ? "Reading Seed evidence…"
                    : "Review Seed output"}
                </button>
              ) : null}
            </div>
            );
          })
        )}
      </div>
    </aside>
  );
}
