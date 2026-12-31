import { useEffect, useState } from "react";
import { useStem } from "../state/store";
import { useConnection } from "../state/connection";
import { SessionRail } from "./SessionRail";
import { GardenCanvas } from "./Garden/GardenCanvas";
import { EventTicker } from "./EventTicker";
import { ChatPanel } from "./ChatPanel";
import { DrilldownDrawer } from "./DrilldownDrawer";
import { SeedOutputReview } from "./SeedOutputReview";
import { LifecycleInventory } from "./LifecycleInventory";
import { PendingConfirmations } from "./PendingConfirmations";
import { TendrilMark } from "./TendrilMark";
import { HomeDashboard } from "./HomeDashboard";
import { ContextHelpButton, ContextualHelpPanel, DocumentationLibrary, HelpEntry, type DocumentationTarget } from "./DocumentationLibrary";

type ViewPage = "home" | "work" | "fruit" | "workspaces";
type PrimaryPage = ViewPage | "help";

const navigation: Array<{ id: ViewPage; label: string }> = [
  { id: "home", label: "Canopy" },
  { id: "work", label: "Cultivation" },
  { id: "fruit", label: "Fruit" },
  { id: "workspaces", label: "Plots" },
];

function LifecycleNavigationFeedback({
  page,
  onNavigate,
}: {
  page: PrimaryPage;
  onNavigate: (next: ViewPage) => void;
}) {
  const fruitOperation = useStem((state) => state.fruitDispositionOperation);
  const fruitReconciling = useStem((state) => state.fruitDispositionReconciling);
  const workspaceActionBusy = useStem((state) => state.workspaceActionBusy);
  const workspaceInspecting = useStem((state) => state.workspaceInspecting);
  const workspaceNotice = useStem((state) => state.workspaceNotice);
  const workspaceInspection = useStem((state) => state.workspaceInspection);

  const showFruitOutcome = page !== "fruit" && fruitOperation !== null;
  const showWorkspaceOutcome =
    page !== "workspaces" &&
    (workspaceActionBusy ||
      workspaceInspecting ||
      workspaceNotice !== null ||
      workspaceInspection !== null);

  if (!showFruitOutcome && !showWorkspaceOutcome) return null;

  return (
    <div className="lifecycle-navigation-feedback" aria-label="Lifecycle activity">
      {showFruitOutcome && fruitOperation ? (
        <section
          className="lifecycle-navigation-notice"
          data-testid="fruit-navigation-feedback"
          aria-label="Fruit disposition outcome"
        >
          <p
            className={
              fruitOperation.phase === "rejected" || fruitOperation.phase === "indeterminate"
                ? "lifecycle-unavailable"
                : "lifecycle-notice-ok"
            }
            data-testid="fruit-navigation-notice"
            data-phase={fruitOperation.phase}
            role={
              fruitOperation.phase === "rejected" || fruitOperation.phase === "indeterminate"
                ? "alert"
                : "status"
            }
            aria-live={fruitOperation.phase === "pending" ? "polite" : undefined}
          >
            {fruitOperation.message}
            {fruitReconciling ? " Checking the recorded outcome…" : ""}
          </p>
          <button type="button" className="btn-quiet" onClick={() => onNavigate("fruit")}>
            {fruitOperation.phase === "indeterminate" ? "Open Fruit to reconcile" : "Review Fruit outcome"}
          </button>
        </section>
      ) : null}

      {showWorkspaceOutcome ? (
        <section
          className="lifecycle-navigation-notice"
          data-testid="workspace-navigation-feedback"
          aria-label="Workspace activity"
        >
          <p
            className={
              workspaceNotice?.kind === "error"
                ? "lifecycle-unavailable"
                : "lifecycle-notice-ok"
            }
            data-testid="workspace-navigation-notice"
            role={workspaceNotice?.kind === "error" ? "alert" : "status"}
          >
            {workspaceNotice?.message ||
              (workspaceActionBusy
                ? "A workspace lifecycle action is still in progress."
                : workspaceInspecting
                  ? "Workspace evidence inspection is still in progress."
                  : "Workspace inspection evidence is retained and ready to review.")}
          </p>
          <button type="button" className="btn-quiet" onClick={() => onNavigate("workspaces")}>
            Open Plots
          </button>
        </section>
      ) : null}
    </div>
  );
}

export function CommandCenter() {
  const boot = useStem((state) => state.boot);
  const shutdown = useStem((state) => state.shutdown);
  const wsStatus = useStem((state) => state.wsStatus);
  const hydration = useStem((state) => state.hydration);
  const hydrationError = useStem((state) => state.hydrationError);
  const drilldown = useStem((state) => state.drilldown);
  const seedReviewPhytomerId = useStem((state) => state.seedReviewPhytomerId);
  const operatorName = useConnection((state) => state.operatorName);
  const resetConnection = useConnection((state) => state.reset);
  const [page, setPage] = useState<PrimaryPage>("home");
  const [workVisited, setWorkVisited] = useState(false);
  const [fruitFocusId, setFruitFocusId] = useState<string | null>(null);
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

  function openFruitEntry(fruitId: string) {
    setFruitFocusId(fruitId);
    navigate("fruit");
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
              aria-current={page === item.id ? "page" : undefined}
              onClick={() => navigate(item.id)}
            >
              <span className="nav-indicator" aria-hidden="true" />
              {item.label}
            </button>
          ))}
        </nav>
        <HelpEntry active={page === "help"} onClick={() => openDocumentation()} />
        <p className="sidebar-note">Observe, review, and manage retained state.</p>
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
        <PendingConfirmations />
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
        <LifecycleNavigationFeedback page={page} onNavigate={navigate} />
        <div className="primary-content">
          <div className="page-host home-host" hidden={page !== "home"}>
            <HomeDashboard
              onNavigate={navigate}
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
                <section className="garden-zone" aria-label="Work observation">
                  {drilldown ? (
                    <DrilldownDrawer onOpenFruit={openFruitEntry} />
                  ) : seedReviewPhytomerId ? (
                    <SeedOutputReview onOpenFruit={openFruitEntry} />
                  ) : (
                    <GardenCanvas />
                  )}
                  <EventTicker collapsed={reviewing} />
                </section>
                <ChatPanel />
              </div>
            </section>
          ) : null}

          <LifecycleInventory
            view={page === "fruit" ? "fruit" : "workspaces"}
            hidden={page !== "fruit" && page !== "workspaces"}
            focusFruitId={fruitFocusId}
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
