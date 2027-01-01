import { useEffect, useRef, useState } from "react";
import { useStem, type WorkspaceInspection, type WorkspaceTarget } from "../state/store";
import type {
  FruitDispositionExpected,
  FruitDispositionInput,
  FruitInventoryItem,
  FruitVisibilityFilter,
  LifecycleDelegatedWorkspace,
  LifecycleInventory,
  LifecycleRunWorkspace,
  LifecycleSourceStatus,
  SproutRun,
} from "../lib/types";
import { seedGitEvidence } from "../lib/fruit";
import { ContextHelpButton, ContextualHelpPanel, type DocumentationTarget } from "./DocumentationLibrary";

const sections = [
  { source: "fruit", title: "Fruit", empty: "No Fruit entries were reported." },
  {
    source: "run-workspace",
    title: "Execution workspaces",
    empty: "No execution workspaces were reported.",
  },
  {
    source: "delegated-workspace",
    title: "Delegated workspaces",
    empty: "No delegated workspace entries were reported.",
  },
] as const;

function sourceStatus(
  inventory: LifecycleInventory | null,
  source: string,
): LifecycleSourceStatus {
  const found = inventory?.sources?.find((item) => item.source === source);
  if (!found || found.state !== "available") {
    return {
      source,
      state: "unavailable",
      reason: found?.reason || "source status was not reported",
      itemCount: 0,
    };
  }
  return found;
}

function sourceLabel(source: string): string {
  if (source === "run-workspace") return "execution workspace";
  if (source === "delegated-workspace") return "delegated workspace";
  return "Fruit";
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <>
      <dt>{label}</dt>
      <dd>{value}</dd>
    </>
  );
}

function PlotFact({ label, value }: { label: string; value: string }) {
  return (
    <span className="plot-fact">
      <span>{label}</span>
      <span>{value}</span>
    </span>
  );
}

function formatTimestamp(value?: string): string {
  if (!value?.trim()) return "Not recorded";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "Unknown";
  if (
    date.getUTCFullYear() === 1 &&
    date.getUTCMonth() === 0 &&
    date.getUTCDate() === 1 &&
    date.getUTCHours() === 0 &&
    date.getUTCMinutes() === 0 &&
    date.getUTCSeconds() === 0 &&
    date.getUTCMilliseconds() === 0
  ) {
    return "Not recorded";
  }
  return date.toLocaleString();
}

function reviewStateLabel(state: string): string {
  switch (state) {
    case "outstanding":
      return "Awaiting Git review";
    case "unknown":
      return "Git review unknown";
    case "closed-unmerged":
      return "Closed without merging";
    case "merged":
      return "Merged";
    default:
      return state.trim() || "Review state not reported";
  }
}

function dispositionLabel(disposition?: string): string {
  switch (disposition) {
    case "unreviewed":
      return "Not yet reviewed";
    case "keep":
      return "Kept active";
    case "archive":
      return "Archived";
    default:
      return "Not reported";
  }
}

function ownershipLabel(state?: string): string {
  switch (state?.trim().toLowerCase()) {
    case "matched":
      return "Verified match";
    case "missing-registry":
      return "Ownership record unavailable";
    case "mismatched":
    case "missing":
      return "Not matched";
    case "unknown":
    case "unverified":
      return "Not verified";
    default:
      return state?.trim().replace(/[-_]+/g, " ") || "Not known";
  }
}

function historyLabel(state?: string): string {
  switch (state?.trim().toLowerCase()) {
    case "matched":
      return "Matches current history";
    case "contradictory":
      return "Evidence conflicts";
    case "historical":
      return "Older allocation";
    case "unknown":
      return "Not known";
    case "missing":
      return "Not available";
    default:
      return state?.trim().replace(/[-_]+/g, " ") || "Not reported";
  }
}

function sameWorkspaceTarget(a: WorkspaceTarget | null, b: WorkspaceTarget | null): boolean {
  if (!a || !b || a.kind !== b.kind) return false;
  return a.kind === "run-workspace"
    ? a.allocationRunId === (b as typeof a).allocationRunId
    : a.pollen === (b as typeof a).pollen && a.substrate === (b as typeof a).substrate;
}

function inspectionMatchesTarget(inspection: WorkspaceInspection | null, target: WorkspaceTarget): boolean {
  if (!inspection || inspection.kind !== target.kind) return false;
  return inspection.kind === "run-workspace"
    ? target.kind === "run-workspace" && inspection.allocationRunId === target.allocationRunId
    : target.kind === "delegated-workspace" &&
      inspection.pollen === target.pollen &&
      inspection.substrate === target.substrate;
}

function workspaceTargetLabel(target: WorkspaceTarget): string {
  return target.kind === "run-workspace"
    ? `execution workspace ${target.allocationRunId}`
    : `delegated workspace for ${target.pollen} on ${target.substrate}`;
}

interface FruitDispositionSelection {
  fruitId: string;
  action: "keep" | "archive";
  item: FruitInventoryItem;
  expected: FruitDispositionExpected;
}

function fruitExpectedSnapshot(item: FruitInventoryItem): FruitDispositionExpected {
  return {
    producerKind: item.producerKind,
    producerIdentity: item.producerIdentity,
    repository: item.repository,
    branch: item.branch,
    commit: item.commit,
    reviewState: item.reviewState,
    ...(item.unknownReason ? { unknownReason: item.unknownReason } : {}),
    ...(item.pullRequest ? { pullRequest: item.pullRequest } : {}),
    disposition: item.disposition || "",
    visibility: item.visibility || "",
    lastEventId: item.dispositionEvent?.eventId ?? 0,
  };
}

