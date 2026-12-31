import { useStem } from "../state/store";
import type { SproutRun } from "../lib/types";
import { ContextHelpButton, ContextualHelpPanel, type DocumentationTarget } from "./DocumentationLibrary";

type HomeDestination = "work" | "fruit" | "workspaces";

function relativeTime(iso: string): string {
  const parsed = Date.parse(iso);
  if (!Number.isFinite(parsed)) return "";
  const minutes = Math.max(0, Math.floor((Date.now() - parsed) / 60_000));
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}

function workLabel(goal: string | undefined, runs: SproutRun[]): string {
  const durableGoal = goal?.trim();
  if (durableGoal) return durableGoal;
  const transcript = [...runs]
    .sort((left, right) => Date.parse(right.startedAt) - Date.parse(left.startedAt))
    .map((run) => run.transcript?.trim() ?? "")
    .find((value) => value.length > 0);
  return transcript || "Phytomer";
}

function sourceState(
  lifecycleStatus: string,
  source: { state: string; reason?: string } | undefined,
  items: unknown[] | null | undefined,
  hasObservedInventory: boolean,
  lifecycleError: string | null,
): { label: string; detail?: string; available: boolean } {
  if (source?.state === "available" && items != null) {
    return {
      label: `${items.length} reported`,
      detail:
        lifecycleStatus === "error"
          ? "Previously observed; refresh failed, so this evidence is stale."
          : lifecycleStatus === "loading"
            ? "Previously observed; refresh in progress."
            : undefined,
      available: true,
    };
  }
  if (hasObservedInventory) {
    return {
      label: "Unavailable",
      detail: source?.reason || "The Stem did not report this evidence source.",
      available: false,
    };
  }
  if (lifecycleStatus === "loading") {
    return {
      label: "Loading",
      detail: "Awaiting the first lifecycle observation.",
      available: false,
    };
  }
  if (lifecycleStatus === "idle") {
    return {
      label: "Waiting",
      detail: "The first lifecycle observation has not started.",
      available: false,
    };
  }
  return {
    label: "Unavailable",
    detail: source?.reason || lifecycleError || "The Stem did not report this evidence source.",
    available: false,
  };
}

type ReleaseObservationStatus = {
  state: "waiting" | "loading" | "refreshing" | "unavailable" | "stale" | "observed";
  label: string;
};

function releaseObservationStatus(
  lifecycleStatus: string,
  release: { state: string } | undefined,
): ReleaseObservationStatus {
  if (lifecycleStatus === "error") {
    return release
      ? {
          state: "stale",
          label: "Previously observed release information is stale; the latest refresh failed.",
        }
      : {
          state: "unavailable",
          label: "Release information is unavailable; there is no previous observation.",
        };
  }
  if (lifecycleStatus === "loading") {
    return release
      ? {
          state: "refreshing",
          label: "Previously observed release information; refresh in progress.",
        }
      : { state: "loading", label: "Loading release information." };
  }
  if (lifecycleStatus === "idle") {
    return { state: "waiting", label: "Waiting for the first release observation." };
  }
  if (!release || release.state === "unavailable") {
    return { state: "unavailable", label: "Release information is unavailable." };
  }
  if (release.state === "stale") {
    return { state: "stale", label: "The Stem reports this release information as stale." };
  }
  return { state: "observed", label: "Release information observed." };
}

