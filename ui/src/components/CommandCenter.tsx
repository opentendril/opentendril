import { useEffect, useState } from "react";
import { useStem, type WorkspaceTarget } from "../state/store";
import { useConnection } from "../state/connection";
import { SessionRail } from "./SessionRail";
import { GardenCanvas } from "./Garden/GardenCanvas";
import { EventTicker } from "./EventTicker";
import { ChatPanel } from "./ChatPanel";
import { DrilldownDrawer } from "./DrilldownDrawer";
import { SeedOutputReview } from "./SeedOutputReview";
import { LifecycleInventory } from "./LifecycleInventory";
import { ActivityCenter } from "./PendingConfirmations";
import type { FruitInventoryItem, SproutRun } from "../lib/types";
import { TendrilMark } from "./TendrilMark";
import { HomeDashboard } from "./HomeDashboard";
import { ContextHelpButton, ContextualHelpPanel, DocumentationLibrary, type DocumentationTarget } from "./DocumentationLibrary";

type ViewPage = "home" | "work" | "fruit" | "workspaces";
type PrimaryPage = ViewPage | "help";

const navigation: Array<{ id: PrimaryPage; label: string }> = [
  { id: "home", label: "Canopy" },
  { id: "work", label: "Cultivation" },
  { id: "fruit", label: "Fruit" },
  { id: "workspaces", label: "Plots" },
  { id: "help", label: "Help" },
];

