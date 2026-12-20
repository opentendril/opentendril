import { useEffect, useState } from "react";
import { useStem, type WorkspaceInspection } from "../state/store";
import type {
  FruitInventoryItem,
  LifecycleDelegatedWorkspace,
  LifecycleInventory,
  LifecycleRunWorkspace,
  LifecycleSourceStatus,
} from "../lib/types";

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

function FruitRow({ item }: { item: FruitInventoryItem }) {
  return (
    <article className="lifecycle-row" data-testid="lifecycle-fruit-row">
      <dl className="lifecycle-facts">
        <Fact label="Producer" value={`${item.producerKind} ${item.producerIdentity}`.trim()} />
        <Fact label="Repository" value={item.repository} />
        <Fact label="Branch" value={item.branch} />
        <Fact label="Commit" value={item.commit} />
        <Fact label="Review" value={item.reviewState} />
        {item.unknownReason ? <Fact label="Unknown" value={item.unknownReason} /> : null}
      </dl>
    </article>
  );
}

function RunWorkspaceRow({
  item,
  busy,
  onInspect,
}: {
  item: LifecycleRunWorkspace;
  busy: boolean;
  onInspect: (allocationRunId: string) => void;
}) {
  const canInspect = Boolean(item.allocationRunId && !item.historical);
  return (
    <article className="lifecycle-row" data-testid="lifecycle-run-workspace-row">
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
  onInspect,
}: {
  item: LifecycleDelegatedWorkspace;
  busy: boolean;
  onInspect: (pollen: string, substrate: string) => void;
}) {
  const canInspect = Boolean(item.pollen && item.substrate);
  return (
    <article className="lifecycle-row" data-testid="lifecycle-delegated-row">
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

function SectionRows({
  source,
  inventory,
  busy,
  onInspectRun,
  onInspectDelegated,
}: {
  source: (typeof sections)[number]["source"];
  inventory: LifecycleInventory | null;
  busy: boolean;
  onInspectRun: (allocationRunId: string) => void;
  onInspectDelegated: (pollen: string, substrate: string) => void;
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
    return items.map((item) => (
      <FruitRow key={`${item.producerKind}:${item.producerIdentity}:${item.commit}`} item={item} />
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
      onInspect={onInspectDelegated}
    />
  ));
}

export function LifecycleInventory() {
  const inventory = useStem((s) => s.lifecycleInventory);
  const status = useStem((s) => s.lifecycleStatus);
  const error = useStem((s) => s.lifecycleError);
  const refresh = useStem((s) => s.loadLifecycleInventory);
  const inspection = useStem((s) => s.workspaceInspection);
  const inspecting = useStem((s) => s.workspaceInspecting);
  const busy = useStem((s) => s.workspaceActionBusy);
  const notice = useStem((s) => s.workspaceNotice);
  const inspectRun = useStem((s) => s.inspectRunWorkspace);
  const reconcileRun = useStem((s) => s.reconcileRunWorkspace);
  const abandonRun = useStem((s) => s.abandonRunWorkspace);
  const inspectDelegated = useStem((s) => s.inspectDelegatedWorkspace);
  const abandonDelegated = useStem((s) => s.abandonDelegatedWorkspace);
  const clearInspection = useStem((s) => s.clearWorkspaceInspection);
  const [open, setOpen] = useState(false);

  return (
    <div className="lifecycle-attention">
      <button
        type="button"
        className="lifecycle-toggle"
        data-testid="lifecycle-toggle"
        aria-expanded={open}
        aria-controls="lifecycle-inventory-panel"
        onClick={() => setOpen((current) => !current)}
      >
        Retained state
      </button>
      {open ? (
        <div
          className="lifecycle-panel glass"
          id="lifecycle-inventory-panel"
          role="region"
          aria-label="Retained workspaces and Fruit"
          data-testid="lifecycle-panel"
        >
          <button type="button" className="btn-ghost" onClick={() => void refresh()}>
            Refresh retained state
          </button>
          {notice ? (
            <p
              className={
                notice.kind === "error" ? "lifecycle-unavailable" : "lifecycle-notice-ok"
              }
              data-testid="workspace-action-notice"
              role={notice.kind === "error" ? "alert" : "status"}
            >
              {notice.message}
            </p>
          ) : null}
          {inspecting ? (
            <p className="lifecycle-consequences" role="status">
              Inspecting workspace evidence...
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
          {status === "error" ? (
            <p className="lifecycle-unavailable" data-testid="lifecycle-request-error" role="alert">
              Lifecycle inventory is unavailable. {error}
            </p>
          ) : (
            <>
              <section aria-label="Release availability" data-testid="release-availability">
                <h2>Release availability</h2>
                {inventory?.release ? (
                  <article className="lifecycle-row">
                    <dl className="lifecycle-facts">
                      <Fact label="Installed" value={inventory.release.installedVersion || "unreported"} />
                      <Fact label="Latest stable" value={inventory.release.availableVersion || "unavailable"} />
                      <Fact label="Discovery" value={inventory.release.state} />
                      <Fact label="Last successful check" value={inventory.release.lastSuccessfulCheck || "never"} />
                      {inventory.release.diagnostic ? <Fact label="Diagnostic" value={inventory.release.diagnostic} /> : null}
                    </dl>
                  </article>
                ) : (
                  <p className="lifecycle-unavailable" role="status">
                    Release availability is not reported by this Stem.
                  </p>
                )}
              </section>
              {sections.map((section) => (
                <section key={section.source} aria-label={section.title}>
                  <h2>{section.title}</h2>
                  <SectionRows
                    source={section.source}
                    inventory={inventory}
                    busy={busy || inspecting}
                    onInspectRun={(id) => void inspectRun(id)}
                    onInspectDelegated={(pollen, substrate) => void inspectDelegated(pollen, substrate)}
                  />
                </section>
              ))}
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}