function eventLabel(timestamp?: string): string {
  if (!timestamp) return "";
  const parsed = Date.parse(timestamp);
  if (!Number.isFinite(parsed)) return "";
  return new Date(parsed).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function HomeDashboard({
  onNavigate,
  contextualHelpOpen,
  onContextHelp,
  onCloseContextHelp,
  onLearnMore,
}: {
  onNavigate: (page: HomeDestination) => void;
  contextualHelpOpen: boolean;
  onContextHelp: () => void;
  onCloseContextHelp: () => void;
  onLearnMore: (target: DocumentationTarget) => void;
}) {
  const wsStatus = useStem((state) => state.wsStatus);
  const hydration = useStem((state) => state.hydration);
  const hydrationError = useStem((state) => state.hydrationError);
  const sessions = useStem((state) => state.sessions);
  const activeSessionId = useStem((state) => state.activeSessionId);
  const runsBySession = useStem((state) => state.runsBySession);
  const seedRunByPhytomer = useStem((state) => state.seedRunByPhytomer);
  const ticker = useStem((state) => state.ticker);
  const lifecycleInventory = useStem((state) => state.lifecycleInventory);
  const lifecycleStatus = useStem((state) => state.lifecycleStatus);
  const lifecycleError = useStem((state) => state.lifecycleError);

  const fruitSource = lifecycleInventory?.sources.find((item) => item.source === "fruit");
  const runWorkspaceSource = lifecycleInventory?.sources.find(
    (item) => item.source === "run-workspace",
  );
  const delegatedWorkspaceSource = lifecycleInventory?.sources.find(
    (item) => item.source === "delegated-workspace",
  );
  const fruitAvailability =
    fruitSource?.state === "available" && lifecycleInventory?.fruit != null;
  const runWorkspaces = sourceState(
    lifecycleStatus,
    runWorkspaceSource,
    lifecycleInventory?.runWorkspaces,
    lifecycleInventory !== null,
    lifecycleError,
  );
  const delegatedWorkspaces = sourceState(
    lifecycleStatus,
    delegatedWorkspaceSource,
    lifecycleInventory?.delegatedWorkspaces,
    lifecycleInventory !== null,
    lifecycleError,
  );
  const fruitObservation = sourceState(
    lifecycleStatus,
    fruitSource,
    lifecycleInventory?.fruit,
    lifecycleInventory !== null,
    lifecycleError,
  );

  const recentSessions = [...sessions]
    .sort((left, right) => Date.parse(right.lastActiveAt) - Date.parse(left.lastActiveAt))
    .slice(0, 3);
  const recentEvents = ticker.slice(-4).reverse();
  const release = lifecycleInventory?.release;
  const releaseStatus = releaseObservationStatus(lifecycleStatus, release);

  return (
    <section className="home-dashboard" aria-labelledby="home-title">
      <header className="dashboard-welcome">
        <div>
          <p className="page-eyebrow">OpenTendril · operational overview</p>
          <div className="page-title-row">
            <h1 id="home-title">Canopy</h1>
            <ContextHelpButton topic="Canopy" onClick={onContextHelp} />
          </div>
          <p className="dashboard-lede">
            A current view of the Stem, observed work, reviewable Fruit, and retained workspaces.
          </p>
        </div>
        <div className="dashboard-connection" data-testid="home-connection">
          <span className={`conn-dot ${wsStatus}`} aria-hidden="true" />
          <div>
            <strong>{wsStatus === "open" ? "Stem connected" : "Stem connection"}</strong>
            <span>
              {wsStatus === "open"
                ? "Live feed ready"
                : wsStatus === "connecting"
                  ? "Connecting to the EventBus"
                  : "EventBus reconnecting"}
            </span>
          </div>
          <p className="dashboard-observation">
            {hydration === "ready"
              ? "Work history observed"
              : hydration === "hydrating"
                ? "Reading work history…"
                : hydration === "error"
                  ? "Work history unavailable"
                  : "Waiting for first observation"}
          </p>
        </div>
      </header>
      {contextualHelpOpen ? (
        <ContextualHelpPanel
          topicId="canopy"
          onLearnMore={onLearnMore}
          onClose={onCloseContextHelp}
        />
      ) : null}

      {hydration === "error" && hydrationError ? (
        <p className="dashboard-status dashboard-status-error" role="alert">
          Work observation failed: {hydrationError}
        </p>
      ) : null}
      {lifecycleStatus === "error" ? (
        <p className="dashboard-status dashboard-status-error" role="alert">
          {lifecycleInventory
            ? "Lifecycle evidence is stale; the last observed information remains available."
            : "Lifecycle evidence is unavailable."}
          {lifecycleError ? ` ${lifecycleError}` : ""}
        </p>
      ) : null}

      <div className="dashboard-grid">
        <section className="dashboard-card dashboard-work-card" aria-labelledby="home-work-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Observe</p>
              <h2 id="home-work-title">Current and recent work</h2>
            </div>
            <button type="button" className="btn" onClick={() => onNavigate("work")}>
              Open Cultivation
            </button>
          </div>
          {recentSessions.length === 0 ? (
            <p className="dashboard-empty" role="status">
              {hydration === "ready"
                ? "No work has been observed yet."
                : "Work is not available until the Stem observation completes."}
            </p>
          ) : (
            <ul className="dashboard-work-list">
              {recentSessions.map((session) => {
                const runs = runsBySession[session.sessionId] ?? [];
                const label = workLabel(
                  seedRunByPhytomer[session.sessionId]?.goal,
                  runs,
                );
                const active = session.sessionId === activeSessionId;
                return (
                  <li key={session.sessionId}>
                    <button type="button" onClick={() => onNavigate("work")}>
                      <span className="dashboard-work-label" title={label}>
                        {label}
                      </span>
                      <span className="dashboard-work-meta">
                        {active ? "Active Phytomer" : session.origin}
                        {relativeTime(session.lastActiveAt)
                          ? ` · ${relativeTime(session.lastActiveAt)}`
                          : ""}
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </section>

        <section className="dashboard-card" aria-labelledby="home-fruit-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Review</p>
              <h2 id="home-fruit-title">Fruit review pressure</h2>
            </div>
          </div>
          {fruitAvailability && lifecycleInventory?.fruitCounts ? (
            <div className="dashboard-pressure">
              <strong>{lifecycleInventory.fruitCounts.outstanding}</strong>
              <span>outstanding</span>
              <strong>{lifecycleInventory.fruitCounts.unknown}</strong>
              <span>unknown</span>
            </div>
          ) : (
            <p className="dashboard-empty" role="status" data-testid="home-fruit-observation">
              {fruitAvailability
                ? "Review pressure was not reported by the Stem."
                : `${fruitObservation.label}${
                    fruitObservation.detail ? ` · ${fruitObservation.detail}` : ""
                  }`}
            </p>
          )}
          {fruitAvailability && lifecycleInventory?.fruitCounts ? (
            <p className="dashboard-detail">
              {lifecycleInventory.fruitCounts.total} total claims reported
              {lifecycleStatus === "error"
                ? " · stale observation"
                : lifecycleStatus === "loading"
                  ? " · previously observed; refresh in progress"
                  : ""}
            </p>
          ) : null}
          <button type="button" className="btn-quiet" onClick={() => onNavigate("fruit")}>
            Review Fruit
          </button>
        </section>

        <section className="dashboard-card" aria-labelledby="home-workspaces-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Retained state</p>
              <h2 id="home-workspaces-title">Workspaces</h2>
            </div>
            <button type="button" className="btn-quiet" onClick={() => onNavigate("workspaces")}>
              View Plots
            </button>
          </div>
          <dl className="dashboard-source-list">
            <div>
              <dt>RunWorkspaces</dt>
              <dd data-testid="home-run-workspace-count">{runWorkspaces.label}</dd>
              {runWorkspaces.detail ? <small>{runWorkspaces.detail}</small> : null}
            </div>
            <div>
              <dt>Delegated workspaces</dt>
              <dd data-testid="home-delegated-workspace-count">
                {delegatedWorkspaces.label}
              </dd>
              {delegatedWorkspaces.detail ? <small>{delegatedWorkspaces.detail}</small> : null}
            </div>
          </dl>
        </section>

        <section className="dashboard-card" aria-labelledby="home-events-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">EventBus</p>
              <h2 id="home-events-title">Recent events</h2>
            </div>
          </div>
          {recentEvents.length === 0 ? (
            <p className="dashboard-empty" role="status">
              {wsStatus === "open"
                ? "No recent events have arrived in this connection."
                : "Recent events are unavailable while the EventBus reconnects."}
            </p>
          ) : (
            <ul className="dashboard-events">
              {recentEvents.map((event, index) => (
                <li key={`${event.type}-${event.timestamp ?? index}-${index}`}>
                  <time>{eventLabel(event.timestamp)}</time>
                  <span>{event.type}</span>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="dashboard-card" aria-labelledby="home-release-title" data-testid="release-availability">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Availability</p>
              <h2 id="home-release-title">Release</h2>
            </div>
          </div>
          {release ? (
            <dl className="dashboard-release">
              <div>
                <dt>Installed</dt>
                <dd>{release.installedVersion || "Unreported"}</dd>
              </div>
              <div>
                <dt>Latest stable</dt>
                <dd>
                  {release.availableVersion ||
                    (release.state === "unavailable" ? "Unavailable" : "Not reported")}
                </dd>
              </div>
              <div>
                <dt>Discovery</dt>
                <dd>{release.state}</dd>
              </div>
            </dl>
          ) : null}
          <p
            className="dashboard-empty"
            role="status"
            data-testid="home-release-observation"
            data-state={releaseStatus.state}
          >
            {releaseStatus.label}
          </p>
        </section>
      </div>
    </section>
  );
}