function FruitRow({
  item,
  busy,
  focused,
  canReview,
  onReview,
  onSelectDisposition,
}: {
  item: FruitInventoryItem;
  busy: boolean;
  focused: boolean;
  canReview: boolean;
  onReview: (item: FruitInventoryItem) => void;
  onSelectDisposition: (item: FruitInventoryItem, action: "keep" | "archive") => void;
}) {
  const canMutate = Boolean(item.fruitId && item.disposition && item.visibility);
  const event = item.dispositionEvent;
  const gitEvidence = seedGitEvidence(null, null, item);
  const stateLabel = reviewStateLabel(item.reviewState);
  const restore = item.visibility === "archived";
  return (
    <article
      className="lifecycle-row fruit-row"
      data-testid="lifecycle-fruit-row"
      data-fruit-id={item.fruitId || undefined}
      data-focused={focused ? "true" : undefined}
      data-visibility={item.visibility || undefined}
      tabIndex={focused ? -1 : undefined}
    >
      <div className="lifecycle-row-summary">
        <div>
          <h3>{item.repository || "Fruit claim"}</h3>
          <p>
            {item.branch || "Branch not reported"} · {stateLabel}
          </p>
        </div>
      </div>
      <p className="lifecycle-row-reason">
        {item.disposition === "unreviewed"
          ? "This Fruit is active and ready for engineering review."
          : item.visibility === "archived"
            ? "This Fruit is hidden from Active and remains available in Archived and All."
            : item.disposition === "keep"
              ? "This Fruit is kept in Active."
              : "The Stem did not report why this Fruit is visible here."}
      </p>
      <div className="fruit-timeline" data-testid="fruit-evidence-freshness">
        {item.createdAt ? <span>Created {formatTimestamp(item.createdAt)}</span> : null}
        {item.startedAt ? <span>Started {formatTimestamp(item.startedAt)}</span> : null}
        {item.finishedAt ? <span>Completed {formatTimestamp(item.finishedAt)}</span> : null}
        {event?.observedAt ? <span>Git state observed {formatTimestamp(event.observedAt)}</span> : null}
        {event?.recordedAt ? <span>Last action {formatTimestamp(event.recordedAt)}</span> : null}
      </div>
      <div className="fruit-git-links" data-testid="fruit-git-links">
        {gitEvidence.repositoryUrl ? (
          <a href={gitEvidence.repositoryUrl} target="_blank" rel="noopener noreferrer">Repository ↗</a>
        ) : null}
        {gitEvidence.branchUrl ? (
          <a href={gitEvidence.branchUrl} target="_blank" rel="noopener noreferrer">Branch ↗</a>
        ) : null}
        {gitEvidence.commitUrl ? (
          <a href={gitEvidence.commitUrl} target="_blank" rel="noopener noreferrer">Commit ↗</a>
        ) : null}
        {gitEvidence.pullRequestUrl ? (
          <a href={gitEvidence.pullRequestUrl} target="_blank" rel="noopener noreferrer">
            Pull request #{item.pullRequest} ↗
          </a>
        ) : null}
        {gitEvidence.note ? <span className="lifecycle-link-note">{gitEvidence.note}</span> : null}
      </div>
      <details className="lifecycle-technical">
        <summary>Record details</summary>
        <dl className="lifecycle-facts">
          {item.fruitId ? <Fact label="Fruit ID" value={item.fruitId} /> : null}
          <Fact label="Producer" value={`${item.producerKind} ${item.producerIdentity}`.trim()} />
          <Fact label="Repository" value={item.repository || "unreported"} />
          <Fact label="Branch" value={item.branch} />
          <Fact label="Commit" value={item.commit} />
          <Fact label="Git review" value={stateLabel} />
          {item.unknownReason ? <Fact label="Unknown" value={item.unknownReason} /> : null}
          {item.pullRequest ? <Fact label="Pull request" value={String(item.pullRequest)} /> : null}
          <Fact label="Created" value={formatTimestamp(item.createdAt)} />
          <Fact label="Started" value={formatTimestamp(item.startedAt)} />
          <Fact label="Completed" value={formatTimestamp(item.finishedAt)} />
          <Fact label="Disposition" value={dispositionLabel(item.disposition)} />
          {item.visibility ? <Fact label="Visibility" value={item.visibility} /> : null}
          {event ? (
            <>
              <Fact label="Action recorded" value={formatTimestamp(event.recordedAt)} />
              <Fact label="Git state observed" value={formatTimestamp(event.observedAt)} />
              <Fact label="Decision event" value={String(event.eventId)} />
              {event.actor ? <Fact label="Actor" value={event.actor} /> : null}
              <Fact
                label="Decision review"
                value={
                  event.observedUnknownReason
                    ? `${event.observedReviewState} (${event.observedUnknownReason})`
                    : event.observedReviewState
                }
              />
              {event.acknowledgeGitStateUnverified ? (
                <Fact label="Unverified ack" value="acknowledged" />
              ) : null}
            </>
          ) : null}
        </dl>
      </details>
      <div className="lifecycle-actions">
        {canReview ? (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            data-testid={`review-fruit-${item.fruitId}`}
            onClick={() => onReview(item)}
          >
            Review
          </button>
        ) : (
          <span className="lifecycle-link-note">Captured engineering evidence is not linked to this Fruit record.</span>
        )}
        {canMutate && item.visibility !== "archived" ? (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            data-testid={`archive-fruit-${item.fruitId}`}
            onClick={() => onSelectDisposition(item, "archive")}
          >
            Archive
          </button>
        ) : null}
        {canMutate && (restore || item.disposition === "unreviewed") ? (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            data-testid={`keep-fruit-${item.fruitId}`}
            onClick={() => onSelectDisposition(item, "keep")}
          >
            {restore ? "Restore" : "Keep"}
          </button>
        ) : null}
      </div>
    </article>
  );
}

