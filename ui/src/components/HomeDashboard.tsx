import type {
  FruitInventoryItem,
  LifecycleDelegatedWorkspace,
  LifecycleRunWorkspace,
  SproutRun,
} from "../lib/types";
import { useStem, type WorkspaceTarget } from "../state/store";
import { ContextHelpButton, ContextualHelpPanel, type DocumentationTarget } from "./DocumentationLibrary";

type HomeDestination = "work" | "fruit" | "workspaces";

function timestampValue(value?: string): number | null {
  if (!value) return null;
  const parsed = Date.parse(value);
  if (!Number.isFinite(parsed) || new Date(parsed).getUTCFullYear() <= 1) return null;
  return parsed;
}

export function formatDashboardTimestamp(value?: string): string {
  if (!value) return "Not recorded";
  const parsed = Date.parse(value);
  if (!Number.isFinite(parsed)) return "Invalid timestamp";
  if (new Date(parsed).getUTCFullYear() <= 1) return "Not recorded";
  return new Date(parsed).toLocaleString([], {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function fruitReviewLabel(state: string): string {
  switch (state.toLowerCase()) {
    case "outstanding":
    case "unreviewed":
    case "open":
      return "Awaiting Git review";
    case "unknown":
      return "Git state not verified";
    case "closed-unmerged":
      return "Closed without merge";
    case "merged":
    case "closed-merged":
      return "Merged";
    default:
      return state ? state.replaceAll("-", " ") : "Review state not reported";
  }
}

function fruitSummary(item: FruitInventoryItem): string {
  const identity = [item.repository, item.branch].filter(Boolean).join(" · ");
  return identity || item.fruitId || "Reviewable output";
}

export function formatDelegatedFruitState(state: string): string {
  switch (state.toLowerCase()) {
    case "unknown":
    case "unverified":
    case "unavailable":
    case "not-reported":
      return "Git state not verified";
    case "open":
      return "Open Git review";
    case "closed-unmerged":
      return "Closed without merge";
    case "merged":
      return "Merged";
    case "none":
    case "no-fruit":
      return "No Fruit reported";
    default:
      return "Fruit state reported";
  }
}

function releaseStateLabel(state: string): string {
  switch (state.toLowerCase()) {
    case "available":
    case "current":
    case "stable":
      return "Current release information available";
    case "update-available":
      return "A newer release is available";
    case "stale":
      return "Last known; refresh needed";
    case "unavailable":
      return "Release check unavailable";
    case "checking":
    case "loading":
      return "Checking release information";
    default:
      return "Release check not reported";
  }
}

function runWorkspaceTarget(item: LifecycleRunWorkspace): WorkspaceTarget | null {
  return item.allocationRunId
    ? { kind: "run-workspace", allocationRunId: item.allocationRunId }
    : null;
}

function delegatedWorkspaceTarget(item: LifecycleDelegatedWorkspace): WorkspaceTarget {
  return { kind: "delegated-workspace", pollen: item.pollen, substrate: item.substrate };
}

function relativeTime(iso: string): string {
  const parsed = timestampValue(iso);
  if (parsed === null) return "";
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
    .sort(
      (left, right) =>
        (timestampValue(right.startedAt) ?? 0) - (timestampValue(left.startedAt) ?? 0),
    )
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
  onOpenSession,
  onOpenFruit,
  onOpenWorkspace,
}: {
  onNavigate: (page: HomeDestination) => void;
  onOpenSession: (sessionId: string) => void;
  onOpenFruit: (fruitId: string) => void;
  onOpenWorkspace: (target: WorkspaceTarget) => void;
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
  const fruitItems = fruitAvailability ? lifecycleInventory?.fruit ?? [] : [];
  const runWorkspaceItems =
    runWorkspaceSource?.state === "available" ? lifecycleInventory?.runWorkspaces ?? [] : [];
  const delegatedWorkspaceItems =
    delegatedWorkspaceSource?.state === "available"
      ? lifecycleInventory?.delegatedWorkspaces ?? []
      : [];

  const recentSessions = [...sessions]
    .sort(
      (left, right) =>
        (timestampValue(right.lastActiveAt) ?? 0) - (timestampValue(left.lastActiveAt) ?? 0),
    )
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
                const seed = seedRunByPhytomer[session.sessionId];
                const hasCapturedOutput = Boolean(seed?.handle || runs.length > 0);
                const timestamp = formatDashboardTimestamp(session.lastActiveAt);
                const row = (
                  <>
                    <span className="dashboard-work-label" title={label}>
                      {label}
                    </span>
                    <span className="dashboard-work-meta">
                      {active ? "Active Workbench" : session.origin}
                      {relativeTime(session.lastActiveAt)
                        ? ` · ${relativeTime(session.lastActiveAt)}`
                        : ""}
                      <time dateTime={session.lastActiveAt} title={timestamp}>
                        {timestamp}
                      </time>
                    </span>
                  </>
                );
                return (
                  <li key={session.sessionId} data-session-id={session.sessionId}>
                    {active ? (
                      <button
                        type="button"
                        onClick={() => onOpenSession(session.sessionId)}
                        aria-label={`Open active Workbench for Phytomer ${session.sessionId}`}
                      >
                        {row}
                      </button>
                    ) : hasCapturedOutput ? (
                      <button
                        type="button"
                        onClick={() => onOpenSession(session.sessionId)}
                        aria-label={`Review captured work in Phytomer ${session.sessionId}`}
                      >
                        {row}
                      </button>
                    ) : (
                      <div
                        role="group"
                        className="dashboard-work-row"
                        aria-label={`No captured review for Phytomer ${session.sessionId}`}
                      >
                        {row}
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </section>

        <section className="dashboard-card" aria-labelledby="home-fruit-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Reviewable output</p>
              <h2 id="home-fruit-title">Fruit</h2>
            </div>
            <button type="button" className="btn-quiet" onClick={() => onNavigate("fruit")}>
              Open all Fruit
            </button>
          </div>
          {fruitAvailability && lifecycleInventory?.fruitCounts ? (
            <dl className="dashboard-pressure" aria-label="Git review state">
              <div>
                <dt>Awaiting Git review</dt>
                <dd>{lifecycleInventory.fruitCounts.outstanding}</dd>
              </div>
              <div>
                <dt>Git state not verified</dt>
                <dd>{lifecycleInventory.fruitCounts.unknown}</dd>
              </div>
              <div>
                <dt>Closed without merge</dt>
                <dd>{lifecycleInventory.fruitCounts.closedUnmerged}</dd>
              </div>
            </dl>
          ) : (
            <p className="dashboard-empty" role="status" data-testid="home-fruit-observation">
              {fruitAvailability
                ? "Git review state was not reported by the Stem."
                : `${fruitObservation.label}${fruitObservation.detail ? ` · ${fruitObservation.detail}` : ""}`}
            </p>
          )}
          {fruitItems.length > 0 ? (
            <ul className="dashboard-record-list" aria-label="Recent reviewable output">
              {fruitItems.slice(0, 3).map((item) => (
                <li
                  key={item.fruitId ?? `${item.repository}-${item.branch}-${item.commit}`}
                  data-testid="dashboard-fruit-record"
                  data-fruit-id={item.fruitId}
                >
                  {item.fruitId ? (
                    <button type="button" onClick={() => onOpenFruit(item.fruitId!)}>
                      <span className="dashboard-record-label" title={fruitSummary(item)}>
                        {fruitSummary(item)}
                      </span>
                      <span className="dashboard-record-meta">
                        {fruitReviewLabel(item.reviewState)}
                        {item.createdAt ? (
                          <time dateTime={item.createdAt}>{formatDashboardTimestamp(item.createdAt)}</time>
                        ) : null}
                      </span>
                    </button>
                  ) : (
                    <div className="dashboard-record-row">
                      <span className="dashboard-record-label">{fruitSummary(item)}</span>
                      <span className="dashboard-record-meta">{fruitReviewLabel(item.reviewState)}</span>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          ) : fruitAvailability ? (
            <p className="dashboard-empty">No reviewable output was reported.</p>
          ) : null}
          {fruitAvailability && lifecycleInventory?.fruitCounts ? (
            <p className="dashboard-detail">
              {lifecycleInventory.fruitCounts.total} output records reported
              {lifecycleStatus === "error"
                ? " · last observation is stale"
                : lifecycleStatus === "loading"
                  ? " · refresh in progress; showing the last observation"
                  : " · latest lifecycle observation"}
            </p>
          ) : null}
        </section>

        <section className="dashboard-card" aria-labelledby="home-workspaces-title">
          <div className="dashboard-card-heading">
            <div>
              <p className="page-eyebrow">Retained work</p>
              <h2 id="home-workspaces-title">Plots</h2>
            </div>
            <button type="button" className="btn-quiet" onClick={() => onNavigate("workspaces")}>
              Open all Plots
            </button>
          </div>
          <dl className="dashboard-source-list">
            <div>
              <dt>Execution workspaces</dt>
              <dd data-testid="home-run-workspace-count">{runWorkspaces.label}</dd>
              {runWorkspaces.detail ? <small>{runWorkspaces.detail}</small> : null}
            </div>
            <div>
              <dt>Delegated workspaces</dt>
              <dd data-testid="home-delegated-workspace-count">{delegatedWorkspaces.label}</dd>
              {delegatedWorkspaces.detail ? <small>{delegatedWorkspaces.detail}</small> : null}
            </div>
          </dl>
          {runWorkspaceItems.length + delegatedWorkspaceItems.length > 0 ? (
            <ul className="dashboard-record-list" aria-label="Recent retained workspaces">
              {runWorkspaceItems.slice(0, 2).map((item) => {
                const target = runWorkspaceTarget(item);
                return (
                  <li
                    key={item.allocationRunId ?? `${item.repository}-${item.branch}`}
                    data-testid="dashboard-workspace-record"
                    data-allocation-run-id={item.allocationRunId}
                  >
                    {target ? (
                      <button type="button" onClick={() => onOpenWorkspace(target)}>
                        <span className="dashboard-record-label" title={`${item.repository} · ${item.branch}`}>{item.repository} · {item.branch}</span>
                        <span className="dashboard-record-meta">{item.cleanKnown ? item.clean ? "No uncommitted changes reported" : "Uncommitted changes reported" : "Work state not verified"}<time dateTime={item.createdAt}>{formatDashboardTimestamp(item.createdAt)}</time></span>
                      </button>
                    ) : (
                      <div className="dashboard-record-row">
                        <span className="dashboard-record-label">{item.repository} · {item.branch}</span>
                        <span className="dashboard-record-meta">Work record unavailable</span>
                      </div>
                    )}
                  </li>
                );
              })}
              {delegatedWorkspaceItems.slice(0, 2).map((item) => (
                <li
                  key={`${item.pollen}-${item.substrate}`}
                  data-testid="dashboard-workspace-record"
                  data-pollen={item.pollen}
                  data-substrate={item.substrate}
                >
                  <button type="button" onClick={() => onOpenWorkspace(delegatedWorkspaceTarget(item))}>
                    <span
                      className="dashboard-record-label"
                      title={`${item.repository} · ${item.currentBranch ?? "branch not reported"}`}
                    >
                      {item.repository} · {item.currentBranch ?? "branch not reported"}
                    </span>
                    <span className="dashboard-record-meta">
                      {item.workspaceVerified ? "Workspace observed" : "Workspace not verified"} · {formatDelegatedFruitState(item.fruitState)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          ) : null}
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
                  <time dateTime={event.timestamp} title={formatDashboardTimestamp(event.timestamp)}>
                    {eventLabel(event.timestamp)}
                  </time>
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
                <dt>Check</dt>
                <dd>{releaseStateLabel(release.state)}</dd>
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