export function CommandCenter() {
  const boot = useStem((state) => state.boot);
  const shutdown = useStem((state) => state.shutdown);
  const wsStatus = useStem((state) => state.wsStatus);
  const hydration = useStem((state) => state.hydration);
  const hydrationError = useStem((state) => state.hydrationError);
  const drilldown = useStem((state) => state.drilldown);
  const seedReviewPhytomerId = useStem((state) => state.seedReviewPhytomerId);
  const activeSessionId = useStem((state) => state.activeSessionId);
  const runsBySession = useStem((state) => state.runsBySession);
  const seedRunByPhytomer = useStem((state) => state.seedRunByPhytomer);
  const openDrilldown = useStem((state) => state.openDrilldown);
  const openSeedReview = useStem((state) => state.openSeedReview);
  const closeDrilldown = useStem((state) => state.closeDrilldown);
  const operatorName = useConnection((state) => state.operatorName);
  const resetConnection = useConnection((state) => state.reset);
  const [page, setPage] = useState<PrimaryPage>("home");
  const [workVisited, setWorkVisited] = useState(false);
  const [fruitFocusId, setFruitFocusId] = useState<string | null>(null);
  const [workspaceFocusTarget, setWorkspaceFocusTarget] = useState<WorkspaceTarget | null>(null);
  const [helpReturnPage, setHelpReturnPage] = useState<ViewPage>("home");
  const [helpTarget, setHelpTarget] = useState<DocumentationTarget>({ documentId: "about" });
  const [contextHelp, setContextHelp] = useState<{ page: ViewPage; topicId: string } | null>(null);

  useEffect(() => {
    boot();
    return shutdown;
  }, [boot, shutdown]);

  const connLabel =
    wsStatus === "open"
      ? "EventBus live"
      : wsStatus === "connecting"
        ? "Reaching Stem…"
        : "EventBus reconnecting";

  function navigate(next: ViewPage) {
    setPage(next);
    if (next === "work") setWorkVisited(true);
  }

  function openDocumentation(target: DocumentationTarget = { documentId: "about" }) {
    if (page !== "help") setHelpReturnPage(page);
    setHelpTarget(target);
    setPage("help");
  }

  function openContextHelp(topicId: string) {
    if (page === "help") return;
    setContextHelp({ page, topicId });
  }

  function closeContextHelp() {
    setContextHelp(null);
  }

  function closeDocumentation() {
    setPage(helpReturnPage);
  }

  function openSessionReview(sessionId: string) {
    if (sessionId === activeSessionId) {
      closeDrilldown();
      navigate("work");
      return;
    }
    const seed = seedRunByPhytomer[sessionId];
    if (seed?.handle) {
      openSeedReview(sessionId, seed.handle);
      navigate("work");
      return;
    }
    const latestRun = [...(runsBySession[sessionId] ?? [])]
      .sort((left, right) => {
        const leftTime = Date.parse(left.startedAt);
        const rightTime = Date.parse(right.startedAt);
        return (
          (Number.isFinite(rightTime) ? rightTime : 0) -
          (Number.isFinite(leftTime) ? leftTime : 0)
        );
      })[0];
    if (latestRun) {
      openDrilldown({ ...latestRun, sessionId: latestRun.sessionId ?? sessionId });
      navigate("work");
    }
  }

  function openFruitEntry(fruitId: string) {
    setFruitFocusId(fruitId);
    navigate("fruit");
  }

  function openWorkspaceEntry(target: WorkspaceTarget) {
    setWorkspaceFocusTarget(target);
    navigate("workspaces");
  }

  function openFruitReview(item: FruitInventoryItem) {
    if (item.producerKind === "seed" && item.phytomerId && item.producerIdentity.trim()) {
      openSeedReview(item.phytomerId, item.producerIdentity);
      navigate("work");
      return;
    }
    if (item.producerKind !== "sprout") return;
    const matches = Object.values(runsBySession)
      .flat()
      .filter((run: SproutRun) => run.runId === item.producerIdentity);
    if (matches.length !== 1) return;
    openDrilldown(matches[0]);
    navigate("work");
  }

  const reviewing = Boolean(drilldown || seedReviewPhytomerId);

  return (
    <div
      className={page === "work" && reviewing ? "greenhouse-shell reviewing" : "greenhouse-shell"}
    >
      <aside className="greenhouse-sidebar">
        <div className="app-brand">
          <TendrilMark className="brand-mark" />
          <span className="brand-name">
            Open<em>Tendril</em>
          </span>
        </div>
        <nav className="primary-nav" aria-label="Primary navigation">
          {navigation.map((item) => (
            <button
              key={item.id}
              type="button"
              title={"Open " + item.label}
              aria-current={page === item.id ? "page" : undefined}
              onClick={() => item.id === "help" ? openDocumentation() : navigate(item.id)}
            >
              {item.label}
            </button>
          ))}
        </nav>
      </aside>

      <header className="greenhouse-topbar">
        <div className="topbar-connection">
          <span className={`conn-dot ${wsStatus}`} aria-hidden="true" />
          <strong>Stem</strong>
          <span className="connection-label">{connLabel}</span>
          {hydration === "error" && hydrationError ? (
            <span className="topbar-error" role="status">
              History unavailable: {hydrationError}
            </span>
          ) : null}
        </div>
        <ActivityCenter
          currentPage={page}
          onNavigate={navigate}
          onOpenFruit={openFruitEntry}
          onOpenWorkspace={openWorkspaceEntry}
        />
        <div className="topbar-account">
          {operatorName ? <span>{operatorName}</span> : null}
          <button
            className="btn-ghost"
            onClick={() => {
              shutdown();
              resetConnection();
            }}
            title="Forget this Stem and return to onboarding"
          >
            Uproot
          </button>
        </div>
      </header>

      <main className="primary-stage">
        <div className="primary-content">
          <div className="page-host home-host" hidden={page !== "home"}>
            <HomeDashboard
              onNavigate={navigate}
              onOpenSession={openSessionReview}
              onOpenFruit={openFruitEntry}
              onOpenWorkspace={openWorkspaceEntry}
              contextualHelpOpen={contextHelp?.page === "home"}
              onContextHelp={() => openContextHelp("canopy")}
              onCloseContextHelp={closeContextHelp}
              onLearnMore={openDocumentation}
            />
          </div>

          {workVisited ? (
            <section className="page-host work-host" hidden={page !== "work"} aria-label="Cultivation">
              <header className="work-page-heading">
                <div>
                  <p className="page-eyebrow">Observe and continue</p>
                  <div className="page-title-row">
                    <h1>Cultivation</h1>
                    <ContextHelpButton topic="Cultivation" onClick={() => openContextHelp("cultivation")} />
                  </div>
                  <p>
                    The active Phytomer for new work stays independent from any historical Sprout
                    run selected for review.
                  </p>
                </div>
              </header>
              {contextHelp?.page === "work" ? (
                <ContextualHelpPanel
                  topicId={contextHelp.topicId}
                  onLearnMore={openDocumentation}
                  onClose={closeContextHelp}
                />
              ) : null}
              <div className="work-layout">
                <SessionRail />
                <ChatPanel />
                <section className="work-evidence-zone" aria-label="Engineering evidence and activity" data-testid="work-evidence-zone">
                  {drilldown ? (
                    <DrilldownDrawer onOpenFruit={openFruitEntry} />
                  ) : seedReviewPhytomerId ? (
                    <SeedOutputReview onOpenFruit={openFruitEntry} />
                  ) : (
                    <EventTicker />
                  )}
                  <details className="garden-secondary" data-testid="garden-secondary">
                    <summary>Garden visualization</summary>
                    <GardenCanvas />
                  </details>
                </section>
              </div>
            </section>
          ) : null}

          <LifecycleInventory
            view={page === "fruit" ? "fruit" : "workspaces"}
            hidden={page !== "fruit" && page !== "workspaces"}
            focusFruitId={fruitFocusId}
            focusWorkspaceTarget={workspaceFocusTarget}
            onReviewFruit={openFruitReview}
            onCloseWorkspaceDetails={() => setWorkspaceFocusTarget(null)}
            contextualTopic={contextHelp?.page === page ? contextHelp.topicId : null}
            onContextHelp={openContextHelp}
            onCloseContextHelp={closeContextHelp}
            onLearnMore={openDocumentation}
          />
          {page === "help" ? (
            <DocumentationLibrary
              initialDocumentId={helpTarget.documentId}
              initialSection={helpTarget.section}
              onClose={closeDocumentation}
            />
          ) : null}
        </div>
      </main>

      {hydration === "hydrating" ? (
        <div className="hydrating-veil">
          <span className="frond" style={{ display: "inline-block" }} aria-hidden="true">
            🌱
          </span>
          Reading observed work…
        </div>
      ) : null}
    </div>
  );
}