function FruitDispositionPanel({
  selection,
  busy,
  onSubmit,
  onClose,
}: {
  selection: FruitDispositionSelection;
  busy: boolean;
  onSubmit: (fruitId: string, input: FruitDispositionInput) => void;
  onClose: () => void;
}) {
  const [confirmed, setConfirmed] = useState(false);
  const [ackUnverified, setAckUnverified] = useState(false);
  const { item, action, expected, fruitId } = selection;
  const requiresUnknownAck = action === "archive" && expected.reviewState === "unknown";
  const restoring = action === "keep" && expected.visibility === "archived";
  const actionLabel = action === "archive" ? "Archive" : restoring ? "Restore" : "Keep";

  useEffect(() => {
    setConfirmed(false);
    setAckUnverified(false);
  }, [selection]);

  return (
    <section
      className="lifecycle-inspect-panel"
      aria-label="Fruit disposition confirmation"
      data-testid="fruit-disposition-panel"
    >
      <div className="lifecycle-detail-heading">
        <h2>{actionLabel} Fruit</h2>
        <button type="button" className="lifecycle-close" onClick={onClose} aria-label="Close Fruit confirmation">
          ×
        </button>
      </div>
      <dl className="lifecycle-facts">
        <Fact label="Fruit ID" value={fruitId} />
        <Fact label="Producer" value={`${expected.producerKind} ${expected.producerIdentity}`.trim()} />
        <Fact label="Repository" value={expected.repository || "unreported"} />
        <Fact label="Branch" value={expected.branch} />
        <Fact label="Commit" value={expected.commit} />
        <Fact label="Git review" value={reviewStateLabel(expected.reviewState)} />
        {expected.unknownReason ? <Fact label="Unknown" value={expected.unknownReason} /> : null}
        <Fact label="Current disposition" value={dispositionLabel(expected.disposition)} />
        <Fact
          label="Current visibility"
          value={expected.visibility === "archived" ? "Archived" : expected.visibility === "active" ? "Active" : "Not reported"}
        />
        <Fact label="Last event" value={String(expected.lastEventId)} />
        <Fact label="Target action" value={actionLabel} />
      </dl>
      <p className="lifecycle-consequences">
        {action === "archive"
          ? "Archive moves this Fruit out of Active. It remains available in Archived and All. Git review state, Git refs, commits, pull requests, workspaces, provenance, and the original claim are unchanged."
          : restoring
            ? "Restore moves this Fruit back to Active. Git review state, Git refs, commits, pull requests, and workspaces are unchanged."
            : "Keep records this Fruit as active for ongoing review. It does not accept, merge, or modify any Git ref, commit, pull request, or workspace."}
      </p>
      {requiresUnknownAck ? (
        <>
          <p className="lifecycle-unavailable" data-testid="fruit-unknown-warning" role="status">
            Git review state is unknown ({expected.unknownReason || "unverified"}). Archiving is
            not proof of merge, absence, or deletion; the unknown review state and reason remain
            recorded.
          </p>
          <label className="lifecycle-confirm-label">
            <input
              type="checkbox"
              data-testid="fruit-ack-unverified-checkbox"
              checked={ackUnverified}
              disabled={busy}
              onChange={(event) => setAckUnverified(event.target.checked)}
            />
            <span>
              I acknowledge that Git review state is unverified and remains unknown
              {item.unknownReason ? ` (${item.unknownReason})` : ""}.
            </span>
          </label>
        </>
      ) : null}
      <label className="lifecycle-confirm-label">
        <input
          type="checkbox"
          data-testid="fruit-confirm-checkbox"
          checked={confirmed}
          disabled={busy}
          onChange={(event) => setConfirmed(event.target.checked)}
        />
        <span>I confirm {actionLabel.toLowerCase()} for this exact Fruit and understand the consequences above.</span>
      </label>
      <div className="lifecycle-actions">
        <button
          type="button"
          className="btn-primary"
          data-testid="confirm-fruit-disposition"
          disabled={busy || !confirmed || (requiresUnknownAck && !ackUnverified)}
          onClick={() =>
            onSubmit(fruitId, {
              disposition: action,
              confirm: true,
              acknowledgeGitStateUnverified: requiresUnknownAck ? ackUnverified : false,
              expected,
            })
          }
        >
          {action === "archive" ? "Confirm archive" : restoring ? "Confirm restore" : "Confirm keep"}
        </button>
        <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>
          Cancel
        </button>
      </div>
    </section>
  );
}

function RunWorkspaceRow({
  item,
  busy,
  selected,
  onSelect,
}: {
  item: LifecycleRunWorkspace;
  busy: boolean;
  selected: boolean;
  onSelect: (allocationRunId: string) => void;
}) {
  const label = item.allocationRunId || item.path || "unidentified execution workspace";
  return (
    <button
      type="button"
      className={selected ? "lifecycle-row plot-row plot-row-selected" : "lifecycle-row plot-row"}
      data-testid={`inspect-run-workspace-${item.allocationRunId || "unidentified"}`}
      data-kind="lifecycle-run-workspace-row"
      data-plot-target={`run:${label}`}
      aria-pressed={selected}
      disabled={busy}
      aria-label={`Select execution workspace ${label}`}
      onClick={() => item.allocationRunId && onSelect(item.allocationRunId)}
    >
      <span className="plot-row-heading">
        <strong>{item.repository || "Execution workspace"}</strong>
        <span>{selected ? "Selected" : "View details"}</span>
      </span>
      <span className="plot-facts">
        <PlotFact label="Run" value={item.allocationRunId || "Not reported"} />
        <PlotFact label="Repository" value={item.repository || "Not reported"} />
        <PlotFact label="Branch" value={item.branch || "Not reported"} />
        <PlotFact label="Ownership" value={ownershipLabel(item.ownershipState)} />
        <PlotFact label="Workspace status" value={!item.cleanKnown ? "Cleanliness not known" : item.clean ? "Clean" : "Has uncommitted changes"} />
        <PlotFact label="Retention reason" value={item.reason || "Not reported"} />
      </span>
    </button>
  );
}

function DelegatedRow({
  item,
  busy,
  selected,
  onSelect,
}: {
  item: LifecycleDelegatedWorkspace;
  busy: boolean;
  selected: boolean;
  onSelect: (pollen: string, substrate: string) => void;
}) {
  const label = `${item.substrate || "unknown Substrate"} · ${item.pollen || "unknown Pollen"}`;
  return (
    <button
      type="button"
      className={selected ? "lifecycle-row plot-row plot-row-selected" : "lifecycle-row plot-row"}
      data-testid={`inspect-delegated-workspace-${item.substrate || "unknown"}-${item.pollen || "unknown"}`}
      data-kind="lifecycle-delegated-row"
      data-plot-target={`delegated:${label}`}
      aria-pressed={selected}
      disabled={busy}
      aria-label={`Select delegated workspace ${label}`}
      onClick={() => item.pollen && item.substrate && onSelect(item.pollen, item.substrate)}
    >
      <span className="plot-row-heading">
        <strong>{item.repository || item.substrate || "Delegated workspace"}</strong>
        <span>{selected ? "Selected" : "View details"}</span>
      </span>
      <span className="plot-facts">
        <PlotFact label="Requester" value={item.pollen || "Not reported"} />
        <PlotFact label="Substrate" value={item.substrate || "Not reported"} />
        <PlotFact label="Repository" value={item.repository || "Not reported"} />
        <PlotFact label="Branch" value={item.currentBranch || "Not reported"} />
        <PlotFact label="Identity" value={item.workspaceVerified ? "Verified" : "Not verified"} />
        <PlotFact label="Workspace status" value={!item.cleanKnown ? "Cleanliness not known" : item.clean ? "Clean" : "Has uncommitted changes"} />
        <PlotFact label="Fruit" value={item.fruitState || "Not reported"} />
        <PlotFact label="Retention reason" value={item.reason || "Not reported"} />
      </span>
    </button>
  );
}

