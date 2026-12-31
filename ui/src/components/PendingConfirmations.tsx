import { useEffect, useRef, useState } from "react";
import { useStem, type WorkspaceTarget } from "../state/store";
import type { PendingConfirmation } from "../lib/types";

type ActivityDestination = "home" | "work" | "fruit" | "workspaces";
type ActivityPhase = "working" | "complete" | "error" | "unresolved" | "unavailable";

type ActivityEntry = {
  id: string;
  label: string;
  message: string;
  phase: ActivityPhase;
  destination?: ActivityDestination;
  fruitId?: string;
  workspaceTarget?: WorkspaceTarget;
  actionLabel?: string;
  testId?: string;
  detailTestId?: string;
  detailPhase?: string;
};

function absoluteExpiry(iso: string): string {
  const parsed = Date.parse(iso);
  if (!Number.isFinite(parsed)) return iso;
  return new Date(parsed).toLocaleString();
}

// Display only. A local clock reading never removes or resolves the row.
function relativeExpiry(iso: string): string | null {
  const parsed = Date.parse(iso);
  if (!Number.isFinite(parsed)) return null;
  const delta = parsed - Date.now();
  if (delta < 0) return "local clock is past this expiry";
  const minutes = Math.round(delta / 60_000);
  if (minutes < 1) return "under a minute left";
  if (minutes < 60) return minutes + "m left";
  const hours = Math.round(minutes / 60);
  if (hours < 48) return hours + "h left";
  return Math.round(hours / 24) + "d left";
}

function workspaceTargetLabel(target: WorkspaceTarget): string {
  if (target.kind === "run-workspace") return `RunWorkspace ${target.allocationRunId}`;
  return `Delegated workspace · Pollen ${target.pollen} · Substrate ${target.substrate}`;
}

function elapsedLabel(startedAt: number, now: number): string {
  const seconds = Math.max(0, Math.floor((now - startedAt) / 1000));
  if (seconds < 60) return seconds + "s";
  return Math.floor(seconds / 60) + "m " + (seconds % 60) + "s";
}

function PendingRow({ item }: { item: PendingConfirmation }) {
  const action = useStem((s) => s.pendingAction);
  const resolve = useStem((s) => s.resolvePendingConfirmation);
  const busy = action !== null;
  const approving = action?.id === item.id && action.kind === "approve";
  const denying = action?.id === item.id && action.kind === "deny";
  const relative = relativeExpiry(item.expiresAt);

  return (
    <article className="pending-card" data-testid="pending-confirmation">
      <dl className="pending-facts">
        <dt>Pollen</dt>
        <dd data-testid="pending-pollen">{item.pollen}</dd>
        <dt>Operation</dt>
        <dd data-testid="pending-operation">{item.operationClass}</dd>
        <dt>Substrate</dt>
        <dd data-testid="pending-substrate">{item.substrate}</dd>
        <dt>Impact</dt>
        <dd data-testid="pending-impact">{item.impact}</dd>
        <dt>Expires</dt>
        <dd>
          <time dateTime={item.expiresAt} data-testid="pending-expiry">
            {absoluteExpiry(item.expiresAt)}
          </time>
          {relative ? (
            <span className="pending-expiry-relative" data-testid="pending-expiry-relative">
              {relative}
            </span>
          ) : null}
        </dd>
      </dl>
      <details className="pending-technical">
        <summary>Technical details</summary>
        <code data-testid="pending-id">{item.id}</code>
      </details>
      <div className="pending-actions">
        <button
          type="button"
          className="btn"
          aria-label={"Approve pending confirmation " + item.id}
          disabled={busy}
          onClick={() => void resolve(item.id, "approve")}
        >
          {approving ? "Recording approval…" : "Approve"}
        </button>
        <button
          type="button"
          className="pending-deny"
          aria-label={"Deny pending confirmation " + item.id}
          disabled={busy}
          onClick={() => void resolve(item.id, "deny")}
        >
          {denying ? "Recording denial…" : "Deny"}
        </button>
      </div>
    </article>
  );
}

