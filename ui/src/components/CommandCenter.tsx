import { useEffect, useState } from "react";
import { useStem } from "../state/store";
import { useConnection } from "../state/connection";
import { SessionRail } from "./SessionRail";
import { GardenCanvas } from "./Garden/GardenCanvas";
import { EventTicker } from "./EventTicker";
import { ChatPanel } from "./ChatPanel";
import { DrilldownDrawer } from "./DrilldownDrawer";
import { LifecycleInventory } from "./LifecycleInventory";
import { PendingConfirmations } from "./PendingConfirmations";
import { TendrilMark } from "./TendrilMark";
import { HomeDashboard } from "./HomeDashboard";

type PrimaryPage = "home" | "work" | "fruit" | "workspaces";

const navigation: Array<{ id: PrimaryPage; label: string }> = [
  { id: "home", label: "Home" },
  { id: "work", label: "Work" },
  { id: "fruit", label: "Fruit" },
  { id: "workspaces", label: "Workspaces" },
];

export function CommandCenter() {
  const boot = useStem((state) => state.boot);
  const shutdown = useStem((state) => state.shutdown);
  const wsStatus = useStem((state) => state.wsStatus);
  const hydration = useStem((state) => state.hydration);
  const hydrationError = useStem((state) => state.hydrationError);
  const drilldown = useStem((state) => state.drilldown);
  const operatorName = useConnection((state) => state.operatorName);
  const resetConnection = useConnection((state) => state.reset);
  const [page, setPage] = useState<PrimaryPage>("home");
  const [workVisited, setWorkVisited] = useState(false);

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

  function navigate(next: PrimaryPage) {
    setPage(next);
    if (next === "work") setWorkVisited(true);
  }

  return (
    <div
      className={page === "work" && drilldown ? "greenhouse-shell reviewing" : "greenhouse-shell"}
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
        <div className="page-host home-host" hidden={page !== "home"}>
          <HomeDashboard onNavigate={navigate} />
        </div>

        {workVisited ? (
          <section className="page-host work-host" hidden={page !== "work"} aria-label="Work">
            <header className="work-page-heading">
              <div>
                <p className="page-eyebrow">Observe and continue</p>
                <h1>Work</h1>
                <p>
                  The active Phytomer for new work stays independent from any historical Sprout
                  run selected for review.
                </p>
              </div>
            </header>
            <div className="work-layout">
              <SessionRail />
              <section className="garden-zone" aria-label="Work observation">
                {drilldown ? <DrilldownDrawer /> : <GardenCanvas />}
                <EventTicker collapsed={Boolean(drilldown)} />
              </section>
              <ChatPanel />
            </div>
          </section>
        ) : null}

        <LifecycleInventory
          view={page === "fruit" ? "fruit" : "workspaces"}
          hidden={page !== "fruit" && page !== "workspaces"}
        />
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