type WorkspaceConfirmationAction = "delete" | "reconcile";

function WorkspaceActionConfirmation({
  action,
  consequences,
  disabled,
  onConfirm,
  onCancel,
}: {
  action: WorkspaceConfirmationAction;
  consequences: string;
  disabled: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const [confirmed, setConfirmed] = useState(false);
  const label = action === "delete" ? "Delete" : "Reconcile";
  return (
    <div className="workspace-action-confirmation" role="group" aria-label={`${label} confirmation`}>
      <h3>Confirm {label.toLowerCase()}</h3>
      <p>{consequences}</p>
      <label className="lifecycle-confirm-label">
        <input
          type="checkbox"
          data-testid="workspace-confirm-checkbox"
          checked={confirmed}
          disabled={disabled}
          onChange={(event) => setConfirmed(event.target.checked)}
        />
        <span>I understand this exact workspace action and its consequences.</span>
      </label>
      <div className="lifecycle-actions">
        <button
          type="button"
          className="btn-primary"
          data-testid={action === "delete" ? "confirm-abandon-workspace" : "confirm-reconcile-workspace"}
          disabled={disabled || !confirmed}
          onClick={() => {
            setConfirmed(false);
            onConfirm();
          }}
        >
          {action === "delete" ? "Confirm delete" : "Confirm reconciliation"}
        </button>
        <button type="button" className="btn-quiet" disabled={disabled} onClick={onCancel}>Cancel</button>
      </div>
    </div>
  );
}

function WorkspaceInspectionPanel({
  inspection,
  observedAt,
  busy,
  onRefresh,
  onReconcile,
  onDeleteRun,
  onDeleteDelegated,
  onClose,
}: {
  inspection: WorkspaceInspection;
  observedAt: string | null;
  busy: boolean;
  onRefresh: () => void;
  onReconcile: (allocationRunId: string) => void;
  onDeleteRun: (allocationRunId: string, expected: LifecycleRunWorkspace) => void;
  onDeleteDelegated: (
    pollen: string,
    substrate: string,
    expected: LifecycleDelegatedWorkspace,
  ) => void;
  onClose: () => void;
}) {
  const [confirmingAction, setConfirmingAction] = useState<WorkspaceConfirmationAction | null>(null);
  useEffect(() => setConfirmingAction(null), [inspection]);

  if (inspection.kind === "run-workspace") {
    const { report, allocationRunId } = inspection;
    const canDelete =
      report.cleanKnown &&
      report.clean &&
      !report.historical &&
      report.allocationRunId === allocationRunId &&
      report.historyState !== "contradictory";
    const blockedReason = !report.cleanKnown
      ? "workspace cleanliness was not verified"
      : !report.clean
        ? "the workspace has uncommitted changes"
        : report.historical || report.allocationRunId !== allocationRunId || report.historyState === "contradictory"
          ? "the exact current allocation could not be verified"
          : null;

    const fruitGitEvidence = seedGitEvidence({
      fruitRepository: report.fruitRepository,
      branch: report.fruitBranch,
      commit: report.fruitCommit,
    });
    return (
      <section className="lifecycle-inspect-panel" aria-label="Execution workspace details" data-testid="workspace-inspection-panel">
        <div className="lifecycle-detail-heading">
          <h2>Execution workspace details</h2>
          <button type="button" className="lifecycle-close" onClick={onClose} aria-label="Close Plot details">×</button>
        </div>
        {observedAt ? <p className="lifecycle-freshness">Evidence checked {formatTimestamp(observedAt)}</p> : null}
        <dl className="lifecycle-facts">
          <Fact label="Run" value={report.allocationRunId || allocationRunId} />
          <Fact label="Repository" value={report.repository || "Not reported"} />
          <Fact label="Path" value={report.path || "Not reported"} />
          <Fact label="Branch" value={report.branch || "Not reported"} />
          <Fact label="Head commit" value={report.headKnown ? report.head || "Not reported" : "Not known"} />
          <Fact label="Ownership" value={ownershipLabel(report.ownershipState)} />
          <Fact label="History" value={historyLabel(report.historyState)} />
          <Fact label="Workspace status" value={!report.cleanKnown ? "Cleanliness not known" : report.clean ? "Clean" : "Has uncommitted changes"} />
          <Fact label="Created" value={formatTimestamp(report.createdAt)} />
          <Fact label="Unique commits" value={report.uniqueCommitsKnown ? String(report.uniqueCommits ?? 0) : "Not known"} />
          {report.fruitBranch ? <Fact label="Fruit branch" value={report.fruitBranch} /> : null}
          {report.fruitCommit ? <Fact label="Fruit commit" value={report.fruitCommit} /> : null}
          <Fact label="Retention reason" value={report.reason || "Not reported"} />
        </dl>
        {fruitGitEvidence.repositoryUrl || fruitGitEvidence.branchUrl || fruitGitEvidence.commitUrl ? (
          <div className="fruit-git-links" data-testid="plot-fruit-git-links">
            {fruitGitEvidence.repositoryUrl ? <a href={fruitGitEvidence.repositoryUrl} target="_blank" rel="noopener noreferrer">Fruit repository ↗</a> : null}
            {fruitGitEvidence.branchUrl ? <a href={fruitGitEvidence.branchUrl} target="_blank" rel="noopener noreferrer">Fruit branch ↗</a> : null}
            {fruitGitEvidence.commitUrl ? <a href={fruitGitEvidence.commitUrl} target="_blank" rel="noopener noreferrer">Fruit commit ↗</a> : null}
          </div>
        ) : null}
        {fruitGitEvidence.note ? <p className="lifecycle-link-note">{fruitGitEvidence.note}</p> : null}
        <p className="lifecycle-consequences">
          Delete removes this exact linked workspace after the Stem verifies it is clean and unchanged. The Stem may also remove its owned local branch when it has no commits beyond its recorded base. A branch carrying committed Fruit remains available for review. Fruit claims and remote branch references are not deleted.
        </p>
        {blockedReason ? (
          <p className="lifecycle-unavailable" data-testid="workspace-abandon-blocked" role="status">
            Delete is unavailable because {blockedReason}. The Stem will continue to enforce this restriction.
          </p>
        ) : null}
        {confirmingAction === "delete" ? (
          <WorkspaceActionConfirmation
            action="delete"
            disabled={busy}
            consequences={`This requests deletion of execution workspace ${allocationRunId}. The Stem rechecks exact identity, freshness, and cleanliness. If its owned local branch has no commits beyond its recorded base, the Stem may remove it; a branch carrying committed Fruit remains available for review. Fruit claims and remote branch references are not deleted.`}
            onConfirm={() => onDeleteRun(allocationRunId, report)}
            onCancel={() => setConfirmingAction(null)}
          />
        ) : null}
        {confirmingAction === "reconcile" ? (
          <WorkspaceActionConfirmation
            action="reconcile"
            disabled={busy}
            consequences={`This asks the Stem to reconcile execution workspace ${allocationRunId}. The Stem removes it only if its own current evidence proves it safe and terminal.`}
            onConfirm={() => onReconcile(allocationRunId)}
            onCancel={() => setConfirmingAction(null)}
          />
        ) : null}
        <div className="lifecycle-actions">
          <button type="button" className="btn-quiet" data-testid="refresh-workspace-evidence" disabled={busy} onClick={onRefresh}>Refresh evidence</button>
          {report.autoReconcileable ? (
            <button type="button" className="btn-quiet" data-testid="begin-reconcile-workspace" disabled={busy} onClick={() => setConfirmingAction("reconcile")}>Reconcile</button>
          ) : null}
          <button type="button" className="btn-quiet" data-testid="begin-delete-workspace" disabled={busy || !canDelete} onClick={() => setConfirmingAction("delete")}>Delete</button>
        </div>
      </section>
    );
  }

  const { report, pollen, substrate } = inspection;
  const canDelete = report.workspaceVerified && report.cleanKnown && report.clean;
  const blockedReason = !report.workspaceVerified
    ? "the workspace identity was not verified"
    : !report.cleanKnown
      ? "workspace cleanliness was not verified"
      : !report.clean
        ? "the workspace has uncommitted changes"
        : null;
  return (
    <section className="lifecycle-inspect-panel" aria-label="Delegated workspace details" data-testid="workspace-inspection-panel">
      <div className="lifecycle-detail-heading">
        <h2>Delegated workspace details</h2>
        <button type="button" className="lifecycle-close" onClick={onClose} aria-label="Close Plot details">×</button>
      </div>
      {observedAt ? <p className="lifecycle-freshness">Evidence checked {formatTimestamp(observedAt)}</p> : null}
      <dl className="lifecycle-facts">
        <Fact label="Requester" value={report.pollen || pollen} />
        <Fact label="Substrate" value={report.substrate || substrate} />
        <Fact label="Repository" value={report.repository || "Not reported"} />
        <Fact label="Path" value={report.path || "Not reported"} />
        <Fact label="Branch" value={report.currentBranch || "Not reported"} />
        <Fact label="Head commit" value={report.head || "Not reported"} />
        <Fact label="Identity" value={report.workspaceVerified ? "Verified" : "Not verified"} />
        <Fact label="Branch ownership" value={report.branchOwned ? "Owned by this workspace" : "Not owned"} />
        <Fact label="Workspace status" value={!report.cleanKnown ? "Cleanliness not known" : report.clean ? "Clean" : "Has uncommitted changes"} />
        <Fact label="Unique work" value={report.uniqueWorkKnown ? report.uniqueWork ? "Present" : "None reported" : "Not known"} />
        <Fact label="Fruit" value={report.fruitState || "Not reported"} />
        <Fact label="Retention reason" value={report.reason || "Not reported"} />
      </dl>
      <p className="lifecycle-consequences">
        Delete removes this exact delegated workspace after the Stem verifies it is clean and unchanged. The Stem may remove its exact owned local branch only when it proves the branch has no unique work or its Fruit is verified merged; otherwise, the branch remains available for review. Fruit claims and remote branch references are not deleted.
      </p>
      {blockedReason ? (
        <p className="lifecycle-unavailable" data-testid="workspace-abandon-blocked" role="status">
          Delete is unavailable because {blockedReason}. The Stem will continue to enforce this restriction.
        </p>
      ) : null}
      {confirmingAction === "delete" ? (
        <WorkspaceActionConfirmation
          action="delete"
          disabled={busy}
          consequences={`This requests deletion of the delegated workspace for ${pollen} on ${substrate}. The Stem rechecks exact identity, freshness, and cleanliness. It may also remove the exact owned local branch when no-unique-work or verified-merged checks pass; otherwise, the branch remains available for review. Fruit claims and remote branch references are not deleted.`}
          onConfirm={() => onDeleteDelegated(pollen, substrate, report)}
          onCancel={() => setConfirmingAction(null)}
        />
      ) : null}
      <div className="lifecycle-actions">
        <button type="button" className="btn-quiet" data-testid="refresh-workspace-evidence" disabled={busy} onClick={onRefresh}>Refresh evidence</button>
        <button type="button" className="btn-quiet" data-testid="begin-delete-workspace" disabled={busy || !canDelete} onClick={() => setConfirmingAction("delete")}>Delete</button>
      </div>
    </section>
  );
}

function filterFruitItems(
  items: FruitInventoryItem[],
  filter: FruitVisibilityFilter,
): FruitInventoryItem[] {
  if (filter === "all") return items;
  if (filter === "archived") {
    return items.filter((item) => item.visibility === "archived");
  }
  return items.filter((item) => item.visibility !== "archived");
}

function SectionRows({
  source,
  inventory,
  busy,
  fruitFilter,
  focusFruitId,
  runsBySession,
  onReviewFruit,
  onSelectFruitDisposition,
  onSelectRun,
  onSelectDelegated,
  selectedWorkspaceTarget,
}: {
  source: (typeof sections)[number]["source"];
  inventory: LifecycleInventory | null;
  busy: boolean;
  fruitFilter: FruitVisibilityFilter;
  focusFruitId: string | null;
  runsBySession: Record<string, SproutRun[]>;
  onReviewFruit: (item: FruitInventoryItem) => void;
  onSelectFruitDisposition: (item: FruitInventoryItem, action: "keep" | "archive") => void;
  onSelectRun: (allocationRunId: string) => void;
  onSelectDelegated: (pollen: string, substrate: string) => void;
  selectedWorkspaceTarget: WorkspaceTarget | null;
}) {
  const status = sourceStatus(inventory, source);
  if (status.state !== "available") {
    return (
      <p className="lifecycle-unavailable" data-testid={`lifecycle-unavailable-${source}`} role="status">
        {sourceLabel(source)} evidence is unavailable. {status.reason}
      </p>
    );
  }
  if (source === "fruit") {
    const items = inventory?.fruit;
    if (items == null) {
      return (
        <p className="lifecycle-unavailable" data-testid="lifecycle-unavailable-fruit" role="status">
          fruit evidence is unavailable. entries were not reported
        </p>
      );
    }
    if (items.length === 0) return <p data-testid="lifecycle-empty-fruit">{sections[0].empty}</p>;
    const visible = filterFruitItems(items, fruitFilter);
    if (visible.length === 0) {
      return (
        <p data-testid="lifecycle-empty-fruit-filter">
          {fruitFilter === "archived"
            ? "No archived Fruit entries."
            : "No active Fruit entries."}
        </p>
      );
    }
    return visible.map((item) => (
      <FruitRow
        key={item.fruitId || `${item.producerKind}:${item.producerIdentity}:${item.repository}:${item.branch}:${item.commit}`}
        item={item}
        busy={busy}
        focused={Boolean(item.fruitId && item.fruitId === focusFruitId)}
        canReview={
          (item.producerKind === "seed" && Boolean(item.phytomerId && item.producerIdentity.trim())) ||
          (item.producerKind === "sprout" &&
            Object.values(runsBySession).flat().filter((run) => run.runId === item.producerIdentity).length === 1)
        }
        onReview={onReviewFruit}
        onSelectDisposition={onSelectFruitDisposition}
      />
    ));
  }
  if (source === "run-workspace") {
    const items = inventory?.runWorkspaces;
    if (items == null) {
      return (
        <p className="lifecycle-unavailable" data-testid="lifecycle-unavailable-run-workspace" role="status">
          Execution workspace entries are unavailable because the Stem did not report them.
        </p>
      );
    }
    if (items.length === 0) {
      return <p data-testid="lifecycle-empty-run-workspace">{sections[1].empty}</p>;
    }
    return items.map((item) => (
      <RunWorkspaceRow
        key={item.allocationRunId || item.path || item.branch}
        item={item}
        busy={busy}
        selected={
          selectedWorkspaceTarget?.kind === "run-workspace" &&
          selectedWorkspaceTarget.allocationRunId === item.allocationRunId
        }
        onSelect={onSelectRun}
      />
    ));
  }
  const items = inventory?.delegatedWorkspaces;
  if (items == null) {
    return (
      <p className="lifecycle-unavailable" data-testid="lifecycle-unavailable-delegated-workspace" role="status">
        Delegated workspace entries are unavailable because the Stem did not report them.
      </p>
    );
  }
  if (items.length === 0) {
    return <p data-testid="lifecycle-empty-delegated-workspace">{sections[2].empty}</p>;
  }
  return items.map((item) => (
    <DelegatedRow
      key={`${item.substrate}:${item.pollen}:${item.path}`}
      item={item}
      busy={busy}
      selected={
        selectedWorkspaceTarget?.kind === "delegated-workspace" &&
        selectedWorkspaceTarget.pollen === item.pollen &&
        selectedWorkspaceTarget.substrate === item.substrate
      }
      onSelect={onSelectDelegated}
    />
  ));
}

export function LifecycleInventory({
  view,
  hidden = false,
  focusFruitId = null,
  focusWorkspaceTarget = null,
  contextualTopic = null,
  onReviewFruit,
  onCloseWorkspaceDetails,
  onContextHelp,
  onCloseContextHelp,
  onLearnMore,
}: {
  view: "fruit" | "workspaces";
  hidden?: boolean;
  focusFruitId?: string | null;
  focusWorkspaceTarget?: WorkspaceTarget | null;
  contextualTopic?: string | null;
  onReviewFruit: (item: FruitInventoryItem) => void;
  onCloseWorkspaceDetails: () => void;
  onContextHelp: (topicId: string) => void;
  onCloseContextHelp: () => void;
  onLearnMore: (target: DocumentationTarget) => void;
}) {
  const inventory = useStem((state) => state.lifecycleInventory);
  const status = useStem((state) => state.lifecycleStatus);
  const error = useStem((state) => state.lifecycleError);
  const lifecycleObservedAt = useStem((state) => state.lifecycleObservedAt);
  const refresh = useStem((state) => state.loadLifecycleInventory);
  const inspection = useStem((state) => state.workspaceInspection);
  const inspectionObservedAt = useStem((state) => state.workspaceInspectionObservedAt);
  const inspecting = useStem((state) => state.workspaceInspecting);
  const operationTarget = useStem((state) => state.workspaceOperationTarget);
  const runsBySession = useStem((state) => state.runsBySession);
  const busy = useStem((state) => state.workspaceActionBusy);
  const notice = useStem((state) => state.workspaceNotice);
  const fruitOperation = useStem((state) => state.fruitDispositionOperation);
  const fruitBusy = fruitOperation?.phase === "pending" || fruitOperation?.phase === "indeterminate";
  const fruitReconciling = useStem((state) => state.fruitDispositionReconciling);
  const recordFruitDisposition = useStem((state) => state.recordFruitDisposition);
  const reconcileFruitDisposition = useStem((state) => state.reconcileFruitDisposition);
  const inspectRun = useStem((state) => state.inspectRunWorkspace);
  const reconcileRun = useStem((state) => state.reconcileRunWorkspace);
  const abandonRun = useStem((state) => state.abandonRunWorkspace);
  const inspectDelegated = useStem((state) => state.inspectDelegatedWorkspace);
  const abandonDelegated = useStem((state) => state.abandonDelegatedWorkspace);
  const clearInspection = useStem((state) => state.clearWorkspaceInspection);
  const [fruitFilter, setFruitFilter] = useState<FruitVisibilityFilter>("active");
  const [fruitSelection, setFruitSelection] = useState<FruitDispositionSelection | null>(null);
  const [selectedWorkspaceTarget, setSelectedWorkspaceTarget] = useState<WorkspaceTarget | null>(null);

  const previousFruitOperation = useRef<{ phase: string; fruitId: string } | null>(null);
  const activityFocusRef = useRef<WorkspaceTarget | null>(null);
  useEffect(() => {
    const previous = previousFruitOperation.current;
    if (
      fruitSelection &&
      fruitOperation?.phase === "successful" &&
      previous &&
      previous.fruitId === fruitOperation.fruitId &&
      previous.phase !== "successful"
    ) {
      setFruitSelection(null);
    }
    previousFruitOperation.current = fruitOperation
      ? { phase: fruitOperation.phase, fruitId: fruitOperation.fruitId }
      : null;
  }, [fruitOperation, fruitSelection]);

  const isFruitPage = view === "fruit";
  const fruitItems = inventory?.fruit ?? null;
  const fruitSource = sourceStatus(inventory, "fruit");
  const fruitAvailable = fruitSource.state === "available" && fruitItems !== null;
  const activeCount = fruitAvailable ? filterFruitItems(fruitItems ?? [], "active").length : null;
  const archivedCount = fruitAvailable ? filterFruitItems(fruitItems ?? [], "archived").length : null;
  const allCount = fruitAvailable ? fruitItems.length : null;
  const pageSections = isFruitPage ? [sections[0]] : [sections[1], sections[2]];

  useEffect(() => {
    if (focusFruitId && isFruitPage) setFruitFilter("all");
  }, [focusFruitId, isFruitPage]);

  useEffect(() => {
    if (!focusFruitId || hidden || !isFruitPage || fruitFilter !== "all") return;
    const target = Array.from(document.querySelectorAll<HTMLElement>(".fruit-row[data-fruit-id]"))
      .find((row) => row.dataset.fruitId === focusFruitId);
    if (!target) return;
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: "center", behavior: "auto" });
  }, [focusFruitId, hidden, isFruitPage, fruitFilter, fruitItems]);

  useEffect(() => {
    if (!focusWorkspaceTarget || hidden || isFruitPage) return;
    setSelectedWorkspaceTarget(focusWorkspaceTarget);
    if (
      inspectionMatchesTarget(inspection, focusWorkspaceTarget) ||
      (inspecting && sameWorkspaceTarget(operationTarget, focusWorkspaceTarget)) ||
      (notice && sameWorkspaceTarget(notice.target, focusWorkspaceTarget)) ||
      activityFocusRef.current === focusWorkspaceTarget
    ) {
      return;
    }
    activityFocusRef.current = focusWorkspaceTarget;
    if (focusWorkspaceTarget.kind === "run-workspace") {
      void inspectRun(focusWorkspaceTarget.allocationRunId);
    } else {
      void inspectDelegated(focusWorkspaceTarget.pollen, focusWorkspaceTarget.substrate);
    }
  }, [
    focusWorkspaceTarget,
    hidden,
    isFruitPage,
    inspection,
    inspecting,
    operationTarget,
    notice,
    inspectRun,
    inspectDelegated,
  ]);

  function selectRunWorkspace(allocationRunId: string) {
    const target: WorkspaceTarget = { kind: "run-workspace", allocationRunId };
    setSelectedWorkspaceTarget(target);
    if (!inspectionMatchesTarget(inspection, target)) void inspectRun(allocationRunId);
  }

  function selectDelegatedWorkspace(pollen: string, substrate: string) {
    const target: WorkspaceTarget = { kind: "delegated-workspace", pollen, substrate };
    setSelectedWorkspaceTarget(target);
    if (!inspectionMatchesTarget(inspection, target)) void inspectDelegated(pollen, substrate);
  }

  function closeWorkspaceDetails() {
    setSelectedWorkspaceTarget(null);
    clearInspection();
    onCloseWorkspaceDetails();
  }

  return (
    <section
      className="page-host lifecycle-page"
      hidden={hidden}
      aria-labelledby={isFruitPage ? "fruit-page-title" : "workspaces-page-title"}
      data-testid={isFruitPage ? "fruit-page" : "workspaces-page"}
    >
      <header className="lifecycle-page-heading">
        <div>
          <p className="page-eyebrow">{isFruitPage ? "Review" : "Retained state"}</p>
          <div className="page-title-row">
            <h1 id={isFruitPage ? "fruit-page-title" : "workspaces-page-title"}>
              {isFruitPage ? "Fruit" : "Plots"}
            </h1>
            <ContextHelpButton
              topic={isFruitPage ? "Fruit" : "Plots"}
              onClick={() => onContextHelp(isFruitPage ? "fruit-review" : "plots")}
            />
          </div>
          <p>
            {isFruitPage
              ? "Review the Stem-reported Git state and manage inventory visibility without changing Git."
              : "Select an execution or delegated workspace to see its latest evidence and available actions."}
          </p>
        </div>
        <button
          type="button"
          className="btn"
          data-testid="refresh-lifecycle-inventory"
          onClick={() => void refresh()}
        >
          Refresh evidence
        </button>
      </header>
      {contextualTopic ? (
        <ContextualHelpPanel
          topicId={contextualTopic}
          relatedTopicIds={isFruitPage
            ? ["fruit-disposition", "unknown-evidence"]
            : ["run-workspaces", "delegated-workspaces", "unknown-evidence", "workspace-actions"]}
          onLearnMore={onLearnMore}
          onClose={onCloseContextHelp}
        />
      ) : null}

      {status === "idle" ? (
        <p className="lifecycle-status" role="status">
          Waiting for the first lifecycle observation from the Stem.
        </p>
      ) : null}
      {lifecycleObservedAt ? (
        <p
          className="lifecycle-freshness"
          data-testid="lifecycle-evidence-freshness"
          role="status"
        >
          Last received from the Stem {formatTimestamp(lifecycleObservedAt)}
          {status === "loading" ? " · refresh in progress; previous evidence is retained" : ""}
          {status === "error" ? " · stale because the latest refresh failed" : ""}
        </p>
      ) : null}
      {status === "loading" ? (
        <p className="lifecycle-status" role="status">
          {inventory
            ? "Refreshing lifecycle evidence. Previously observed information remains visible."
            : "Reading lifecycle evidence from the Stem…"}
        </p>
      ) : null}
      {status === "error" ? (
        <p
          className="lifecycle-unavailable"
          data-testid={inventory ? "lifecycle-stale-inventory" : "lifecycle-request-error"}
          role="alert"
        >
          {inventory
            ? "Lifecycle refresh failed. Showing previously observed information (stale). "
            : "Lifecycle inventory is unavailable. "}
          {error}
        </p>
      ) : null}

      {isFruitPage ? (
        <>
          {fruitOperation ? (
            <div className="lifecycle-operation-feedback" data-testid="fruit-disposition-feedback">
              <p
                className={
                  fruitOperation.phase === "rejected" || fruitOperation.phase === "indeterminate"
                    ? "lifecycle-unavailable"
                    : "lifecycle-notice-ok"
                }
                data-testid="fruit-action-notice"
                data-phase={fruitOperation.phase}
                role={
                  fruitOperation.phase === "rejected" || fruitOperation.phase === "indeterminate"
                    ? "alert"
                    : "status"
                }
              >
                {fruitOperation.message}
              </p>
              {fruitOperation.phase === "indeterminate" ? (
                <button
                  type="button"
                  className="btn"
                  data-testid="reconcile-fruit-disposition"
                  disabled={fruitReconciling}
                  onClick={() => void reconcileFruitDisposition()}
                >
                  {fruitReconciling
                    ? "Checking disposition outcome…"
                    : "Reconcile disposition outcome"}
                </button>
              ) : null}
            </div>
          ) : null}
          {fruitAvailable && inventory?.fruitCounts ? (
            <p className="lifecycle-review-pressure" data-testid="fruit-review-pressure">
              Git review summary: {inventory.fruitCounts.outstanding} awaiting review,{" "}
              {inventory.fruitCounts.unknown} with unknown status, {inventory.fruitCounts.closedUnmerged}{" "}
              closed without merging, {inventory.fruitCounts.merged} merged (
              {inventory.fruitCounts.total} total)
              {status === "error" ? " · stale observation" : ""}
            </p>
          ) : null}
          <div className="lifecycle-filter-bar" role="group" aria-label="Fruit inventory visibility view">
            {(
              [
                { id: "active", label: activeCount === null ? "Active" : `Active (${activeCount})` },
                { id: "archived", label: archivedCount === null ? "Archived" : `Archived (${archivedCount})` },
                { id: "all", label: allCount === null ? "All" : `All (${allCount})` },
              ] as const
            ).map((option) => (
              <button
                key={option.id}
                type="button"
                className={fruitFilter === option.id ? "btn lifecycle-filter-active" : "btn-quiet"}
                aria-pressed={fruitFilter === option.id}
                data-testid={`fruit-view-${option.id}`}
                onClick={() => setFruitFilter(option.id)}
              >
                {option.label}
              </button>
            ))}
          </div>
          {fruitSelection ? (
            <FruitDispositionPanel
              selection={fruitSelection}
              busy={fruitBusy}
              onSubmit={(fruitId, input) => {
                void recordFruitDisposition(fruitId, input).then((ok) => {
                  if (ok) setFruitSelection(null);
                });
              }}
              onClose={() => setFruitSelection(null)}
            />
          ) : null}
        </>
      ) : (
        <>
          {notice ? (
            <p
              className={notice.kind === "error" ? "lifecycle-unavailable" : "lifecycle-notice-ok"}
              data-testid="workspace-action-notice"
              role={notice.kind === "error" ? "alert" : "status"}
            >
              {notice.message}
            </p>
          ) : null}
          {inspecting ? (
            <p className="lifecycle-status" role="status">
              Checking evidence for the selected Plot…
            </p>
          ) : null}
          {inspecting && operationTarget ? (
            <section className="lifecycle-inspect-panel" aria-label="Plot details loading" data-testid="workspace-inspection-loading">
              <div className="lifecycle-detail-heading">
                <h2>Checking {workspaceTargetLabel(operationTarget)}</h2>
                <button type="button" className="lifecycle-close" onClick={closeWorkspaceDetails} aria-label="Close Plot details">×</button>
              </div>
              <p className="lifecycle-freshness">The previous selection is cleared while fresh evidence for this exact Plot is checked.</p>
            </section>
          ) : null}
          {inspection ? (
            <WorkspaceInspectionPanel
              inspection={inspection}
              observedAt={inspectionObservedAt}
              busy={busy || inspecting}
              onRefresh={() => {
                if (inspection.kind === "run-workspace") {
                  void inspectRun(inspection.allocationRunId);
                } else {
                  void inspectDelegated(inspection.pollen, inspection.substrate);
                }
              }}
              onReconcile={(id) => void reconcileRun(id)}
              onDeleteRun={(id, expected) => void abandonRun(id, expected)}
              onDeleteDelegated={(pollen, substrate, expected) =>
                void abandonDelegated(pollen, substrate, expected)
              }
              onClose={closeWorkspaceDetails}
            />
          ) : null}
        </>
      )}

      {status !== "error" || inventory ? (
        <div className="lifecycle-section-grid">
          {pageSections.map((section) => (
            <section
              className="lifecycle-section"
              key={section.source}
              aria-label={section.title}
              data-testid={`lifecycle-section-${section.source}`}
            >
              <div className="lifecycle-section-heading">
                {section.source !== "fruit" ? <h2>{section.title}</h2> : null}
                {section.source === "run-workspace" &&
                sourceStatus(inventory, section.source).state === "available" &&
                inventory?.runWorkspaces != null ? (
                  <span>{inventory.runWorkspaces.length} reported</span>
                ) : null}
                {section.source === "delegated-workspace" &&
                sourceStatus(inventory, section.source).state === "available" &&
                inventory?.delegatedWorkspaces != null ? (
                  <span>{inventory.delegatedWorkspaces.length} reported</span>
                ) : null}
                {section.source === "fruit" && fruitAvailable ? (
                  <span>{inventory?.fruit?.length ?? 0} reported</span>
                ) : null}
              </div>
              <div className="lifecycle-list">
                <SectionRows
                  source={section.source}
                  inventory={inventory}
                  busy={section.source === "fruit" ? busy || fruitBusy : busy}
                  fruitFilter={fruitFilter}
                  focusFruitId={focusFruitId}
                  runsBySession={runsBySession}
                  onReviewFruit={onReviewFruit}
                  selectedWorkspaceTarget={selectedWorkspaceTarget}
                  onSelectFruitDisposition={(item, action) => {
                    if (!item.fruitId) return;
                    setFruitSelection({
                      fruitId: item.fruitId,
                      action,
                      item,
                      expected: fruitExpectedSnapshot(item),
                    });
                  }}
                  onSelectRun={selectRunWorkspace}
                  onSelectDelegated={selectDelegatedWorkspace}
                />
              </div>
            </section>
          ))}
        </div>
      ) : null}
    </section>
  );
}