export function ActivityCenter({
  currentPage,
  onNavigate,
  onOpenFruit,
  onOpenWorkspace,
}: {
  currentPage: ActivityDestination | "help";
  onNavigate: (page: ActivityDestination) => void;
  onOpenFruit: (fruitId: string) => void;
  onOpenWorkspace: (target: WorkspaceTarget) => void;
}) {
  const items = useStem((s) => s.pendingConfirmations);
  const error = useStem((s) => s.pendingError);
  const notice = useStem((s) => s.pendingNotice);
  const pendingAction = useStem((s) => s.pendingAction);
  const pendingStatus = useStem((s) => s.pendingStatus);
  const hydration = useStem((s) => s.hydration);
  const lifecycleStatus = useStem((s) => s.lifecycleStatus);
  const fruitStatus = useStem((s) => s.fruitStatus);
  const fruitError = useStem((s) => s.fruitError);
  const lifecycleError = useStem((s) => s.lifecycleError);
  const workspaceInspecting = useStem((s) => s.workspaceInspecting);
  const workspaceOperationTarget = useStem((s) => s.workspaceOperationTarget);
  const workspaceActionBusy = useStem((s) => s.workspaceActionBusy);
  const workspaceInspection = useStem((s) => s.workspaceInspection);
  const workspaceNotice = useStem((s) => s.workspaceNotice);
  const fruitOperation = useStem((s) => s.fruitDispositionOperation);
  const fruitReconciling = useStem((s) => s.fruitDispositionReconciling);
  const seedDispatch = useStem((s) => s.seedDispatch);
  const drilldown = useStem((s) => s.drilldown);
  const seedReviewPhytomerId = useStem((s) => s.seedReviewPhytomerId);
  const seedReviewStatus = useStem((s) =>
    s.seedReviewPhytomerId ? s.seedReviewStatusByPhytomer[s.seedReviewPhytomerId] ?? null : null,
  );
  const [open, setOpen] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const startedAtById = useRef(new Map<string, number>());

  const activeOperations: ActivityEntry[] = [];
  if (hydration === "hydrating") {
    activeOperations.push({
      id: "hydration",
      label: "Reading observed work",
      message: "The Stem is collecting retained work and evidence.",
      phase: "working",
      destination: "home",
    });
  }
  if (hydration !== "hydrating" && lifecycleStatus === "loading" && !fruitReconciling) {
    activeOperations.push({
      id: "lifecycle-refresh",
      label: "Refreshing lifecycle evidence",
      message: "Previously observed information remains available while the Stem responds.",
      phase: "working",
      destination: currentPage === "fruit" || currentPage === "workspaces" ? currentPage : undefined,
    });
  }
  if (hydration !== "hydrating" && fruitStatus === "loading") {
    activeOperations.push({
      id: "fruit-refresh",
      label: "Refreshing Fruit inventory",
      message: "Previously observed Fruit remains available while the Stem responds.",
      phase: "working",
      destination: "fruit",
    });
  }
  if (workspaceInspecting) {
    activeOperations.push({
      id: "workspace-inspection",
      label: workspaceOperationTarget
        ? `Inspecting ${workspaceTargetLabel(workspaceOperationTarget)}`
        : "Inspecting workspace evidence",
      message: workspaceOperationTarget
        ? `The Stem is reading ${workspaceTargetLabel(workspaceOperationTarget)}. The selected workspace remains unchanged.`
        : "The selected workspace remains unchanged while its evidence is read.",
      phase: "working",
      destination: "workspaces",
      workspaceTarget: workspaceOperationTarget ?? undefined,
    });
  }
  if (workspaceActionBusy) {
    activeOperations.push({
      id: "workspace-action",
      label: workspaceOperationTarget
        ? `Applying an action to ${workspaceTargetLabel(workspaceOperationTarget)}`
        : "Applying a workspace action",
      message: workspaceOperationTarget
        ? `The Stem is deciding the submitted action for ${workspaceTargetLabel(workspaceOperationTarget)}.`
        : "The submitted action is still being decided by the Stem.",
      phase: "working",
      destination: "workspaces",
      workspaceTarget: workspaceOperationTarget ?? undefined,
    });
  }
  if (fruitOperation?.phase === "pending") {
    activeOperations.push({
      id: "fruit-disposition-" + fruitOperation.fruitId,
      label: "Saving Fruit visibility",
      message: "The submitted disposition is still being decided by the Stem.",
      phase: "working",
      destination: "fruit",
      fruitId: fruitOperation.fruitId,
      actionLabel: "Open Fruit",
    });
  }
  if (fruitReconciling) {
    activeOperations.push({
      id: "fruit-reconciliation",
      label: "Reconciling the Fruit outcome",
      message: "A fresh lifecycle observation is checking the exact submitted action.",
      phase: "working",
      destination: "fruit",
    });
  }
  if (pendingStatus === "loading") {
    activeOperations.push({
      id: "pending-refresh",
      label: "Checking pending confirmations",
      message: "The Botanist attention list is being refreshed.",
      phase: "working",
    });
  }
  if (pendingAction) {
    activeOperations.push({
      id: "pending-action",
      label: pendingAction.kind === "approve" ? "Recording approval" : "Recording denial",
      message: "The selected confirmation is still being resolved.",
      phase: "working",
    });
  }
  if (seedDispatch.phase === "pending") {
    activeOperations.push({
      id: "seed-dispatch",
      label: "Starting work",
      message: "The Stem is handling the submitted work request.",
      phase: "working",
      destination: "work",
    });
  }
  if (drilldown?.evidenceState === "loading") {
    activeOperations.push({
      id: "engineering-run-evidence",
      label: "Loading engineering review",
      message: "Captured run evidence is still being read from the Stem.",
      phase: "working",
      destination: "work",
      actionLabel: "Open Cultivation",
    });
  }
  if (seedReviewStatus?.phase === "loading") {
    activeOperations.push({
      id: "seed-review-" + seedReviewPhytomerId,
      label: "Opening Seed review",
      message: "The selected Seed record is still being read from the Stem.",
      phase: "working",
      destination: "work",
      actionLabel: "Open Cultivation",
    });
  }

  const activeKey = activeOperations.map((entry) => entry.id).join("|");
  useEffect(() => {
    const activeIds = activeKey ? activeKey.split("|") : [];
    const currentStarts = startedAtById.current;
    const startedAt = Date.now();
    for (const id of activeIds) {
      if (!currentStarts.has(id)) currentStarts.set(id, startedAt);
    }
    for (const id of currentStarts.keys()) {
      if (!activeIds.includes(id)) currentStarts.delete(id);
    }
    if (activeIds.length === 0) return;
    setNow(startedAt);
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [activeKey]);

  const outcomes: ActivityEntry[] = [];
  if (fruitOperation && fruitOperation.phase !== "pending") {
    outcomes.push({
      id: "fruit-outcome-" + fruitOperation.fruitId,
      label:
        fruitOperation.phase === "indeterminate"
          ? "Fruit outcome needs reconciliation"
          : fruitOperation.phase === "rejected"
            ? "Fruit action was not recorded"
            : "Fruit visibility updated",
      message: fruitOperation.message,
      phase:
        fruitOperation.phase === "successful"
          ? "complete"
          : fruitOperation.phase === "rejected"
            ? "error"
            : "unresolved",
      destination: "fruit",
      fruitId: fruitOperation.fruitId,
      actionLabel: fruitOperation.phase === "indeterminate" ? "Open Fruit to reconcile" : "Review Fruit",
      testId: "fruit-navigation-feedback",
    });
  }
  if (workspaceNotice) {
    outcomes.push({
      id: "workspace-outcome",
      label: `${workspaceNotice.kind === "success" ? "Workspace action completed" : "Workspace action failed"} · ${workspaceTargetLabel(workspaceNotice.target)}`,
      message: workspaceNotice.message,
      phase: workspaceNotice.kind === "success" ? "complete" : "error",
      destination: "workspaces",
      workspaceTarget: workspaceNotice.target,
      actionLabel: "Open Plots",
      testId: "workspace-navigation-feedback",
    });
  } else if (workspaceInspection && !workspaceInspecting) {
    outcomes.push({
      id: "workspace-inspection-ready",
      label: `Workspace evidence is ready · ${workspaceTargetLabel(
        workspaceInspection.kind === "run-workspace"
          ? { kind: "run-workspace", allocationRunId: workspaceInspection.allocationRunId }
          : {
              kind: "delegated-workspace",
              pollen: workspaceInspection.pollen,
              substrate: workspaceInspection.substrate,
            },
      )}`,
      message: "The selected workspace inspection is retained and ready to review.",
      phase: "complete",
      destination: "workspaces",
      workspaceTarget:
        workspaceInspection.kind === "run-workspace"
          ? { kind: "run-workspace", allocationRunId: workspaceInspection.allocationRunId }
          : {
              kind: "delegated-workspace",
              pollen: workspaceInspection.pollen,
              substrate: workspaceInspection.substrate,
            },
      actionLabel: "Open Plots",
      testId: "workspace-navigation-feedback",
    });
  }
  if (hydration === "error") {
    outcomes.push({
      id: "hydration-unavailable",
      label: "Observed work is unavailable",
      message: "The initial history read did not complete. Retry only through the normal refresh controls.",
      phase: "unavailable",
      destination: "home",
    });
  }
  if (lifecycleStatus === "error") {
    outcomes.push({
      id: "lifecycle-unavailable",
      label: "Lifecycle evidence is unavailable",
      message: lifecycleError || "The latest lifecycle observation did not complete.",
      phase: "unavailable",
      destination: currentPage === "fruit" || currentPage === "workspaces" ? currentPage : undefined,
    });
  }
  if (fruitStatus === "error") {
    outcomes.push({
      id: "fruit-unavailable",
      label: "Fruit inventory is unavailable",
      message: fruitError || "The latest Fruit observation did not complete.",
      phase: "unavailable",
      destination: "fruit",
    });
  }
  if (seedDispatch.phase === "ambiguous" || seedDispatch.phase === "rejected") {
    outcomes.push({
      id: "seed-dispatch-outcome",
      label: seedDispatch.phase === "ambiguous" ? "Work request needs reconciliation" : "Work request was rejected",
      message: seedDispatch.message || "The Stem did not confirm the work request.",
      phase: seedDispatch.phase === "ambiguous" ? "unresolved" : "error",
      destination: "work",
      actionLabel: "Open Cultivation",
    });
  }
  if (seedReviewStatus?.phase === "unavailable" || seedReviewStatus?.phase === "error") {
    outcomes.push({
      id: "seed-review-outcome-" + seedReviewPhytomerId,
      label: seedReviewStatus.phase === "unavailable" ? "Seed evidence is unavailable" : "Seed review could not be loaded",
      message: seedReviewStatus.message || "The selected Seed record remains incomplete.",
      phase: "unavailable",
      destination: "work",
      actionLabel: "Open Cultivation",
    });
  }
  if (drilldown?.evidenceState === "error") {
    outcomes.push({
      id: "engineering-evidence-unavailable",
      label: "Engineering evidence is unavailable",
      message: drilldown.evidenceError || "The Stem could not provide persisted run events.",
      phase: "unavailable",
      destination: "work",
      actionLabel: "Open Cultivation",
    });
  }
  if (error) {
    outcomes.push({
      id: "pending-unavailable",
      label: "Pending confirmations are unavailable",
      message: error,
      phase: "unavailable",
      detailTestId: "pending-error",
    });
  }
  if (notice) {
    outcomes.push({
      id: "pending-outcome",
      label: "Confirmation outcome",
      message: notice.message,
      phase:
        notice.phase === "recorded"
          ? "complete"
          : notice.phase === "failed"
            ? "error"
            : "unresolved",
      detailTestId: "pending-notice",
      detailPhase: notice.phase,
    });
  }

  const activeWithElapsed = activeOperations.map((entry) => ({
    entry,
    elapsed: elapsedLabel(startedAtById.current.get(entry.id) ?? now, now),
  }));
  const panelItems = [
    ...activeWithElapsed,
    ...outcomes.map((entry) => ({ entry, elapsed: null as string | null })),
  ];
  const activeSummary = activeWithElapsed[0];
  const statusIndicators = [
    { phase: "working", label: "waiting", count: activeOperations.length },
    { phase: "attention", label: "pending approval", count: items.length },
    { phase: "complete", label: "done", count: outcomes.filter((entry) => entry.phase === "complete").length },
    { phase: "error", label: "error", count: outcomes.filter((entry) => entry.phase === "error").length },
    { phase: "unresolved", label: "unresolved", count: outcomes.filter((entry) => entry.phase === "unresolved").length },
    { phase: "unavailable", label: "unavailable", count: outcomes.filter((entry) => entry.phase === "unavailable").length },
  ].filter((indicator) => indicator.count > 0);
  const activityLabel = [
    "Activity",
    ...statusIndicators.map((indicator) => `${indicator.count} ${indicator.label}`),
  ].join(", ");

  function openEntry(entry: ActivityEntry) {
    setOpen(false);
    if (entry.fruitId) {
      onOpenFruit(entry.fruitId);
      return;
    }
    if (entry.workspaceTarget) {
      onOpenWorkspace(entry.workspaceTarget);
      return;
    }
    if (entry.destination) onNavigate(entry.destination);
  }

  return (
    <div className="activity-center" data-testid="pending-surface">
      <div className="activity-controls">
        <button
          type="button"
          className={items.length > 0 ? "pending-toggle" : "activity-toggle"}
          data-testid={items.length > 0 ? "pending-attention" : "activity-toggle"}
          aria-label={activityLabel}
          aria-expanded={open}
          aria-controls="activity-panel"
          title={activityLabel}
          onClick={() => setOpen((current) => !current)}
        >
          Activity
        </button>
        {statusIndicators.map((indicator) => (
          <span
            key={indicator.phase}
            className="activity-indicator"
            data-phase={indicator.phase}
            data-testid={`activity-status-${indicator.phase}`}
          >
            {indicator.count} {indicator.label}
          </span>
        ))}
        {activeSummary ? (
          <span className="activity-live-summary" role="status">
            {activeSummary.entry.label} · {activeSummary.elapsed}
          </span>
        ) : null}
      </div>
      {open ? (
        <div
          className="pending-panel activity-panel glass"
          id="activity-panel"
          role="region"
          aria-label="Activity and attention"
          data-testid="activity-panel"
        >
          <header className="activity-panel-heading">
            <h2>Activity and attention</h2>
            <button
              type="button"
              className="btn-ghost"
              aria-label="Close activity and attention"
              title="Close activity and attention"
              onClick={() => setOpen(false)}
            >
              Close
            </button>
          </header>
          {panelItems.length > 0 ? (
            <div className="activity-list" aria-label="Current and recent activity">
              {panelItems.map(({ entry, elapsed }) => (
                <article
                  key={entry.id}
                  className="activity-entry"
                  data-phase={entry.phase}
                  data-testid={entry.testId}
                  role={entry.phase === "error" || entry.phase === "unavailable" ? "alert" : undefined}
                >
                  <div className="activity-entry-copy">
                    <strong>{entry.label}</strong>
                    <p data-testid={entry.detailTestId} data-phase={entry.detailPhase}>
                      {entry.message}
                    </p>
                    {elapsed ? (
                      <span className="activity-elapsed" data-testid="activity-elapsed">
                        Elapsed {elapsed}
                      </span>
                    ) : null}
                  </div>
                  {entry.destination ? (
                    <button
                      type="button"
                      className="btn-quiet activity-entry-action"
                      onClick={() => openEntry(entry)}
                    >
                      {entry.actionLabel ||
                        (entry.destination === "workspaces"
                          ? "Open Plots"
                          : entry.destination === "work"
                            ? "Open Cultivation"
                            : entry.destination === "fruit"
                              ? "Open Fruit"
                              : "Open Canopy")}
                    </button>
                  ) : null}
                </article>
              ))}
            </div>
          ) : null}
          {items.length > 0 ? (
            <section className="activity-pending" aria-label="Pending confirmations">
              <h3>Pending approvals</h3>
              {items.map((item) => (
                <PendingRow key={item.id} item={item} />
              ))}
            </section>
          ) : null}
          {panelItems.length === 0 && items.length === 0 ? (
            <p className="activity-empty">No current or unresolved activity.</p>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
