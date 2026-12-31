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
} from "../lib/types";
import { ContextHelpButton, ContextualHelpPanel, type DocumentationTarget } from "./DocumentationLibrary";

const sections = [
  { source: "fruit", title: "Fruit", empty: "No Fruit entries were reported." },
  {
    source: "run-workspace",
    title: "RunWorkspaces",
    empty: "No RunWorkspace entries were reported.",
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

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <>
      <dt>{label}</dt>
      <dd>{value}</dd>
    </>
  );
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
  onSelectDisposition,
}: {
  item: FruitInventoryItem;
  busy: boolean;
  focused: boolean;
  onSelectDisposition: (item: FruitInventoryItem, action: "keep" | "archive") => void;
}) {
  const canMutate = Boolean(item.fruitId && item.disposition && item.visibility);
  const event = item.dispositionEvent;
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
            {item.branch || "Branch not reported"} · Git review {item.reviewState}
          </p>
        </div>
        <span className={`review-pill review-${item.reviewState}`}>{item.reviewState}</span>
      </div>
      <p className="lifecycle-row-reason">
        {item.disposition === "unreviewed"
          ? "This claim remains active for Botanist review."
          : item.visibility === "archived"
            ? "This claim is archived from the active inventory and remains available in the Archived and All views."
            : item.disposition === "keep"
              ? "This claim is kept in the active inventory."
              : "The Stem did not report a disposition or visibility reason."}
      </p>
      <details className="lifecycle-technical">
        <summary>Review evidence and technical details</summary>
        <dl className="lifecycle-facts">
          {item.fruitId ? <Fact label="Fruit ID" value={item.fruitId} /> : null}
          <Fact label="Producer" value={`${item.producerKind} ${item.producerIdentity}`.trim()} />
          <Fact label="Repository" value={item.repository || "unreported"} />
          <Fact label="Branch" value={item.branch} />
          <Fact label="Commit" value={item.commit} />
          <Fact label="Git review" value={item.reviewState} />
          {item.unknownReason ? <Fact label="Unknown" value={item.unknownReason} /> : null}
          {item.pullRequest ? <Fact label="Pull request" value={`#${item.pullRequest}`} /> : null}
          {item.disposition ? <Fact label="Disposition" value={item.disposition} /> : null}
          {item.visibility ? <Fact label="Visibility" value={item.visibility} /> : null}
          {event ? (
            <>
              <Fact label="Recorded at" value={event.recordedAt} />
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
      {canMutate ? (
        <div className="lifecycle-actions">
          {item.visibility !== "archived" ? (
            <button
              type="button"
              className="btn"
              disabled={busy}
              data-testid={`archive-fruit-${item.fruitId}`}
              onClick={() => onSelectDisposition(item, "archive")}
            >
              Archive
            </button>
          ) : null}
          {item.visibility === "archived" || item.disposition === "unreviewed" ? (
            <button
              type="button"
              className="btn"
              disabled={busy}
              data-testid={`keep-fruit-${item.fruitId}`}
              onClick={() => onSelectDisposition(item, "keep")}
            >
              {item.visibility === "archived" ? "Restore (keep)" : "Keep"}
            </button>
          ) : null}
        </div>
      ) : null}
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
      <h2>{action === "archive" ? "Archive Fruit claim" : "Keep Fruit claim"}</h2>
      <dl className="lifecycle-facts">
        <Fact label="Fruit ID" value={fruitId} />
        <Fact label="Producer" value={`${expected.producerKind} ${expected.producerIdentity}`.trim()} />
        <Fact label="Repository" value={expected.repository || "unreported"} />
        <Fact label="Branch" value={expected.branch} />
        <Fact label="Commit" value={expected.commit} />
        <Fact label="Git review" value={expected.reviewState} />
        {expected.unknownReason ? <Fact label="Unknown" value={expected.unknownReason} /> : null}
        <Fact label="Current disposition" value={expected.disposition} />
        <Fact label="Current visibility" value={expected.visibility} />
        <Fact label="Last event" value={String(expected.lastEventId)} />
        <Fact label="Target disposition" value={action} />
      </dl>
      <p className="lifecycle-consequences">
        {action === "archive"
          ? "Consequences: archiving changes inventory visibility to archived only. It does not change Git review state, and it does not delete or modify Git refs, commits, pull requests, workspaces, the original Fruit claim, provenance, or prior audit history. Archived Fruit remains discoverable in the Archived and All views and can be restored with Keep."
          : "Consequences: recording Keep sets disposition to keep and visibility to active (restoring archived Fruit to active inventory). It does not accept, merge, or modify any Git ref, commit, pull request, or workspace."}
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
        <span>I confirm this exact Fruit target and its consequences.</span>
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
          {action === "archive" ? "Confirm archive" : "Confirm keep"}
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
  focused,
  onInspect,
}: {
  item: LifecycleRunWorkspace;
  busy: boolean;
  focused: boolean;
  onInspect: (allocationRunId: string) => void;
}) {
  const canInspect = Boolean(item.allocationRunId && !item.historical);
  return (
    <article
      className="lifecycle-row"
      data-testid="lifecycle-run-workspace-row"
      data-activity-target={focused ? "true" : undefined}
      aria-current={focused ? "location" : undefined}
      tabIndex={focused ? -1 : undefined}
    >
      <dl className="lifecycle-facts">
        <Fact label="Allocation" value={item.allocationRunId || "unreported"} />
        <Fact label="Repository" value={item.repository} />
        <Fact label="Branch" value={item.branch} />
        <Fact label="Ownership" value={item.ownershipState} />
        <Fact label="Clean" value={item.cleanKnown ? String(item.clean) : "unknown"} />
        <Fact label="Reported reclaimable" value={String(item.autoReconcileable)} />
        <Fact label="Reason" value={item.reason} />
      </dl>
      {canInspect ? (
        <div className="lifecycle-actions">
          <button
            type="button"
            className="btn-ghost"
            disabled={busy}
            data-testid={`inspect-run-workspace-${item.allocationRunId}`}
            onClick={() => onInspect(item.allocationRunId!)}
          >
            Inspect
          </button>
        </div>
      ) : null}
    </article>
  );
}

function DelegatedRow({
  item,
  busy,
  focused,
  onInspect,
}: {
  item: LifecycleDelegatedWorkspace;
  busy: boolean;
  focused: boolean;
  onInspect: (pollen: string, substrate: string) => void;
}) {
  const canInspect = Boolean(item.pollen && item.substrate);
  return (
    <article
      className="lifecycle-row"
      data-testid="lifecycle-delegated-row"
      data-activity-target={focused ? "true" : undefined}
      aria-current={focused ? "location" : undefined}
      tabIndex={focused ? -1 : undefined}
    >
      <dl className="lifecycle-facts">
        <Fact label="Pollen" value={item.pollen || "unreported"} />
        <Fact label="Substrate" value={item.substrate || "unreported"} />
        <Fact label="Repository" value={item.repository || "unreported"} />
        <Fact label="Branch" value={item.currentBranch || "unreported"} />
        <Fact label="Verified" value={String(item.workspaceVerified)} />
        <Fact label="Reported reclaimable" value={String(item.autoReclaimable)} />
        <Fact label="Fruit" value={item.fruitState || "unreported"} />
        <Fact label="Reason" value={item.reason} />
      </dl>
      {canInspect ? (
        <div className="lifecycle-actions">
          <button
            type="button"
            className="btn-ghost"
            disabled={busy}
            data-testid={`inspect-delegated-workspace-${item.substrate}-${item.pollen}`}
            onClick={() => onInspect(item.pollen, item.substrate)}
          >
            Inspect
          </button>
        </div>
      ) : null}
    </article>
  );
}

function WorkspaceInspectionPanel({
  inspection,
  busy,
  onReinspect,
  onReconcile,
  onAbandonRun,
  onAbandonDelegated,
  onClose,
}: {
  inspection: WorkspaceInspection;
  busy: boolean;
  onReinspect: () => void;
  onReconcile: (allocationRunId: string) => void;
  onAbandonRun: (allocationRunId: string, expected: LifecycleRunWorkspace) => void;
  onAbandonDelegated: (
    pollen: string,
    substrate: string,
    expected: LifecycleDelegatedWorkspace,
  ) => void;
  onClose: () => void;
}) {
  const [confirmed, setConfirmed] = useState(false);

  useEffect(() => {
    setConfirmed(false);
  }, [inspection]);

  if (inspection.kind === "run-workspace") {
    const { report, allocationRunId } = inspection;
    const cleanAllowed =
      report.cleanKnown &&
      report.clean &&
      !report.historical &&
      Boolean(report.allocationRunId) &&
      report.historyState !== "contradictory";
    const blockedReason = !report.cleanKnown
      ? "The Stem refuses Greenhouse abandonment when workspace cleanliness cannot be established."
      : !report.clean
        ? "The Stem refuses Greenhouse abandonment for dirty workspaces."
        : report.historical || !report.allocationRunId || report.historyState === "contradictory"
          ? "Exact non-contradictory allocation evidence is required before abandonment."
          : null;

    return (
      <section
        className="lifecycle-inspect-panel"
        aria-label="Workspace inspection and confirmation"
        data-testid="workspace-inspection-panel"
      >
        <h2>RunWorkspace inspection</h2>
        <dl className="lifecycle-facts">
          <Fact label="Allocation" value={report.allocationRunId || allocationRunId} />
          <Fact label="Repository" value={report.repository} />
          <Fact label="Path" value={report.path || "unreported"} />
          <Fact label="Branch" value={report.branch} />
          <Fact label="Head" value={report.headKnown ? report.head || "unreported" : "unknown"} />
          <Fact label="Ownership" value={report.ownershipState} />
          <Fact label="History" value={report.historyState || "unreported"} />
          <Fact label="Clean" value={report.cleanKnown ? String(report.clean) : "unknown"} />
          <Fact
            label="Unique commits"
            value={report.uniqueCommitsKnown ? String(report.uniqueCommits ?? 0) : "unknown"}
          />
          {report.fruitBranch ? <Fact label="Fruit branch" value={report.fruitBranch} /> : null}
          {report.fruitCommit ? <Fact label="Fruit commit" value={report.fruitCommit} /> : null}
          <Fact label="Reported reclaimable" value={String(report.autoReconcileable)} />
          <Fact label="Reason" value={report.reason} />
        </dl>
        <p className="lifecycle-consequences">
          Consequences: removing this linked worktree leaves any branch carrying committed Fruit
          preserved for review. No Fruit archival or remote Git ref deletion occurs. Reconcile
          removes state only if Core proves it clean and terminal; abandon requires fresh
          evidence and a clean workspace verified under the Stem lock.
        </p>
        {blockedReason ? (
          <p className="lifecycle-unavailable" data-testid="workspace-abandon-blocked" role="status">
            {blockedReason}
          </p>
        ) : null}
        <label className="lifecycle-confirm-label">
          <input
            type="checkbox"
            data-testid="workspace-confirm-checkbox"
            checked={confirmed}
            disabled={busy || (!cleanAllowed && !report.autoReconcileable)}
            onChange={(event) => setConfirmed(event.target.checked)}
          />
          <span>I confirm this exact target and its consequences.</span>
        </label>
        <div className="lifecycle-actions">
          <button type="button" className="btn-ghost" disabled={busy} onClick={onReinspect}>
            Re-inspect
          </button>
          {report.autoReconcileable ? (
            <button
              type="button"
              className="btn-ghost"
              data-testid="confirm-reconcile-workspace"
              disabled={busy || !confirmed}
              onClick={() => onReconcile(allocationRunId)}
            >
              Reconcile workspace
            </button>
          ) : null}
          <button
            type="button"
            className="btn-ghost"
            data-testid="confirm-abandon-workspace"
            disabled={busy || !cleanAllowed || !confirmed}
            onClick={() => onAbandonRun(allocationRunId, report)}
          >
            Abandon workspace
          </button>
          <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>
            Cancel
          </button>
        </div>
      </section>
    );
  }

  const { report, pollen, substrate } = inspection;
  const cleanAllowed = report.workspaceVerified && report.cleanKnown && report.clean;
  const blockedReason = !report.workspaceVerified
    ? "The Stem refuses abandonment when delegated workspace identity cannot be verified."
    : !report.cleanKnown
      ? "The Stem refuses Greenhouse abandonment when workspace cleanliness cannot be established."
      : !report.clean
        ? "The Stem refuses Greenhouse abandonment for dirty workspaces."
        : null;

  return (
    <section
      className="lifecycle-inspect-panel"
      aria-label="Workspace inspection and confirmation"
      data-testid="workspace-inspection-panel"
    >
      <h2>Delegated workspace inspection</h2>
      <dl className="lifecycle-facts">
        <Fact label="Pollen" value={report.pollen || pollen} />
        <Fact label="Substrate" value={report.substrate || substrate} />
        <Fact label="Repository" value={report.repository || "unreported"} />
        <Fact label="Path" value={report.path || "unreported"} />
        <Fact label="Branch" value={report.currentBranch || "unreported"} />
        <Fact label="Head" value={report.head || "unreported"} />
        <Fact label="Verified" value={String(report.workspaceVerified)} />
        <Fact label="Branch owned" value={String(report.branchOwned)} />
        <Fact label="Clean" value={report.cleanKnown ? String(report.clean) : "unknown"} />
        <Fact
          label="Unique work"
          value={report.uniqueWorkKnown ? String(report.uniqueWork ?? false) : "unknown"}
        />
        <Fact label="Fruit" value={report.fruitState || "unreported"} />
        <Fact label="Reported reclaimable" value={String(report.autoReclaimable)} />
        <Fact label="Reason" value={report.reason} />
      </dl>
      <p className="lifecycle-consequences">
        Consequences: abandoning removes only this exact linked worktree after the Stem verifies
        it is clean and unchanged under lock. Unowned, open, closed-unmerged, unverified, or
        unique-work branches remain preserved for review. No Fruit archival or remote Git ref
        deletion occurs.
      </p>
      {blockedReason ? (
        <p className="lifecycle-unavailable" data-testid="workspace-abandon-blocked" role="status">
          {blockedReason}
        </p>
      ) : null}
      <label className="lifecycle-confirm-label">
        <input
          type="checkbox"
          data-testid="workspace-confirm-checkbox"
          checked={confirmed}
          disabled={busy || !cleanAllowed}
          onChange={(event) => setConfirmed(event.target.checked)}
        />
        <span>I confirm this exact target and its consequences.</span>
      </label>
      <div className="lifecycle-actions">
        <button type="button" className="btn-ghost" disabled={busy} onClick={onReinspect}>
          Re-inspect
        </button>
        <button
          type="button"
          className="btn-ghost"
          data-testid="confirm-abandon-workspace"
          disabled={busy || !cleanAllowed || !confirmed}
          onClick={() => onAbandonDelegated(pollen, substrate, report)}
        >
          Abandon workspace
        </button>
        <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>
          Cancel
        </button>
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
  onSelectFruitDisposition,
  onInspectRun,
  onInspectDelegated,
  focusWorkspaceTarget,
}: {
  source: (typeof sections)[number]["source"];
  inventory: LifecycleInventory | null;
  busy: boolean;
  fruitFilter: FruitVisibilityFilter;
  focusFruitId: string | null;
  onSelectFruitDisposition: (item: FruitInventoryItem, action: "keep" | "archive") => void;
  onInspectRun: (allocationRunId: string) => void;
  onInspectDelegated: (pollen: string, substrate: string) => void;
  focusWorkspaceTarget: WorkspaceTarget | null;
}) {
  const status = sourceStatus(inventory, source);
  if (status.state !== "available") {
    return (
      <p className="lifecycle-unavailable" data-testid={`lifecycle-unavailable-${source}`} role="status">
        {source} evidence is unavailable. {status.reason}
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
        onSelectDisposition={onSelectFruitDisposition}
      />
    ));
  }
  if (source === "run-workspace") {
    const items = inventory?.runWorkspaces;
    if (items == null) {
      return (
        <p className="lifecycle-unavailable" data-testid="lifecycle-unavailable-run-workspace" role="status">
          run-workspace evidence is unavailable. entries were not reported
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
        focused={
          focusWorkspaceTarget?.kind === "run-workspace" &&
          focusWorkspaceTarget.allocationRunId === item.allocationRunId
        }
        onInspect={onInspectRun}
      />
    ));
  }
  const items = inventory?.delegatedWorkspaces;
  if (items == null) {
    return (
      <p className="lifecycle-unavailable" data-testid="lifecycle-unavailable-delegated-workspace" role="status">
        delegated-workspace evidence is unavailable. entries were not reported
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
      focused={
        focusWorkspaceTarget?.kind === "delegated-workspace" &&
        focusWorkspaceTarget.pollen === item.pollen &&
        focusWorkspaceTarget.substrate === item.substrate
      }
      onInspect={onInspectDelegated}
    />
  ));
}

export function LifecycleInventory({
  view,
  hidden = false,
  focusFruitId = null,
  focusWorkspaceTarget = null,
  contextualTopic = null,
  onContextHelp,
  onCloseContextHelp,
  onLearnMore,
}: {
  view: "fruit" | "workspaces";
  hidden?: boolean;
  focusFruitId?: string | null;
  focusWorkspaceTarget?: WorkspaceTarget | null;
  contextualTopic?: string | null;
  onContextHelp: (topicId: string) => void;
  onCloseContextHelp: () => void;
  onLearnMore: (target: DocumentationTarget) => void;
}) {
  const inventory = useStem((state) => state.lifecycleInventory);
  const status = useStem((state) => state.lifecycleStatus);
  const error = useStem((state) => state.lifecycleError);
  const refresh = useStem((state) => state.loadLifecycleInventory);
  const inspection = useStem((state) => state.workspaceInspection);
  const inspecting = useStem((state) => state.workspaceInspecting);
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

  const previousFruitOperation = useRef<{ phase: string; fruitId: string } | null>(null);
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
    const target = document.querySelector<HTMLElement>(
      '.lifecycle-row[data-activity-target="true"]',
    );
    if (!target) return;
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: "center", behavior: "auto" });
  }, [focusWorkspaceTarget, hidden, isFruitPage, inventory]);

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
              : "Inspect distinct RunWorkspaces and delegated workspaces using the Stem's reported evidence."}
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
              All claims review pressure: {inventory.fruitCounts.outstanding} outstanding,{" "}
              {inventory.fruitCounts.unknown} unknown, {inventory.fruitCounts.closedUnmerged}{" "}
              closed-unmerged, {inventory.fruitCounts.merged} merged (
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
              Inspecting the exact workspace evidence…
            </p>
          ) : null}
          {inspection ? (
            <WorkspaceInspectionPanel
              inspection={inspection}
              busy={busy || inspecting}
              onReinspect={() => {
                if (inspection.kind === "run-workspace") {
                  void inspectRun(inspection.allocationRunId);
                } else {
                  void inspectDelegated(inspection.pollen, inspection.substrate);
                }
              }}
              onReconcile={(id) => void reconcileRun(id)}
              onAbandonRun={(id, expected) => void abandonRun(id, expected)}
              onAbandonDelegated={(pollen, substrate, expected) =>
                void abandonDelegated(pollen, substrate, expected)
              }
              onClose={clearInspection}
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
                <h2>{section.title}</h2>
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
                  busy={busy || inspecting || fruitBusy}
                  fruitFilter={fruitFilter}
                  focusFruitId={focusFruitId}
                  focusWorkspaceTarget={focusWorkspaceTarget}
                  onSelectFruitDisposition={(item, action) => {
                    if (!item.fruitId) return;
                    setFruitSelection({
                      fruitId: item.fruitId,
                      action,
                      item,
                      expected: fruitExpectedSnapshot(item),
                    });
                  }}
                  onInspectRun={(id) => void inspectRun(id)}
                  onInspectDelegated={(pollen, substrate) =>
                    void inspectDelegated(pollen, substrate)
                  }
                />
              </div>
            </section>
          ))}
        </div>
      ) : null}
    </section>
  );
}
