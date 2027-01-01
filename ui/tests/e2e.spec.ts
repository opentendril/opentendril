// Foundational E2E suite for the Command Center SPA. Runs against the built
// static bundle (vite preview) with the Go Stem mocked entirely at the
// network layer (HTTP via page.route, /ws via page.routeWebSocket), so
// these run identically in CI and locally with no Docker, no real Stem, and
// no LLM provider. Response shapes mirror ui/src/lib/types.ts, which itself
// mirrors the Go Stem's documented REST + WebSocket surface 1:1.

import { test, expect, type Page, type Request, type WebSocketRoute } from "@playwright/test";
import { writeFile } from "node:fs/promises";
import { readSSEFrames } from "../src/lib/sse";
import { seedStatusIsTerminal } from "../src/lib/seed";
import { seedGitEvidence } from "../src/lib/fruit";
import {
  formatDashboardTimestamp,
  formatDelegatedFruitState,
} from "../src/components/HomeDashboard";
import type {
  EventRecord,
  FruitInventoryItem,
  LifecycleInventory,
  LifecycleRunWorkspace,
  PendingConfirmation,
  PhytomerObservation,
  SeedRun,
  Session,
  SproutRun,
} from "../src/lib/types";

const testApiKey = "e2e-test-key";

test("Canopy timestamps distinguish absent, zero, invalid, and valid values", () => {
  expect(formatDashboardTimestamp()).toBe("Not recorded");
  expect(formatDashboardTimestamp("0001-01-01T00:00:00Z")).toBe("Not recorded");
  expect(formatDashboardTimestamp("not-a-timestamp")).toBe("Invalid timestamp");
  expect(formatDashboardTimestamp("2026-12-31T09:00:00Z")).toMatch(/2026/);
});

test("Canopy reports each delegated Fruit lifecycle state in plain language", () => {
  expect(formatDelegatedFruitState("unverified")).toBe("Git state not verified");
  expect(formatDelegatedFruitState("open")).toBe("Open Git review");
  expect(formatDelegatedFruitState("closed-unmerged")).toBe("Closed without merge");
  expect(formatDelegatedFruitState("merged")).toBe("Merged");
});

test("Seed terminal helper recognizes settled and historical terminal states", () => {
  for (const status of ["settled", "satisfied", "exhausted", "withered", "fruit-publication-failed"]) {
    expect(seedStatusIsTerminal(status)).toBe(true);
  }
  for (const status of ["", "running", "settling", "unknown"]) {
    expect(seedStatusIsTerminal(status)).toBe(false);
  }
});

/** A session shaped exactly like the Go Stem's `GET /v1/sessions` response. */
function makeSession(overrides: Partial<Session>): Session {
  return {
    sessionId: "tendril-e2e-default",
    origin: "cli",
    createdAt: "2026-01-01T00:00:00Z",
    lastActiveAt: "2026-01-01T00:00:00Z",
    preferences: {},
    ...overrides,
  };
}

function makeRun(
  sessionId: string,
  runId: string,
  status: SproutRun["status"] = "matured",
): SproutRun {
  return {
    runId,
    sessionId,
    stepId: runId,
    status,
    transcript: `transcript for ${runId}`,
    startedAt: "2026-09-01T12:00:00Z",
    finishedAt: status === "running" ? undefined : "2026-09-01T12:00:08Z",
  };
}

function makeEvent(sessionId: string, runId: string, id: number): EventRecord {
  return {
    id,
    sessionId,
    type: "tool-invoked",
    source: runId,
    data: { tool: "readFile", status: "success" },
    createdAt: "2026-09-01T12:00:02Z",
  };
}

interface PendingExchange {
  method: string;
  path: string;
  startedAt: number;
  settledAt: number;
  authorization: string | undefined;
}

type PendingActionPlan =
  | { type: "success" }
  | { type: "http"; status: number; body: string }
  | { type: "abort" };

/**
 * Mocks the Go Stem's HTTP surface (/health, /v1/sessions and its
 * sub-resources) and the /ws EventBus gateway. Must run before page.goto.
 * page.routeWebSocket only routes sockets created after it is registered.
 *
 * Returns the Authorization header captured off the last /v1/sessions
 * request, so a test can confirm the operator key the UI collected during
 * onboarding is actually the one it sends.
 */
async function mockStemBackend(
  page: Page,
  {
    sessions = [] as Session[],
    sproutRuns = [] as SproutRun[],
    events = [] as EventRecord[],
    runsBySession,
    eventsBySession,
    runDelayMs = 0,
    pending = [] as PendingConfirmation[],
    lifecycle = emptyLifecycleInventory(),
  }: {
    sessions?: Session[];
    sproutRuns?: SproutRun[];
    events?: EventRecord[];
    runsBySession?: Record<string, SproutRun[]>;
    eventsBySession?: Record<string, EventRecord[]>;
    runDelayMs?: number;
    pending?: PendingConfirmation[];
    lifecycle?: LifecycleInventory;
  } = {},
): Promise<{
  lastSessionsAuthHeader: () => string | undefined;
  lastPreferencePatch: () => Record<string, unknown> | undefined;
  runReads: () => string[];
  eventReads: () => string[];
  completedEventReads: () => string[];
  requestOrder: () => string[];
  maxConcurrentRunReads: () => number;
  sessionListReads: () => number;
  setSessions: (sessions: Session[]) => void;
  setRuns: (sessionId: string, runs: SproutRun[]) => void;
  setEvents: (sessionId: string, events: EventRecord[]) => void;
  failEvents: (sessionId: string, status?: number) => void;
  holdEvents: (sessionId: string) => () => void;
  emit: (event: Record<string, unknown>) => void;
  disconnectSocket: () => Promise<void>;
  socketConnections: () => number;
  pendingGetStarts: () => number;
  pendingGetSettled: () => number;
  maxConcurrentPendingReads: () => number;
  pendingExchanges: () => PendingExchange[];
  setPending: (items: PendingConfirmation[]) => void;
  holdPendingGets: () => () => void;
  failNextPendingGet: (status?: number, body?: string) => void;
  failPendingReads: (status?: number, body?: string) => void;
  planNextPendingAction: (plan: PendingActionPlan) => void;
  holdNextPendingAction: () => () => void;
}> {
  let lastSessionsAuthHeader: string | undefined;
  let lastPreferencePatch: Record<string, unknown> | undefined;
  const liveSessions = sessions.map((session) => ({
    ...session,
    preferences: { ...session.preferences },
  }));
  const liveRunsBySession = { ...runsBySession } as Record<string, SproutRun[]>;
  const liveEventsBySession = { ...eventsBySession } as Record<string, EventRecord[]>;
  let hasRunMap = runsBySession !== undefined;
  let hasEventMap = eventsBySession !== undefined;
  const runReadIds: string[] = [];
  const eventReadIds: string[] = [];
  const completedEventReadIds: string[] = [];
  const requestSequence: string[] = [];
  const eventFailures = new Map<string, number>();
  const eventGates = new Map<string, { promise: Promise<void>; release: () => void }>();
  let activeRunReads = 0;
  let maxRunReads = 0;
  let sessionsReadCount = 0;
  let currentSocket: WebSocketRoute | null = null;
  let socketConnectionCount = 0;
  const livePending = pending.map((item) => ({ ...item }));
  const pendingExchanges: PendingExchange[] = [];
  let pendingGetStarts = 0;
  let pendingGetSettled = 0;
  let activePendingGets = 0;
  let maxPendingGets = 0;
  let getHold: Promise<void> | null = null;
  let releaseGetHold: (() => void) | null = null;
  let nextGetFailure: { status: number; body: string } | null = null;
  let stickyGetFailure: { status: number; body: string } | null = null;
  let actionHold: Promise<void> | null = null;
  let nextActionPlan: PendingActionPlan | null = null;

  await page.route("**/health", async (route) => {
    await route.fulfill({ status: 200, json: { overall: true } });
  });

  await page.route("**/v1/config/substrates", async (route) => {
    await route.fulfill({
      status: 200,
      json: { substrates: ["opentendril", "docs"] },
    });
  });

  await page.route("**/v1/sessions", async (route) => {
    const request = route.request();
    if (request.method() !== "GET") {
      // Not exercised by this suite (session creation). Let it fall
      // through rather than leaving the route handler unresolved.
      await route.continue();
      return;
    }
    sessionsReadCount += 1;
    requestSequence.push("sessions");
    lastSessionsAuthHeader = request.headers()["authorization"];
    await route.fulfill({ status: 200, json: { sessions: liveSessions } });
  });

  await page.route(
    (url) => /\/v1\/sessions\/[^/]+$/.test(new URL(url).pathname),
    async (route) => {
      if (route.request().method() !== "PATCH") {
        await route.continue();
        return;
      }
      const body = route.request().postDataJSON() as {
        preferences?: Record<string, unknown>;
      };
      lastPreferencePatch = body;
      const id = /\/v1\/sessions\/([^/]+)$/.exec(
        new URL(route.request().url()).pathname,
      )?.[1];
      const session = liveSessions.find((item) => item.sessionId === id);
      if (!session) {
        await route.fulfill({ status: 404, body: "session not found" });
        return;
      }
      session.preferences = {
        ...session.preferences,
        ...(body.preferences ?? {}),
      };
      await route.fulfill({ status: 200, json: session });
    },
  );

  // Per-session sub-resources hydrateSessionData() reads on boot. Mocked to
  // keep the run quiet; the store already tolerates these failing.
  await page.route("**/v1/sessions/*/history", async (route) => {
    await route.fulfill({
      status: 200,
      json: { sessionId: sessionIdFromPath(route.request().url()), messages: [] },
    });
  });
  await page.route(
    (url) => url.pathname.includes("/sprout-runs"),
    async (route) => {
      const sessionId = sessionIdFromPath(route.request().url());
      runReadIds.push(sessionId);
      requestSequence.push(`runs/${sessionId}`);
      activeRunReads += 1;
      maxRunReads = Math.max(maxRunReads, activeRunReads);
      if (runDelayMs > 0) {
        await new Promise((resolve) => setTimeout(resolve, runDelayMs));
      }
      const sessionRuns = hasRunMap
        ? liveRunsBySession[sessionId] ?? []
        : sproutRuns;
      await route.fulfill({
        status: 200,
        json: { sessionId, sproutRuns: sessionRuns },
      });
      activeRunReads -= 1;
    },
  );
  await page.route(
    (url) => /\/v1\/sessions\/[^/]+\/events$/.test(new URL(url).pathname),
    async (route) => {
      const sessionId = sessionIdFromPath(route.request().url());
      eventReadIds.push(sessionId);
      requestSequence.push(`events/${sessionId}`);
      const gate = eventGates.get(sessionId);
      if (gate) await gate.promise;
      const failureStatus = eventFailures.get(sessionId);
      if (failureStatus) {
        completedEventReadIds.push(sessionId);
        await route.fulfill({ status: failureStatus, body: "event history unavailable" });
        return;
      }
      const sessionEvents = hasEventMap
        ? liveEventsBySession[sessionId] ?? []
        : events;
      completedEventReadIds.push(sessionId);
      await route.fulfill({
        status: 200,
        json: { sessionId, events: sessionEvents },
      });
    },
  );

  // The gateway's real first frame is `{"type":"connected"}`. See
  // cmd/stem/internal/gateway/gateway.go. Not calling ws.connectToServer()
  // means Playwright mocks the socket entirely: the page's WebSocket opens
  // (onopen fires) without ever reaching a real server.
  await page.routeWebSocket("**/ws*", (ws) => {
    socketConnectionCount += 1;
    currentSocket = ws;
    ws.send(JSON.stringify({ type: "connected" }));
  });

  // Seed-owned watch is a separate channel from /ws. Historical Phytomers 404.
  await page.route(
    (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
    async (route) => {
      await route.fulfill({
        status: 404,
        body: "no seed growth is associated with this phytomer",
      });
    },
  );
  await page.route(
    (url) => /\/v1\/seeds\/runs\/[^/]+$/.test(new URL(url).pathname),
    async (route) => {
      await route.fulfill({ status: 404, body: "no seed run for handle" });
    },
  );
  await page.route("**/v1/lifecycle", async (route) => {
    if (route.request().method() !== "GET") {
      await route.fulfill({ status: 405, body: "method not allowed" });
      return;
    }
    await route.fulfill({ status: 200, json: lifecycle });
  });
  await page.route("**/v1/fruit", async (route) => {
    await route.fulfill({
      status: 200,
      json: {
        items: [],
        counts: {
          outstanding: 0,
          unknown: 0,
          closedUnmerged: 0,
          merged: 0,
          total: 0,
        },
      },
    });
  });

  await page.route(
    (url) => new URL(url).pathname === "/v1/delegation/pending",
    async (route) => {
      const request = route.request();
      if (request.method() !== "GET") {
        await route.fulfill({ status: 405, body: "method not allowed" });
        return;
      }
      pendingGetStarts += 1;
      activePendingGets += 1;
      maxPendingGets = Math.max(maxPendingGets, activePendingGets);
      const startedAt = Date.now();
      const snapshot = livePending.map((item) => ({ ...item }));
      const authorization = request.headers()["authorization"];
      const hold = getHold;
      try {
        if (hold) await hold;
        const failure = nextGetFailure ?? stickyGetFailure;
        nextGetFailure = null;
        if (failure) {
          await route.fulfill({ status: failure.status, body: failure.body });
          return;
        }
        await route.fulfill({ status: 200, json: snapshot });
      } finally {
        activePendingGets -= 1;
        pendingGetSettled += 1;
        pendingExchanges.push({
          method: "GET",
          path: new URL(request.url()).pathname,
          startedAt,
          settledAt: Date.now(),
          authorization,
        });
      }
    },
  );

  await page.route(
    (url) => /^\/v1\/delegation\/pending\/[^/]+\/(approve|deny)$/.test(new URL(url).pathname),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      const match = /^\/v1\/delegation\/pending\/([^/]+)\/(approve|deny)$/.exec(url.pathname);
      const id = decodeURIComponent(match?.[1] ?? "");
      const kind = match?.[2] ?? "approve";
      const startedAt = Date.now();
      const authorization = request.headers()["authorization"];
      const hold = actionHold;
      actionHold = null;
      try {
        if (request.method() !== "POST") {
          await route.fulfill({ status: 405, body: "method not allowed" });
          return;
        }
        if (hold) await hold;
        const plan = nextActionPlan ?? { type: "success" as const };
        nextActionPlan = null;
        if (plan.type === "abort") {
          await route.abort("failed");
          return;
        }
        if (plan.type === "http") {
          await route.fulfill({ status: plan.status, body: plan.body });
          return;
        }
        await route.fulfill({
          status: 200,
          json: { status: kind === "deny" ? "denied" : "approved", id },
        });
      } finally {
        pendingExchanges.push({
          method: request.method(),
          path: url.pathname,
          startedAt,
          settledAt: Date.now(),
          authorization,
        });
      }
    },
  );

  return {
    lastSessionsAuthHeader: () => lastSessionsAuthHeader,
    lastPreferencePatch: () => lastPreferencePatch,
    runReads: () => [...runReadIds],
    eventReads: () => [...eventReadIds],
    completedEventReads: () => [...completedEventReadIds],
    requestOrder: () => [...requestSequence],
    maxConcurrentRunReads: () => maxRunReads,
    sessionListReads: () => sessionsReadCount,
    setSessions: (next) => {
      liveSessions.splice(
        0,
        liveSessions.length,
        ...next.map((session) => ({
          ...session,
          preferences: { ...session.preferences },
        })),
      );
    },
    setRuns: (sessionId, next) => {
      hasRunMap = true;
      liveRunsBySession[sessionId] = next;
    },
    setEvents: (sessionId, next) => {
      hasEventMap = true;
      liveEventsBySession[sessionId] = next;
    },
    failEvents: (sessionId, status = 503) => {
      eventFailures.set(sessionId, status);
    },
    holdEvents: (sessionId) => {
      let releaseGate = () => {};
      const promise = new Promise<void>((resolve) => {
        releaseGate = resolve;
      });
      eventGates.set(sessionId, { promise, release: releaseGate });
      return () => {
        eventGates.get(sessionId)?.release();
        eventGates.delete(sessionId);
      };
    },
    emit: (event) => currentSocket?.send(JSON.stringify(event)),
    disconnectSocket: async () => {
      await currentSocket?.close({ code: 1001, reason: "Reconnect hydration case" });
    },
    socketConnections: () => socketConnectionCount,
    pendingGetStarts: () => pendingGetStarts,
    pendingGetSettled: () => pendingGetSettled,
    maxConcurrentPendingReads: () => maxPendingGets,
    pendingExchanges: () => pendingExchanges.map((entry) => ({ ...entry })),
    setPending: (items) => {
      livePending.splice(0, livePending.length, ...items.map((item) => ({ ...item })));
    },
    holdPendingGets: () => {
      if (releaseGetHold) return releaseGetHold;
      let release = () => {};
      getHold = new Promise<void>((resolve) => {
        release = () => {
          getHold = null;
          releaseGetHold = null;
          resolve();
        };
      });
      releaseGetHold = release;
      return release;
    },
    failNextPendingGet: (status = 500, body = "pending list unavailable") => {
      nextGetFailure = { status, body };
    },
    failPendingReads: (status = 500, body = "pending list unavailable") => {
      stickyGetFailure = { status, body };
    },
    planNextPendingAction: (plan) => {
      nextActionPlan = plan;
    },
    holdNextPendingAction: () => {
      let release = () => {};
      const promise = new Promise<void>((resolve) => {
        release = () => resolve();
      });
      actionHold = promise;
      return release;
    },
  };
}

function emptyLifecycleInventory(): LifecycleInventory {
  return {
    sources: [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 0 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ],
    fruit: [],
    runWorkspaces: [],
    delegatedWorkspaces: [],
  };
}

function sessionIdFromPath(url: string): string {
  const match = /\/v1\/sessions\/([^/]+)\//.exec(url);
  return match ? match[1] : "";
}

/** Drives the real onboarding form (Stem address left blank = same origin). */
async function completeOnboarding(page: Page, apiKey: string): Promise<void> {
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: /OpenTendril.*Command Center/ }),
  ).toBeVisible();

  await page.getByLabel("Botanist key").fill(apiKey);
  await page.getByRole("button", { name: "Take root" }).click();

  // Onboarding.tsx flips to the Command Center ~450ms after both /health and
  // /v1/sessions succeed; the "Uproot" button only exists past that point.
  await expect(page.getByRole("button", { name: "Uproot" })).toBeVisible();
}

async function openHomePage(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Canopy", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Canopy", exact: true, level: 1 })).toBeVisible();
}

async function openWorkPage(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Cultivation", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Cultivation", exact: true, level: 1 })).toBeVisible();
}

async function openFruitPage(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Fruit", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Fruit", exact: true, level: 1 })).toBeVisible();
}

async function openWorkspacesPage(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Plots", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Plots", exact: true, level: 1 })).toBeVisible();
}

test("renders plain-language Fruit review and handles all timestamp states", async ({ page }) => {
  const lifecycle = emptyLifecycleInventory();
  lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 4 };
  const timestampItem = (fruitId: string, repository: string, createdAt?: string) => ({
    fruitId,
    producerKind: "sprout",
    producerIdentity: fruitId,
    repository,
    branch: `feature/${fruitId}`,
    commit: "a".repeat(40),
    reviewState: "outstanding",
    disposition: "unreviewed",
    visibility: "active",
    ...(createdAt !== undefined ? { createdAt } : {}),
  });
  lifecycle.fruit = [
    timestampItem("fruit-timestamp-absent", "owner/absent"),
    timestampItem("fruit-timestamp-zero", "owner/zero", "0001-01-01T00:00:00Z"),
    timestampItem("fruit-timestamp-invalid", "owner/invalid", "not-a-timestamp"),
    timestampItem("fruit-timestamp-valid", "owner/valid", "2026-12-20T11:15:00Z"),
  ] as NonNullable<LifecycleInventory["fruit"]>;
  lifecycle.fruitCounts = { outstanding: 4, unknown: 0, closedUnmerged: 0, merged: 0, total: 4 };

  await mockStemBackend(page, { sessions: [], lifecycle });
  await completeOnboarding(page, testApiKey);
  await openFruitPage(page);

  const fruitSection = page.getByTestId("lifecycle-section-fruit");
  await expect(fruitSection.getByRole("heading", { name: "Fruit", exact: true })).toHaveCount(0);
  const reviewSummary = page.getByTestId("fruit-review-pressure");
  await expect(reviewSummary).toContainText("4 awaiting review");
  await expect(reviewSummary).toContainText("0 with unknown status");
  await expect(reviewSummary).toContainText("0 closed without merging");
  await expect(reviewSummary).not.toContainText(/All claims review pressure|outstanding|closed-unmerged/);

  const absentRow = page.getByTestId("lifecycle-fruit-row").filter({ hasText: "owner/absent" });
  await expect(absentRow.locator(".lifecycle-row-summary")).toContainText("Awaiting Git review");
  await expect(absentRow.locator(".fruit-timeline")).not.toContainText("Created");
  await absentRow.getByText("Record details", { exact: true }).click();
  await expect(absentRow.locator(".lifecycle-facts")).toContainText("Not recorded");

  const zeroRow = page.getByTestId("lifecycle-fruit-row").filter({ hasText: "owner/zero" });
  await expect(zeroRow.locator(".fruit-timeline")).toContainText("Created Not recorded");

  const invalidRow = page.getByTestId("lifecycle-fruit-row").filter({ hasText: "owner/invalid" });
  await expect(invalidRow.locator(".fruit-timeline")).toContainText("Created Unknown");

  const validRow = page.getByTestId("lifecycle-fruit-row").filter({ hasText: "owner/valid" });
  await expect(validRow.locator(".fruit-timeline")).toContainText(/Created .*2026/);
});

test("validates exact captured Git evidence before rendering review links", () => {
  const commit = "a".repeat(40);
  const run: SeedRun = {
    handle: "seed-review-links",
    phytomerId: "tendril-review-links",
    status: "settled",
    iterations: 1,
    fruitRepository: "https://github.com/example/project",
    branch: "feature/review-output",
    commit,
  };
  const observation: PhytomerObservation = {
    phytomerId: run.phytomerId,
    handle: run.handle,
    status: "settled",
    iterations: 1,
    branch: run.branch,
    commit,
  };
  const fruit: FruitInventoryItem = {
    producerKind: "seed",
    producerIdentity: run.handle,
    phytomerId: run.phytomerId,
    repository: "example/project",
    branch: run.branch,
    commit,
    reviewState: "outstanding",
    pullRequest: 42,
  };

  const safe = seedGitEvidence(run, observation, fruit);
  expect(safe.repositoryUrl).toBe("https://github.com/example/project");
  expect(safe.branchUrl).toBe("https://github.com/example/project/tree/feature/review-output");
  expect(safe.commitUrl).toBe(`https://github.com/example/project/commit/${commit}`);
  expect(safe.pullRequestUrl).toBe("https://github.com/example/project/pull/42");

  const conflicting = seedGitEvidence(run, { ...observation, branch: "feature/other" }, fruit);
  expect(conflicting.conflicting).toBe(true);
  expect(conflicting.repositoryUrl).toBeNull();
  expect(conflicting.branchUrl).toBeNull();
  expect(conflicting.commitUrl).toBeNull();
  expect(conflicting.pullRequestUrl).toBeNull();

  const unsafe = seedGitEvidence({ ...run, fruitRepository: "file:///tmp/repository" }, observation);
  expect(unsafe.repositoryUrl).toBeNull();
  expect(unsafe.note).toContain("not a safe GitHub identity");
});

test("reviews captured engineering evidence without changing the active Workbench or requesting new evidence", async ({ page }) => {
  const sessionId = "tendril-e2e-engineering-review";
  const run = makeRun(sessionId, "sprout-engineering-review");
  const seedRun: SeedRun = {
    handle: "seed-engineering-review",
    phytomerId: sessionId,
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
    branch: "feature/review-output",
    commit: "b".repeat(40),
    fruitRepository: "https://github.com/example/project",
    fruitPublicationState: "published",
    diff: "diff --git a/README.md b/README.md\n+Captured engineering output\n",
    logs: "qualification log evidence",
    verificationDiagnostics: [{ iteration: 1, outcome: "passed", exitCode: 0, timedOut: false }],
  };
  const observation: PhytomerObservation = {
    phytomerId: sessionId,
    handle: seedRun.handle,
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
    branch: seedRun.branch,
    commit: seedRun.commit,
    sprouts: [{ runId: run.runId, status: "matured" }],
    verificationDiagnostics: seedRun.verificationDiagnostics,
  };
  const fruit: FruitInventoryItem = {
    fruitId: "fruit-engineering-review",
    producerKind: "seed",
    producerIdentity: "seed-fruit-exact",
    phytomerId: sessionId,
    repository: "example/project",
    branch: seedRun.branch || "",
    commit: seedRun.commit || "",
    createdAt: "2026-12-31T09:00:00Z",
    startedAt: "2026-12-31T09:01:00Z",
    finishedAt: "2026-12-31T09:03:00Z",
    reviewState: "outstanding",
    pullRequest: 42,
    disposition: "unreviewed",
    visibility: "active",
  };
  const lifecycle = emptyLifecycleInventory();
  lifecycle.fruit = [fruit];
  lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
  await mockStemBackend(page, {
    sessions: [makeSession({ sessionId, preferences: { substrate: "opentendril" } })],
    runsBySession: { [sessionId]: [run] },
    eventsBySession: { [sessionId]: [makeEvent(sessionId, run.runId, 1)] },
    lifecycle,
  });
  await page.route(
    (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
    async (route) => {
      if (!new URL(route.request().url()).pathname.endsWith(`/phytomers/${sessionId}/watch`)) {
        await route.continue();
        return;
      }
      await route.fulfill({
        status: 200,
        headers: { "content-type": "text/event-stream" },
        body: `event: observation\ndata: ${JSON.stringify(observation)}\n\n`,
      });
    },
  );
  await page.route(
    (url) => /\/v1\/seeds\/runs\/[^/]+$/.test(new URL(url).pathname),
    async (route) => {
      if (!new URL(route.request().url()).pathname.endsWith(`/seeds/runs/${seedRun.handle}`)) {
        if (new URL(route.request().url()).pathname.endsWith("/seeds/runs/seed-fruit-exact")) {
          await route.fulfill({
            status: 200,
            json: { ...seedRun, handle: "seed-fruit-exact", goal: "Exact Fruit Seed evidence" },
          });
          return;
        }
        await route.continue();
        return;
      }
      await route.fulfill({ status: 200, json: seedRun });
    },
  );
  await page.route("**/v1/fruit", async (route) => {
    await route.fulfill({
      status: 200,
      json: { items: [fruit], counts: { outstanding: 1, unknown: 0, closedUnmerged: 0, merged: 0, total: 1 } },
    });
  });

  const evidenceRequests: string[] = [];
  page.on("request", (request) => {
    const pathname = new URL(request.url()).pathname;
    if (
      pathname === "/v1/fruit" ||
      pathname.endsWith(`/phytomers/${sessionId}/watch`) ||
      pathname.endsWith(`/seeds/runs/${seedRun.handle}`) ||
      pathname.endsWith("/seeds/runs/seed-fruit-exact") ||
      pathname.endsWith(`/sessions/${sessionId}/events`)
    ) {
      evidenceRequests.push(pathname);
    }
  });

  await completeOnboarding(page, testApiKey);
  await openWorkPage(page);
  await page.getByTestId("review-completed-seed").click();
  const review = page.getByRole("dialog", { name: "Engineering output review" });
  await expect(review).toBeVisible();
  await expect(page.getByTestId("review-active-context")).toContainText(sessionId);
  const activeWorkbenchContext = await page.locator(".chat-head .mono").textContent();
  const repositoryLink = review.getByRole("link", { name: "Repository ↗" });
  await expect(repositoryLink).toHaveAttribute("href", "https://github.com/example/project");
  await expect(repositoryLink).toHaveAttribute("rel", "noopener noreferrer");
  await expect(review.getByRole("link", { name: "Branch ↗" })).toHaveAttribute(
    "href",
    "https://github.com/example/project/tree/feature/review-output",
  );
  await expect(review.getByRole("link", { name: "Exact commit ↗" })).toHaveAttribute(
    "href",
    `https://github.com/example/project/commit/${seedRun.commit}`,
  );

  await page.getByTestId("engineering-tab-changes").click();
  await expect(page.getByTestId("engineering-panel-changes")).toContainText("README.md");
  await expect(page.getByTestId("engineering-panel-changes")).toContainText("Captured engineering output");
  await page.getByTestId("engineering-tab-logs").click();
  await expect(page.getByTestId("captured-logs")).toContainText("qualification log evidence");
  await page.getByTestId("engineering-tab-events").click();
  await expect(page.getByTestId("captured-events")).toContainText("readFile");
  await page.getByTestId("engineering-tab-verification").click();
  await expect(page.getByTestId("engineering-panel-verification")).toContainText("passed");
  await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");
  const requestCountBeforeReturn = evidenceRequests.length;
  await page.getByTestId("engineering-tab-summary").click();
  await expect(page.getByTestId("engineering-panel-summary")).toBeVisible();
  expect(evidenceRequests).toHaveLength(requestCountBeforeReturn);

  await page.getByRole("dialog", { name: "Engineering output review" }).getByRole("button", { name: "Close review" }).click();
  await page.getByRole("navigation", { name: "Primary navigation" }).getByRole("button", { name: "Fruit", exact: true }).click();
  await expect(page.getByTestId("fruit-page")).toBeVisible();
  const exactFruit = page.locator('[data-testid="lifecycle-fruit-row"][data-fruit-id="fruit-engineering-review"]');
  await expect(exactFruit).toHaveCount(1);
  await expect(page.getByTestId("lifecycle-evidence-freshness")).toContainText("Last received from the Stem");
  await expect(exactFruit.getByTestId("fruit-evidence-freshness")).toContainText("Created");
  await expect(exactFruit.getByTestId("fruit-evidence-freshness")).toContainText("Started");
  await expect(exactFruit.getByTestId("fruit-evidence-freshness")).toContainText("Completed");
  await expect(exactFruit.getByRole("link", { name: "Repository ↗" })).toHaveAttribute(
    "href",
    "https://github.com/example/project",
  );
  await expect(exactFruit.getByRole("link", { name: "Branch ↗" })).toHaveAttribute(
    "href",
    "https://github.com/example/project/tree/feature/review-output",
  );
  await expect(exactFruit.getByRole("link", { name: "Commit ↗" })).toHaveAttribute(
    "href",
    `https://github.com/example/project/commit/${seedRun.commit}`,
  );
  await expect(exactFruit.getByRole("link", { name: "Pull request #42 ↗" })).toHaveAttribute(
    "href",
    "https://github.com/example/project/pull/42",
  );
  await page.getByTestId("review-fruit-fruit-engineering-review").click();
  const fruitReview = page.getByRole("dialog", { name: "Engineering output review" });
  await expect(fruitReview).toBeVisible();
  await expect(page.getByTestId("seed-review-goal")).toHaveText("Exact Fruit Seed evidence");
  await expect(fruitReview.getByRole("link", { name: /Open pull request #42/ })).toHaveAttribute(
    "href",
    "https://github.com/example/project/pull/42",
  );
  await page.getByTestId("engineering-tab-changes").click();
  await expect(page.getByTestId("engineering-panel-changes")).toContainText("README.md");
  await page.getByTestId("engineering-tab-logs").click();
  await expect(page.getByTestId("captured-logs")).toContainText("qualification log evidence");
  await page.getByTestId("engineering-tab-verification").click();
  await expect(page.getByTestId("engineering-panel-verification")).toContainText("passed");
});

test("reviews a completed Seed directly and a different Phytomer without changing the active Workbench", async ({ page }) => {
  const activeId = "tendril-e2e-seed-review-active";
  const historicalId = "tendril-e2e-seed-review-history";
  const activeSession = makeSession({
    sessionId: activeId,
    lastActiveAt: "2026-09-02T12:00:00Z",
    preferences: { substrate: "alpha-substrate" },
  });
  const historicalSession = makeSession({
    sessionId: historicalId,
    lastActiveAt: "2026-09-01T12:00:00Z",
    preferences: { substrate: "beta-substrate" },
  });
  const activeSprout = makeRun(activeId, "seed-review-active-sprout");
  const historicalSprout = makeRun(historicalId, "seed-review-history-sprout");
  const activeSeed: SeedRun = {
    handle: "seed-review-active",
    phytomerId: activeId,
    substrate: "alpha-substrate",
    goal: "Completed active Seed",
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
    diff: "diff --git a/alpha.txt b/alpha.txt\n+active evidence\n",
    logs: "active Seed logs",
    verificationDiagnostics: [{ iteration: 1, outcome: "passed", exitCode: 0, timedOut: false }],
  };
  const historicalSeed: SeedRun = {
    handle: "seed-review-history",
    phytomerId: historicalId,
    substrate: "beta-substrate",
    goal: "Historical Seed from another Phytomer",
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
  };
  const observations: Record<string, PhytomerObservation> = {
    [activeId]: {
      phytomerId: activeId,
      handle: activeSeed.handle,
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "passed",
      iterations: 1,
      sprouts: [{ runId: activeSprout.runId, status: "matured" }],
    },
    [historicalId]: {
      phytomerId: historicalId,
      handle: historicalSeed.handle,
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "passed",
      iterations: 1,
      sprouts: [{ runId: historicalSprout.runId, status: "matured" }],
    },
  };
  const seedByHandle: Record<string, SeedRun> = {
    [activeSeed.handle]: activeSeed,
    [historicalSeed.handle]: historicalSeed,
  };
  const evidenceRequests: string[] = [];
  page.on("request", (request) => {
    const pathname = new URL(request.url()).pathname;
    if (
      pathname.endsWith("/watch") ||
      pathname.startsWith("/v1/seeds/runs/") ||
      pathname.endsWith("/events") ||
      pathname === "/v1/fruit"
    ) {
      evidenceRequests.push(pathname);
    }
  });
  await mockStemBackend(page, {
    sessions: [activeSession, historicalSession],
    runsBySession: {
      [activeId]: [activeSprout],
      [historicalId]: [historicalSprout],
    },
    eventsBySession: {
      [activeId]: [makeEvent(activeId, activeSprout.runId, 1)],
      [historicalId]: [makeEvent(historicalId, historicalSprout.runId, 2)],
    },
  });
  await page.route("**/v1/phytomers/*/watch", async (route) => {
    const pathname = new URL(route.request().url()).pathname;
    const phytomerId = pathname.split("/")[3];
    const observation = observations[phytomerId];
    if (!observation) {
      await route.fulfill({ status: 404, body: "Phytomer is not Seed-owned" });
      return;
    }
    await route.fulfill({
      status: 200,
      headers: { "content-type": "text/event-stream" },
      body: `event: observation\ndata: ${JSON.stringify(observation)}\n\n`,
    });
  });
  await page.route("**/v1/seeds/runs/*", async (route) => {
    const handle = new URL(route.request().url()).pathname.split("/").pop() || "";
    const seedRun = seedByHandle[handle];
    if (!seedRun) {
      await route.continue();
      return;
    }
    await route.fulfill({ status: 200, json: seedRun });
  });
  await page.route("**/v1/fruit", async (route) => {
    await route.fulfill({
      status: 200,
      json: { items: [], counts: { outstanding: 0, unknown: 0, closedUnmerged: 0, merged: 0, total: 0 } },
    });
  });

  await completeOnboarding(page, testApiKey);
  await openWorkPage(page);
  await expect(page.getByTestId("seed-goal")).toHaveText(activeSeed.goal || "");
  const activeWorkbenchContext = page.locator(".chat-head .mono");
  await expect(activeWorkbenchContext).toHaveText(activeId);

  await page.getByTestId("review-completed-seed").click();
  const review = page.getByRole("dialog", { name: "Engineering output review" });
  await expect(review).toBeVisible();
  await expect(page.getByTestId("seed-review-goal")).toHaveText("Completed active Seed");
  await expect(page.getByTestId("review-active-context")).toContainText(activeId);

  const activeEvidenceRequests = evidenceRequests.length;
  for (const tab of ["summary", "changes", "logs", "events", "verification"]) {
    await page.getByTestId(`engineering-tab-${tab}`).click();
  }
  expect(evidenceRequests).toHaveLength(activeEvidenceRequests);

  await page
    .getByRole("button", { name: "Review output for Phytomer tendril-e2e-seed-review-history" })
    .click();
  await expect(page.getByTestId("seed-review-goal")).toHaveText(
    "Historical Seed from another Phytomer",
  );
  await expect(page.getByTestId("review-active-context")).toContainText(activeId);
  await expect(activeWorkbenchContext).toHaveText(activeId);
  await expect(
    page.getByRole("group", { name: "Phytomer e2e-seed-review-history" }).locator(".session-card"),
  ).not.toHaveClass(/session-card active/);
  await expect(
    page.getByRole("group", { name: "Phytomer e2e-seed-review-active" }).locator(".session-card"),
  ).toHaveClass(/session-card active/);
  await page.getByTestId("engineering-tab-changes").click();
  await expect(page.getByTestId("engineering-panel-changes")).toContainText(
    "Unified diff evidence was not captured.",
  );
  await page.getByTestId("engineering-tab-logs").click();
  await expect(page.getByTestId("engineering-panel-logs").getByTestId("seed-logs-unavailable")).toHaveText(
    "Seed log evidence was not captured.",
  );

  const historicalEvidenceRequests = evidenceRequests.length;
  for (const tab of ["summary", "changes", "logs", "events", "verification"]) {
    await page.getByTestId(`engineering-tab-${tab}`).click();
  }
  expect(evidenceRequests).toHaveLength(historicalEvidenceRequests);
  await page.getByRole("navigation", { name: "Primary navigation" }).getByRole("button", { name: "Canopy", exact: true }).click();
  await page.locator(
    `.dashboard-work-list li[data-session-id="${activeId}"] button[aria-label^="Open active Workbench for Phytomer"]`,
  ).click();
  await expect(page.getByRole("heading", { name: "Cultivation", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Engineering output review" })).not.toBeVisible();
  await expect(activeWorkbenchContext).toHaveText(activeId);
});

test("withholds conflicting Fruit provenance and distinguishes missing evidence in Seed review", async ({ page }) => {
  const sessionId = "tendril-e2e-seed-review-conflict";
  const sprout = makeRun(sessionId, "seed-review-conflict-sprout");
  const seedRun: SeedRun = {
    handle: "seed-review-conflict",
    phytomerId: sessionId,
    goal: "Review contradictory Fruit evidence",
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
    branch: "feature/seed-result",
    commit: "d".repeat(40),
    fruitRepository: "example/project",
  };
  const observation: PhytomerObservation = {
    phytomerId: sessionId,
    handle: seedRun.handle,
    status: "settled",
    executionOutcome: "completed",
    verificationOutcome: "passed",
    iterations: 1,
    branch: seedRun.branch,
    commit: seedRun.commit,
    sprouts: [{ runId: sprout.runId, status: "matured" }],
    verificationDiagnostics: [],
  };
  const conflictingFruit: FruitInventoryItem = {
    fruitId: "fruit-seed-review-conflict",
    producerKind: "seed",
    producerIdentity: seedRun.handle,
    phytomerId: sessionId,
    repository: "example/project",
    branch: "feature/conflicting-branch",
    commit: seedRun.commit || "",
    reviewState: "outstanding",
    pullRequest: 77,
    disposition: "unreviewed",
    visibility: "active",
  };
  await mockStemBackend(page, {
    sessions: [makeSession({ sessionId })],
    runsBySession: { [sessionId]: [sprout] },
    eventsBySession: { [sessionId]: [] },
  });
  await page.route("**/v1/phytomers/*/watch", async (route) => {
    await route.fulfill({
      status: 200,
      headers: { "content-type": "text/event-stream" },
      body: `event: observation\ndata: ${JSON.stringify(observation)}\n\n`,
    });
  });
  await page.route("**/v1/seeds/runs/*", async (route) => {
    await route.fulfill({ status: 200, json: seedRun });
  });
  await page.route("**/v1/fruit", async (route) => {
    await route.fulfill({
      status: 200,
      json: {
        items: [conflictingFruit],
        counts: { outstanding: 1, unknown: 0, closedUnmerged: 0, merged: 0, total: 1 },
      },
    });
  });

  await completeOnboarding(page, testApiKey);
  await openWorkPage(page);
  await expect(page.getByTestId("review-completed-seed")).toBeVisible();
  await page.getByTestId("review-completed-seed").click();
  await expect(page.getByRole("dialog", { name: "Engineering output review" }).getByTestId("fruit-git-links-note")).toHaveText(
    "Captured Git provenance conflicts; direct links are withheld.",
  );
  await expect(page.getByRole("dialog", { name: "Engineering output review" }).getByTestId("fruit-review-state")).toContainText(
    "Fruit inventory did not return one matching Seed record.",
  );
  await expect(page.getByRole("dialog", { name: "Engineering output review" }).getByTestId("open-associated-fruit")).toHaveCount(0);
  await expect(page.getByRole("dialog", { name: "Engineering output review" }).getByRole("link", { name: "Repository ↗" })).toHaveCount(0);

  await page.getByTestId("engineering-tab-changes").click();
  await expect(page.getByTestId("engineering-panel-changes")).toContainText(
    "No changed-file paths were captured for this Seed.",
  );
  await expect(page.getByTestId("engineering-panel-changes").getByTestId("seed-diff-unavailable")).toHaveText(
    "Unified diff evidence was not captured.",
  );
  await page.getByTestId("engineering-tab-logs").click();
  await expect(page.getByTestId("engineering-panel-logs").getByTestId("seed-logs-unavailable")).toHaveText(
    "Seed log evidence was not captured.",
  );
  await page.getByTestId("engineering-tab-verification").click();
  await expect(page.getByTestId("engineering-panel-verification")).toContainText(
    "No per-iteration verification diagnostics were recorded.",
  );
});

test.describe("Command Center onboarding", () => {
  test("loads and passes onboarding with a valid API key", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });

    await completeOnboarding(page, testApiKey);

    // The onboarding form is gone and the shell is in its place.
    await expect(page.getByRole("button", { name: "Take root" })).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "Canopy", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Canopy", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("button", { name: "+ Sprout" })).toHaveCount(0);
    await expect(page.getByText("No work has been observed yet.")).toBeVisible();

    // The key collected during onboarding is the one actually sent.
    expect(backend.lastSessionsAuthHeader()).toBe(`Bearer ${testApiKey}`);

    const persistedConnection = await page.evaluate(() => {
      const value = window.localStorage.getItem("opentendril.connection");
      return value
        ? (JSON.parse(value) as {
            state?: { configured?: boolean; apiKey?: string };
          })
        : null;
    });
    expect(persistedConnection?.state).toMatchObject({
      configured: true,
      apiKey: testApiKey,
    });
  });

  test("empty Botanist key cannot complete onboarding", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await page.goto("/");

    const keyInput = page.getByLabel("Botanist key");
    await expect(keyInput).toHaveAttribute("required", "");
    await keyInput.fill("");
    await page.getByRole("button", { name: "Take root" }).click();

    expect(
      await keyInput.evaluate(
        (input) => !(input as HTMLInputElement).checkValidity(),
      ),
    ).toBe(true);
    expect(backend.sessionListReads()).toBe(0);
    await expect(page.getByRole("button", { name: "Uproot" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Take root" })).toBeVisible();
  });

  test("Botanist-key guidance describes browser storage and Stem authentication", async ({
    page,
  }) => {
    await mockStemBackend(page, { sessions: [] });
    await page.goto("/");

    await expect(
      page.getByText(
        "Required. Stored in this browser after successful onboarding and presented to the Stem for Botanist authentication.",
      ),
    ).toBeVisible();
    await expect(page.locator("body")).not.toContainText(
      /leave empty|without authentication|unauthenticated/i,
    );
  });

  test("same-origin onboarding does not ask for a Stem socket path", async ({ page }) => {
    await mockStemBackend(page, { sessions: [] });
    await page.goto("/");
    await expect(page.getByLabel("Stem address")).toHaveValue("");
    await expect(page.getByText(/normal Greenhouse path/)).toBeVisible();
    await expect(page.locator("body")).not.toContainText("stem.sock");
    await expect(page.locator("body")).not.toContainText("/run/opentendril");
    await expect(page.locator("body")).not.toContainText("/var/lib/opentendril-transport");
  });

  test("distinguishes nginx 502 from Botanist 401", async ({ page }) => {
    await page.route("**/health", async (route) => {
      await route.fulfill({ status: 502, body: "Bad Gateway" });
    });
    await page.goto("/");
    await page.getByLabel("Botanist key").fill(testApiKey);
    await page.getByRole("button", { name: "Take root" }).click();
    await expect(
      page.getByText("Greenhouse cannot reach the configured Stem transport"),
    ).toBeVisible();
    await expect(page.getByText("Botanist key rejected")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Uproot" })).toHaveCount(0);
  });

  test("distinguishes nginx 504 from Botanist 401", async ({ page }) => {
    await page.route("**/health", async (route) => {
      await route.fulfill({ status: 504, body: "Gateway Timeout" });
    });
    await page.goto("/");
    await page.getByLabel("Botanist key").fill(testApiKey);
    await page.getByRole("button", { name: "Take root" }).click();
    await expect(
      page.getByText("Greenhouse cannot reach the configured Stem transport"),
    ).toBeVisible();
    await expect(page.getByText("Botanist key rejected")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Uproot" })).toHaveCount(0);
  });

  test("keeps degraded Stem 503 distinct from transport failure", async ({ page }) => {
    await page.route("**/health", async (route) => {
      await route.fulfill({ status: 503, json: { overall: false } });
    });
    await page.goto("/");
    await page.getByLabel("Botanist key").fill(testApiKey);
    await page.getByRole("button", { name: "Take root" }).click();
    await expect(page.getByText("Stem answered but reports degraded health")).toBeVisible();
    await expect(
      page.getByText("Greenhouse cannot reach the configured Stem transport"),
    ).toHaveCount(0);
    await expect(page.getByText("Botanist key rejected")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Uproot" })).toHaveCount(0);
  });

  test("reports Botanist 401 after a reachable Stem health check", async ({ page }) => {
    await page.route("**/health", async (route) => {
      await route.fulfill({ status: 200, json: { overall: true } });
    });
    await page.route("**/v1/sessions", async (route) => {
      await route.fulfill({ status: 401, body: "unauthorized" });
    });
    await page.goto("/");
    await page.getByLabel("Botanist key").fill("wrong-key");
    await page.getByRole("button", { name: "Take root" }).click();
    await expect(page.getByText("Botanist key rejected")).toBeVisible();
    await expect(
      page.getByText("Greenhouse cannot reach the configured Stem transport"),
    ).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Uproot" })).toHaveCount(0);
  });
});

test.describe("Greenhouse application shell", () => {
  test("starts at Home and keeps one connection and one lifecycle observation across page navigation", async ({
    page,
  }, testInfo) => {
    const session = makeSession({ sessionId: "tendril-nav-context" });
    const run: SproutRun = {
      runId: "run-nav-review",
      sessionId: session.sessionId,
      transcript: "review the navigation state",
      status: "matured",
      startedAt: "2026-12-29T00:00:00Z",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [
      {
        fruitId: "fruit-nav-review",
        producerKind: "sprout",
        producerIdentity: "sprout-nav-review",
        repository: "owner/repo",
        branch: "feature/nav-review",
        commit: "abc123",
        reviewState: "outstanding",
        disposition: "unreviewed",
        visibility: "active",
      },
    ];
    let lifecycleReads = 0;
    let fruitReads = 0;
    const requestStarts = new Map<Request, number>();
    const requestDurations: Array<{ method: string; path: string; durationMs: number }> = [];
    page.on("request", (request) => {
      const path = new URL(request.url()).pathname;
      if (path === "/v1/lifecycle" || path === "/v1/fruit") {
        requestStarts.set(request, Date.now());
      }
    });
    page.on("requestfinished", (request) => {
      const startedAt = requestStarts.get(request);
      if (startedAt === undefined) return;
      requestStarts.delete(request);
      requestDurations.push({
        method: request.method(),
        path: new URL(request.url()).pathname,
        durationMs: Math.max(0, Date.now() - startedAt),
      });
    });
    const backend = await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [run] },
      lifecycle,
    });
    await page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      await route.fulfill({ status: 200, json: lifecycle });
    });
    await page.route("**/v1/fruit", async (route) => {
      fruitReads += 1;
      await route.fulfill({
        status: 200,
        json: {
          items: lifecycle.fruit ?? [],
          counts: { outstanding: 1, unknown: 0, closedUnmerged: 0, merged: 0, total: 1 },
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await expect(page.getByRole("heading", { name: "Canopy", exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Canopy", exact: true })).toHaveAttribute(
      "aria-current",
      "page",
    );
    await expect.poll(() => lifecycleReads).toBe(1);
    expect(backend.socketConnections()).toBe(1);

    await openWorkPage(page);
    const activeContext = await page.locator(".chat-head .mono").textContent();
    await page.locator(".session-run-row").click();
    await expect(page.getByRole("dialog", { name: "Engineering output review" })).toBeVisible();

    await openFruitPage(page);
    await expect(page.getByTestId("lifecycle-fruit-row")).toBeVisible();
    await openWorkspacesPage(page);
    await openHomePage(page);
    await openWorkPage(page);

    await expect(page.getByRole("dialog", { name: "Engineering output review" })).toBeVisible();
    await expect(page.locator(".chat-head .mono")).toHaveText(activeContext ?? "");
    expect(lifecycleReads).toBe(1);
    expect(fruitReads).toBe(0);
    expect(backend.socketConnections()).toBe(1);
    await expect.poll(() => requestDurations.length).toBe(1);
    const metricsPath = testInfo.outputPath("lifecycle-navigation-metrics.json");
    const metrics = JSON.stringify(
      {
        fixture: "Playwright mock Stem; not a real-runtime measurement",
        navigation: ["Home", "Work", "Fruit", "Workspaces", "Home", "Work"],
        requests: requestDurations,
        counts: {
          lifecycleInventoryReads: lifecycleReads,
          separateFruitInventoryReads: fruitReads,
          eventBusConnections: backend.socketConnections(),
        },
      },
      null,
      2,
    );
    await writeFile(metricsPath, metrics);
    await testInfo.attach("lifecycle-navigation-metrics.json", {
      path: metricsPath,
      contentType: "application/json",
    });
  });

  test("captures primary pages, lifecycle confirmation, stale evidence, and narrow viewport", async (
    { page },
    testInfo,
  ) => {
    const session = makeSession({ sessionId: "tendril-shell-screenshots" });
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources = [
      { source: "fruit", state: "available", itemCount: 1 },
      { source: "run-workspace", state: "available", itemCount: 0 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ];
    lifecycle.fruit = [
      {
        fruitId: "fruit-shell-screenshot",
        producerKind: "sprout",
        producerIdentity: "sprout-shell-screenshot",
        repository: "opentendril/example",
        branch: "feature/greenhouse-shell",
        commit: "abc1234",
        reviewState: "outstanding",
        disposition: "unreviewed",
        visibility: "active",
      },
    ];
    lifecycle.fruitCounts = {
      outstanding: 1,
      unknown: 0,
      closedUnmerged: 0,
      merged: 0,
      total: 1,
    };

    let lifecycleReads = 0;
    let failNextRead = false;
    await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [makeRun(session.sessionId, "run-shell-screenshot")] },
      lifecycle,
    });
    await page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      if (failNextRead) {
        failNextRead = false;
        await route.fulfill({ status: 503, body: "fixture history unavailable" });
        return;
      }
      await route.fulfill({ status: 200, json: lifecycle });
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await page.screenshot({ path: testInfo.outputPath("home-page.png"), fullPage: true });

    await openWorkPage(page);
    await expect(page.getByRole("heading", { name: "Cultivation", exact: true, level: 1 })).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("work-page.png"), fullPage: true });

    await openFruitPage(page);
    await expect(page.getByTestId("lifecycle-fruit-row")).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("fruit-page.png"), fullPage: true });

    await page.getByTestId("archive-fruit-fruit-shell-screenshot").click();
    await expect(page.getByTestId("fruit-disposition-panel")).toBeVisible();
    await page.setViewportSize({ width: 1280, height: 1100 });
    await page.screenshot({
      path: testInfo.outputPath("lifecycle-confirmation.png"),
      fullPage: true,
    });
    await page.getByTestId("fruit-disposition-panel").getByRole("button", { name: "Cancel" }).click();
    await page.setViewportSize({ width: 1280, height: 720 });

    await openWorkspacesPage(page);
    await page.screenshot({ path: testInfo.outputPath("workspaces-page.png"), fullPage: true });

    await openFruitPage(page);
    failNextRead = true;
    await page.getByRole("button", { name: "Refresh evidence" }).click();
    await expect(page.getByTestId("lifecycle-stale-inventory")).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("stale-evidence.png"), fullPage: true });

    await page.setViewportSize({ width: 390, height: 844 });
    await openWorkPage(page);
    await page.screenshot({ path: testInfo.outputPath("narrow-viewport.png"), fullPage: true });
  });
});

test.describe("Command Center sprout-run observation", () => {
  test("renders structured auth-failure facts without reading the raw error", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-e2e-observe" });
    const run: SproutRun = {
      runId: "step-auth",
      sessionId: session.sessionId,
      stepId: "step-auth",
      provider: "openrouter",
      model: "anthropic/claude-sonnet-4.6",
      status: "withered",
      outcome: "failed",
      failureCategory: "provider-auth-rejected",
      failureStage: "provider-preflight",
      diagnosticCode: "provider-preflight-rejected",
      providerRequestAttempted: true,
      toolInvocations: 0,
      providerDiagnostic: {
        statusCode: 401,
        message: "User not found",
        provider: "openrouter",
      },
      transcript: "investigate the withered run",
      error: "llm returned 401: User not found (provider=openrouter model=anthropic/claude-sonnet-4.6)",
      startedAt: "2026-08-16T12:00:00Z",
      finishedAt: "2026-08-16T12:00:02Z",
    };

    await mockStemBackend(page, { sessions: [session], sproutRuns: [run] });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page.locator(".session-run-row").click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer).toBeVisible();
    await expect(drawer.getByTestId("run-observation")).toBeVisible();
    await drawer.getByTestId("run-observation").locator("summary").click();
    await expect(drawer.locator(".observation-lead")).toHaveText("Withered: provider authentication rejected");
    await expect(drawer.getByText("Failure category", { exact: true })).toBeVisible();
    await expect(drawer.getByText("provider authentication rejected", { exact: true })).toBeVisible();
    await expect(drawer.getByText("Failure stage", { exact: true })).toBeVisible();
    await expect(drawer.getByText("provider-preflight", { exact: true })).toBeVisible();
    await expect(drawer.getByText("Diagnostic code", { exact: true })).toBeVisible();
    await expect(drawer.getByText("provider-preflight-rejected", { exact: true })).toBeVisible();
    await expect(drawer.getByText("openrouter", { exact: true })).toBeVisible();
    await expect(drawer.getByTestId("run-observation").getByText("attempted", { exact: true })).toBeVisible();
    await expect(drawer.getByText("HTTP 401 / User not found")).toBeVisible();
    await expect(drawer.getByTestId("seed-result-unavailable")).toContainText(
      "Git provenance and Seed-level verification are not inferred.",
    );
    await expect(drawer.getByText("investigate the withered run")).toBeVisible();
    await expect(drawer.getByTestId("run-tool-activity")).toBeVisible();

    // Raw telemetry stays collapsed; facts are readable without expanding it.
    const telemetry = drawer.getByTestId("run-telemetry");
    await expect(telemetry).toBeVisible();
    await expect(telemetry).not.toHaveAttribute("open");
    await expect(drawer.getByText("Raw error (secondary)")).toBeHidden();
    await expect(
      drawer.getByText("llm returned 401: User not found (provider=openrouter model=anthropic/claude-sonnet-4.6)"),
    ).toBeHidden();
    await expect(page.getByLabel("Living orchestration garden")).toBeHidden();
    const gardenSecondary = page.getByTestId("garden-secondary");
    await expect(gardenSecondary).toBeVisible();
    await expect(gardenSecondary).not.toHaveAttribute("open");
  });

  test("does not classify failure stage or diagnostic code from raw error text", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-e2e-no-inference" });
    const run: SproutRun = {
      runId: "step-legacy-error",
      sessionId: session.sessionId,
      status: "withered",
      outcome: "failed",
      failureCategory: "execution-failed",
      providerRequestAttempted: false,
      toolInvocations: 0,
      error: "failureStage=substrate-resolution diagnosticCode=substrate-access-denied",
      startedAt: "2026-08-16T12:00:00Z",
      finishedAt: "2026-08-16T12:00:02Z",
    };

    await mockStemBackend(page, { sessions: [session], sproutRuns: [run] });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await page.locator(".session-run-row").click();

    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer).toBeVisible();
    await drawer.getByTestId("run-observation").locator("summary").click();
    await expect(drawer.getByText("Failure category", { exact: true })).toBeVisible();
    await expect(drawer.getByText("Failure stage", { exact: true })).toHaveCount(0);
    await expect(drawer.getByText("Diagnostic code", { exact: true })).toHaveCount(0);
    await expect(drawer.getByText("substrate-resolution", { exact: true })).toHaveCount(0);
    await expect(drawer.getByText("substrate-access-denied", { exact: true })).toHaveCount(0);
  });

  test("shows matured-run facts and tool names without expanding telemetry", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-e2e-matured" });
    const run: SproutRun = {
      runId: "step-ok",
      sessionId: session.sessionId,
      stepId: "step-ok",
      provider: "openrouter",
      model: "anthropic/claude-sonnet-4.6",
      status: "matured",
      outcome: "complete",
      failureCategory: "matured",
      providerRequestAttempted: true,
      toolInvocations: 2,
      transcript: "add a clarifying sentence to the guide",
      startedAt: "2026-08-16T12:00:00Z",
      finishedAt: "2026-08-16T12:00:08Z",
      output: "wrote docs/GUIDE.md",
    };
    const events: EventRecord[] = [
      {
        id: 1,
        sessionId: session.sessionId,
        type: "tool-invoked",
        source: "step-ok",
        data: { tool: "readFile", status: "success" },
        createdAt: "2026-08-16T12:00:02Z",
      },
      {
        id: 2,
        sessionId: session.sessionId,
        type: "tool-invoked",
        source: "step-ok",
        data: { tool: "writeFile", status: "success" },
        createdAt: "2026-08-16T12:00:05Z",
      },
      {
        id: 3,
        sessionId: session.sessionId,
        type: "sprout-matured",
        source: "step-ok",
        data: {
          outcome: "complete",
          filesModified: ["docs/GUIDE.md"],
          toolInvocations: 2,
        },
        createdAt: "2026-08-16T12:00:08Z",
      },
    ];

    await mockStemBackend(page, { sessions: [session], sproutRuns: [run], events });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page.locator(".session-run-row").click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await drawer.getByTestId("run-observation").locator("summary").click();
    await expect(drawer.locator(".observation-lead")).toHaveText("Matured: matured");
    await expect(drawer.getByTestId("run-observation").getByText("complete", { exact: true })).toBeVisible();
    await expect(drawer.getByTestId("run-observation").getByText("docs/GUIDE.md")).toBeVisible();
    await expect(drawer.getByText("add a clarifying sentence to the guide")).toBeVisible();
    await drawer.getByTestId("run-tool-activity").locator("summary").click();
    await expect(drawer.getByText("readFile", { exact: true })).toBeVisible();
    await expect(drawer.getByText("writeFile", { exact: true })).toBeVisible();
    await expect(drawer.getByTestId("run-tool-activity").getByText("success").first()).toBeVisible();
    await expect(drawer.getByTestId("run-telemetry")).not.toHaveAttribute("open");
    await expect(drawer.getByText("wrote docs/GUIDE.md")).toBeHidden();
  });

  test("models the sanitized backend contract with no whisper presentation", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-e2e-private" });
    const run: SproutRun = {
      runId: "step-private",
      sessionId: session.sessionId,
      stepId: "step-private",
      provider: "openrouter",
      model: "anthropic/claude-sonnet-4.6",
      status: "matured",
      outcome: "complete",
      failureCategory: "matured",
      providerRequestAttempted: true,
      toolInvocations: 0,
      transcript: "start thinking",
      startedAt: "2026-08-16T12:00:00Z",
      finishedAt: "2026-08-16T12:00:08Z",
      output: "final sanitized safe evidence",
    };
    const events: EventRecord[] = [
      {
        id: 1,
        sessionId: session.sessionId,
        type: "thought-branch",
        source: "step-private",
        data: { active: true, model: "anthropic/claude-sonnet-4.6" },
        createdAt: "2026-08-16T12:00:02Z",
      },
    ];

    await mockStemBackend(page, { sessions: [session], sproutRuns: [run], events });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page.locator(".session-run-row").click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    
    // UI proves no `.whisper` reasoning presentation exists
    await expect(drawer.locator(".whisper")).toHaveCount(0);
    // UI proves no `private reasoning` text is visible
    await expect(drawer.getByText("private reasoning")).toHaveCount(0);
    await expect(drawer.getByText("<thought>")).toHaveCount(0);
    
    // useful safe run-review evidence remains visible in telemetry.
    const telemetry = drawer.getByTestId("run-telemetry");
    await telemetry.click();
    await expect(drawer.getByText("final sanitized safe evidence")).toBeVisible();
  });
});

test.describe("Command Center EventBus connection", () => {
  test("establishes a live WebSocket connection to the EventBus", async ({ page }) => {
    await mockStemBackend(page, { sessions: [] });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    // wsStatus starts "connecting" and flips to "open" on the mocked
    // socket's onopen. See ui/src/state/store.ts boot() / ui/src/lib/ws.ts.
    await expect(page.getByText("EventBus live")).toBeVisible();
    await expect(page.locator(".greenhouse-topbar .conn-dot.open")).toBeVisible();
  });
});

test.describe("Command Center session rail", () => {
  test("renders sessions from the mocked /v1/sessions response", async ({ page }) => {
    const sessions = [
      makeSession({ sessionId: "tendril-e2e-alpha", origin: "cli" }),
      makeSession({ sessionId: "tendril-e2e-beta", origin: "mcp" }),
    ];
    await mockStemBackend(page, { sessions });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    const cards = page.locator(".session-card");
    await expect(cards).toHaveCount(2);

    // shortId() strips the "tendril-" prefix (ui/src/components/SessionRail.tsx).
    await expect(page.getByText("e2e-alpha", { exact: true })).toBeVisible();
    await expect(page.getByText("e2e-beta", { exact: true })).toBeVisible();
    await expect(cards.first().getByText("cli", { exact: true })).toBeVisible();
    await expect(cards.last().getByText("mcp", { exact: true })).toBeVisible();

    // The empty-state copy must not appear alongside real sessions.
    await expect(page.getByText("No work observed yet")).toHaveCount(0);
  });

  test("shows the empty state when the Stem has no sessions", async ({ page }) => {
    await mockStemBackend(page, { sessions: [] });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await expect(page.locator(".session-card")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "Cultivation", exact: true, level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: "+ Sprout" })).toHaveCount(0);
    await expect(
      page.getByText(
        "No work observed yet. Start new work in the Workbench, or activity from CLI, MCP, and REST will appear here.",
      ),
    ).toBeVisible();
  });
});

test.describe("Command Center cross-Phytomer run discovery", () => {
  test("shows runs from supported origins beneath their Phytomers without changing the active ChatPanel", async ({
    page,
  }) => {
    const sessions = [
      makeSession({
        sessionId: "tendril-e2e-cli",
        origin: "cli",
        lastActiveAt: "2026-09-04T00:00:00Z",
      }),
      makeSession({
        sessionId: "tendril-e2e-rest",
        origin: "rest",
        lastActiveAt: "2026-09-03T00:00:00Z",
      }),
      makeSession({
        sessionId: "tendril-e2e-ws",
        origin: "ws",
        lastActiveAt: "2026-09-02T00:00:00Z",
      }),
      makeSession({
        sessionId: "tendril-e2e-mcp",
        origin: "mcp",
        lastActiveAt: "2026-09-01T00:00:00Z",
      }),
    ];
    const runsBySession = Object.fromEntries(
      sessions.map((session) => [
        session.sessionId,
        [makeRun(session.sessionId, `run-${session.origin}`)],
      ]),
    );
    const mcpSession = sessions[3];
    const mcpRun = runsBySession[mcpSession.sessionId][0];
    const backend = await mockStemBackend(page, {
      sessions,
      runsBySession,
      eventsBySession: {
        [sessions[0].sessionId]: [],
        [mcpSession.sessionId]: [makeEvent(mcpSession.sessionId, mcpRun.runId, 41)],
      },
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await expect(page.locator(".session-run-row")).toHaveCount(4);
    await expect(page.locator(".runs .run-row")).toHaveCount(1);
    await expect(page.locator(".runs .run-row")).toContainText("run-cli");
    for (const session of sessions) {
      const group = page.getByRole("group", {
        name: `Phytomer ${session.sessionId.replace(/^tendril-/, "")}`,
      });
      await expect(group.locator(".session-run-row")).toHaveCount(1);
      await expect(group.locator(".origin-chip")).toHaveText(session.origin);
    }
    await expect(page.locator(".session-group button button")).toHaveCount(0);

    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for run-mcp in Phytomer e2e-mcp",
      })
      .click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.locator("h2")).toHaveText("transcript for run-mcp");
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
    await expect(drawer.locator(".tool-name")).toHaveText("readFile");
    await expect(page.locator(".chat-head .mono")).toHaveText(sessions[0].sessionId);
    expect(backend.eventReads()).toContain(mcpSession.sessionId);
  });

  test("bounds boot hydration to the ten most recent Phytomers selected by lastActiveAt", async ({
    page,
  }) => {
    const allSessions = Array.from({ length: 14 }, (_, index) =>
      makeSession({
        sessionId: `tendril-e2e-set-${index}`,
        origin: ["cli", "rest", "ws", "mcp"][index % 4],
        lastActiveAt: new Date(Date.UTC(2026, 0, index + 1)).toISOString(),
      }),
    );
    const sorted = [...allSessions].sort(
      (a, b) => Date.parse(b.lastActiveAt) - Date.parse(a.lastActiveAt),
    );
    const responseOrder = [sorted[0], sorted[13], ...sorted.slice(1, 10), ...sorted.slice(10, 13)];
    const recentIds = sorted.slice(0, 10).map((session) => session.sessionId);
    const runsBySession = Object.fromEntries(
      allSessions.map((session, index) => [
        session.sessionId,
        [makeRun(session.sessionId, `set-run-${index}`)],
      ]),
    );
    const backend = await mockStemBackend(page, {
      sessions: responseOrder,
      runsBySession,
      runDelayMs: 60,
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await expect(page.locator(".session-run-row")).toHaveCount(10);
    expect(backend.runReads()).toHaveLength(10);
    expect(new Set(backend.runReads())).toEqual(new Set(recentIds));
    expect(backend.runReads()).not.toContain(sorted[13].sessionId);
    expect(backend.maxConcurrentRunReads()).toBeLessThanOrEqual(3);

    const oldSession = sorted[13];
    const oldRun = runsBySession[oldSession.sessionId][0];
    const oldCard = page
      .locator(".session-card")
      .filter({ hasText: oldSession.sessionId.replace(/^tendril-/, "") });
    await oldCard.click();
    await expect(page.locator(".runs .run-row")).toHaveCount(1);
    await expect(page.locator(".runs .run-row")).toContainText(oldRun.transcript ?? "");
    await expect(page.locator(".chat-head .mono")).toHaveText(oldSession.sessionId);
    expect(backend.runReads().filter((id) => id === oldSession.sessionId)).toHaveLength(1);
  });

  test("refreshes a known Phytomer outside the boot set from canonical run data", async ({
    page,
  }) => {
    const sessions = Array.from({ length: 12 }, (_, index) =>
      makeSession({
        sessionId: `tendril-e2e-live-${index}`,
        lastActiveAt: new Date(Date.UTC(2026, 2, 12 - index)).toISOString(),
      }),
    );
    const outside = sessions[sessions.length - 1];
    const runsBySession = Object.fromEntries(
      sessions.map((session) => [session.sessionId, [] as SproutRun[]]),
    );
    const backend = await mockStemBackend(page, { sessions, runsBySession });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.locator(".session-run-row")).toHaveCount(0);

    const canonicalRun = makeRun(outside.sessionId, "canonical-live-run", "running");
    backend.setRuns(outside.sessionId, [canonicalRun]);
    const initialSessionReads = backend.sessionListReads();
    backend.emit({
      type: "sprout-matured",
      sessionId: outside.sessionId,
      source: canonicalRun.stepId,
      data: { status: "matured" },
    });

    await expect
      .poll(() => backend.runReads().filter((id) => id === outside.sessionId).length)
      .toBe(1);
    const group = page.getByRole("group", { name: "Phytomer e2e-live-11" });
    await expect(group.locator(".session-run-row")).toHaveCount(1);
    await expect(group.locator(".session-run-dot.running")).toBeVisible();
    expect(backend.sessionListReads()).toBe(initialSessionReads);
  });

  test("refreshes an unknown Phytomer before its targeted run discovery", async ({
    page,
  }) => {
    const active = makeSession({ sessionId: "tendril-e2e-known" });
    const newlyObserved = makeSession({
      sessionId: "tendril-e2e-new-mcp",
      origin: "mcp",
      lastActiveAt: "2026-09-25T00:00:00Z",
    });
    const backend = await mockStemBackend(page, {
      sessions: [active],
      runsBySession: { [active.sessionId]: [] },
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    backend.setSessions([active, newlyObserved]);
    backend.setRuns(newlyObserved.sessionId, [
      makeRun(newlyObserved.sessionId, "newly-observed-run"),
    ]);
    const start = backend.requestOrder().length;
    backend.emit({
      type: "sprout-emerged",
      sessionId: newlyObserved.sessionId,
      source: "newly-observed-run",
    });

    await expect(
      page.getByRole("button", {
        name: "Open Sprout run transcript for newly-observed-run in Phytomer e2e-new-mcp",
      }),
    ).toBeVisible();
    const requests = backend.requestOrder().slice(start);
    const sessionRefreshIndex = requests.indexOf("sessions");
    const runRefreshIndex = requests.indexOf(`runs/${newlyObserved.sessionId}`);
    expect(sessionRefreshIndex).toBeGreaterThanOrEqual(0);
    expect(runRefreshIndex).toBeGreaterThan(sessionRefreshIndex);
  });

  test("fetches current persisted evidence for a run discovered after evidence was cached", async ({
    page,
  }) => {
    const active = makeSession({ sessionId: "tendril-e2e-evidence-refresh" });
    const priorRun = makeRun(active.sessionId, "prior-evidence-run");
    const backend = await mockStemBackend(page, {
      sessions: [active],
      runsBySession: { [active.sessionId]: [] },
      eventsBySession: {
        [active.sessionId]: [makeEvent(active.sessionId, priorRun.runId, 71)],
      },
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect
      .poll(() => backend.completedEventReads().filter((id) => id === active.sessionId).length)
      .toBe(1);
    await expect
      .poll(() => backend.runReads().filter((id) => id === active.sessionId).length)
      .toBe(1);

    const discoveredRun = makeRun(active.sessionId, "later-canonical-run");
    backend.setRuns(active.sessionId, [discoveredRun]);
    backend.setEvents(active.sessionId, [
      makeEvent(active.sessionId, discoveredRun.runId, 72),
    ]);
    backend.emit({
      type: "sprout-matured",
      sessionId: active.sessionId,
      source: discoveredRun.stepId,
      data: { status: "matured" },
    });
    const sessionGroup = page.getByRole("group", { name: "Phytomer e2e-evidence-refresh" });
    const runRow = sessionGroup.locator(".session-run-row");
    await expect(runRow).toHaveCount(1);

    const release = backend.holdEvents(active.sessionId);
    await runRow.click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "loading",
    );
    await expect
      .poll(() => backend.eventReads().filter((id) => id === active.sessionId).length)
      .toBe(2);
    expect(
      backend.completedEventReads().filter((id) => id === active.sessionId),
    ).toHaveLength(1);

    release();
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
    await expect(drawer.locator(".tool-name")).toHaveText("readFile");
  });

  test("shows loading evidence until persisted observation data arrives", async ({
    page,
  }) => {
    const active = makeSession({ sessionId: "tendril-e2e-evidence-active" });
    const background = makeSession({
      sessionId: "tendril-e2e-evidence-mcp",
      origin: "mcp",
      lastActiveAt: "2026-09-02T00:00:00Z",
    });
    const run = makeRun(background.sessionId, "evidence-run");
    const backend = await mockStemBackend(page, {
      sessions: [active, background],
      runsBySession: {
        [active.sessionId]: [],
        [background.sessionId]: [run],
      },
      eventsBySession: {
        [active.sessionId]: [],
        [background.sessionId]: [makeEvent(background.sessionId, run.runId, 52)],
      },
    });
    const release = backend.holdEvents(background.sessionId);
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for evidence-run in Phytomer e2e-evidence-mcp",
      })
      .click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "loading",
    );
    await expect(drawer.getByTestId("run-evidence")).toHaveText(
      "Loading persisted observation evidence...",
    );
    await expect
      .poll(() => backend.eventReads().filter((id) => id === background.sessionId).length)
      .toBe(1);

    release();
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
    await expect(drawer.locator(".tool-name")).toHaveText("readFile");
  });

  test("makes a persisted evidence failure explicit", async ({ page }) => {
    const active = makeSession({ sessionId: "tendril-e2e-error-active" });
    const background = makeSession({ sessionId: "tendril-e2e-error-run", origin: "mcp" });
    const backend = await mockStemBackend(page, {
      sessions: [active, background],
      runsBySession: {
        [active.sessionId]: [],
        [background.sessionId]: [makeRun(background.sessionId, "error-run")],
      },
    });
    backend.failEvents(background.sessionId);
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for error-run in Phytomer e2e-error-run",
      })
      .click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "error",
    );
    await expect(
      drawer.getByText("The Stem could not provide persisted events."),
    ).toBeVisible();
    await drawer.getByTestId("engineering-tab-events").click();
    await expect(drawer.getByText("Persisted event evidence is unavailable.")).toBeVisible();
    await expect(drawer.getByText("No persisted events share this run's captured step identity.")).toHaveCount(0);
  });

  test("prevents an older evidence request from replacing a newer selected run", async ({
    page,
  }) => {
    const active = makeSession({ sessionId: "tendril-e2e-stale-active" });
    const first = makeSession({ sessionId: "tendril-e2e-stale-first" });
    const second = makeSession({ sessionId: "tendril-e2e-stale-second" });
    const backend = await mockStemBackend(page, {
      sessions: [active, first, second],
      runsBySession: {
        [active.sessionId]: [],
        [first.sessionId]: [makeRun(first.sessionId, "first-run")],
        [second.sessionId]: [makeRun(second.sessionId, "second-run")],
      },
      eventsBySession: {
        [active.sessionId]: [],
        [first.sessionId]: [makeEvent(first.sessionId, "first-run", 61)],
        [second.sessionId]: [makeEvent(second.sessionId, "second-run", 62)],
      },
    });
    const releaseFirst = backend.holdEvents(first.sessionId);
    const releaseSecond = backend.holdEvents(second.sessionId);
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for first-run in Phytomer e2e-stale-first",
      })
      .click();
    await expect(page.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "loading",
    );
    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for second-run in Phytomer e2e-stale-second",
      })
      .click();
    await expect(page.getByRole("dialog").locator("h2")).toHaveText("transcript for second-run");
    await expect
      .poll(() => backend.eventReads().filter((id) => id === second.sessionId).length)
      .toBe(1);

    releaseSecond();
    await expect(page.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
    releaseFirst();
    await expect
      .poll(() => backend.completedEventReads().filter((id) => id === first.sessionId).length)
      .toBe(1);
    await expect(page.getByRole("dialog").locator("h2")).toHaveText("transcript for second-run");
    await expect(page.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
  });

  test("prevents an evidence response from reopening a closed drilldown", async ({
    page,
  }) => {
    const active = makeSession({ sessionId: "tendril-e2e-close-active" });
    const background = makeSession({ sessionId: "tendril-e2e-close-run" });
    const backend = await mockStemBackend(page, {
      sessions: [active, background],
      runsBySession: {
        [active.sessionId]: [],
        [background.sessionId]: [makeRun(background.sessionId, "closing-run")],
      },
    });
    const release = backend.holdEvents(background.sessionId);
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for closing-run in Phytomer e2e-close-run",
      })
      .click();
    await expect(page.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "loading",
    );
    await page.getByRole("button", { name: "Close review" }).click();
    await expect(page.getByRole("dialog", { name: "Engineering output review" })).toHaveCount(0);

    release();
    await expect
      .poll(() => backend.completedEventReads().filter((id) => id === background.sessionId).length)
      .toBe(1);
    await expect(page.getByRole("dialog", { name: "Engineering output review" })).toHaveCount(0);
  });

  test("re-hydrates recent run discovery after the EventBus reconnects", async ({ page }) => {
    const active = makeSession({ sessionId: "tendril-e2e-reconnect-active" });
    const background = makeSession({
      sessionId: "tendril-e2e-reconnect-mcp",
      origin: "mcp",
    });
    const backend = await mockStemBackend(page, {
      sessions: [active, background],
      runsBySession: {
        [active.sessionId]: [],
        [background.sessionId]: [makeRun(background.sessionId, "reconnect-run")],
      },
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.locator(".session-run-row")).toHaveCount(1);
    const initialRunReads = backend.runReads().length;

    await backend.disconnectSocket();
    await expect(page.locator(".greenhouse-topbar .conn-dot.closed")).toBeVisible();
    await expect(page.getByText("EventBus live")).toBeVisible({ timeout: 8_000 });
    await expect
      .poll(() => backend.runReads().length, { timeout: 8_000 })
      .toBeGreaterThan(initialRunReads);
    await expect(
      page.getByRole("button", {
        name: "Open Sprout run transcript for reconnect-run in Phytomer e2e-reconnect-mcp",
      }),
    ).toBeVisible();
  });

  test("refreshes evidence for a newly re-hydrated run when prior evidence was cached", async ({
    page,
  }) => {
    const cached = makeSession({
      sessionId: "tendril-e2e-reconnect-evidence",
      lastActiveAt: "2026-09-03T00:00:00Z",
    });
    const active = makeSession({
      sessionId: "tendril-e2e-reconnect-active-session",
      lastActiveAt: "2026-09-04T00:00:00Z",
    });
    const priorRun = makeRun(cached.sessionId, "pre-reconnect-run");
    const backend = await mockStemBackend(page, {
      sessions: [cached, active],
      runsBySession: {
        [cached.sessionId]: [],
        [active.sessionId]: [],
      },
      eventsBySession: {
        [cached.sessionId]: [makeEvent(cached.sessionId, priorRun.runId, 81)],
        [active.sessionId]: [],
      },
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect
      .poll(() => backend.completedEventReads().filter((id) => id === cached.sessionId).length)
      .toBe(1);
    await expect
      .poll(() => backend.runReads().filter((id) => id === cached.sessionId).length)
      .toBe(1);

    await page
      .getByRole("group", { name: "Phytomer e2e-reconnect-active-session" })
      .locator(".session-card")
      .click();
    await expect(page.locator(".chat-head .mono")).toHaveText(active.sessionId);
    await expect
      .poll(() => backend.completedEventReads().filter((id) => id === active.sessionId).length)
      .toBe(1);

    const discoveredRun = makeRun(cached.sessionId, "post-reconnect-run");
    backend.setRuns(cached.sessionId, [discoveredRun]);
    backend.setEvents(cached.sessionId, [
      makeEvent(cached.sessionId, discoveredRun.runId, 82),
    ]);
    const priorRunReadCount = backend.runReads().filter((id) => id === cached.sessionId).length;

    await backend.disconnectSocket();
    await expect(page.locator(".greenhouse-topbar .conn-dot.closed")).toBeVisible();
    await expect(page.getByText("EventBus live")).toBeVisible({ timeout: 8_000 });
    await expect
      .poll(
        () => backend.runReads().filter((id) => id === cached.sessionId).length,
        { timeout: 8_000 },
      )
      .toBeGreaterThan(priorRunReadCount);

    const cachedGroup = page.getByRole("group", {
      name: "Phytomer e2e-reconnect-evidence",
    });
    const runRow = cachedGroup.locator(".session-run-row");
    await expect(runRow).toHaveCount(1);
    const release = backend.holdEvents(cached.sessionId);
    await runRow.click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "loading",
    );
    await expect
      .poll(() => backend.eventReads().filter((id) => id === cached.sessionId).length)
      .toBe(2);
    release();

    await expect(drawer.getByTestId("run-evidence")).toHaveAttribute(
      "data-evidence-state",
      "ready",
    );
    await expect(drawer.locator(".tool-name")).toHaveText("readFile");
    await expect(page.locator(".chat-head .mono")).toHaveText(active.sessionId);
  });
});

test.describe("Command Center Substrate binding", () => {
  test("offers configured Substrates and does not bind one through session preferences", async ({
    page,
  }) => {
    const session = makeSession({
      sessionId: "tendril-e2e-soil",
      preferences: {},
    });
    const backend = await mockStemBackend(page, { sessions: [session] });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);

    await expect(page.getByText("no substrate", { exact: true })).toBeVisible();
    await expect(page.getByLabel("Substrate")).toBeVisible();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Substrate").blur();

    expect(backend.lastPreferencePatch()).toBeUndefined();
    await expect(page.getByText("unbound", { exact: true })).toHaveCount(0);
    await expect(page.getByText("bound: opentendril")).toHaveCount(0);
  });
});

const uuidPattern =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

function sseFrame(observation: Record<string, unknown>): string {
  return `event: observation\ndata: ${JSON.stringify(observation)}\n\n`;
}

function phytomerIdFromPath(url: string): string {
  const match = /\/v1\/phytomers\/([^/]+)\/watch$/.exec(new URL(url).pathname);
  return match ? decodeURIComponent(match[1]) : "";
}

interface ServedSeed {
  phytomerId: string;
  handle: string;
  goal: string;
  status: string;
  executionOutcome?: string;
  verificationOutcome?: string;
  durableExecutionOutcome?: string;
  durableVerificationOutcome?: string;
  substrate?: string;
  iterations?: number;
  branch?: string;
  commit?: string;
  fruitRepository?: string;
  fruitPublicationState?: string;
  diff?: string;
  logs?: string;
  terrariumProvider?: string;
  omitTerrarium?: boolean;
  provider?: string;
  model?: string;
  failureCategory?: string;
  failureStage?: string;
  diagnosticCode?: string;
  providerDiagnostic?: Record<string, unknown>;
  verificationDiagnostics?: Array<Record<string, unknown>>;
  publicationDiagnostic?: Record<string, unknown>;
  ssePrelude?: string;
}

async function serveSeed(page: Page, seed: ServedSeed): Promise<{ watches: () => Request[] }> {
  const watches: Request[] = [];
  await page.route(
    (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
    async (route) => {
      const request = route.request();
      watches.push(request);
      if (phytomerIdFromPath(request.url()) !== seed.phytomerId) {
        await route.fulfill({
          status: 404,
          body: "no seed growth is associated with this phytomer",
        });
        return;
      }
      const sprout: Record<string, unknown> = {
        runId: "run-observed",
        status: seed.status === "running" ? "running" : "matured",
        provider: seed.provider ?? "grok",
        model: seed.model ?? "grok-4",
      };
      if (seed.failureCategory !== undefined) sprout.failureCategory = seed.failureCategory;
      if (seed.failureStage !== undefined) sprout.failureStage = seed.failureStage;
      if (seed.diagnosticCode !== undefined) sprout.diagnosticCode = seed.diagnosticCode;
      if (seed.providerDiagnostic !== undefined) sprout.providerDiagnostic = seed.providerDiagnostic;
      if (!seed.omitTerrarium) sprout.terrariumProvider = seed.terrariumProvider ?? "docker";
      const observation: Record<string, unknown> = {
        handle: seed.handle,
        phytomerId: seed.phytomerId,
        substrate: seed.substrate ?? "opentendril",
        status: seed.status,
        iterations: seed.iterations ?? 1,
        sprouts: [sprout],
      };
      if (seed.branch) observation.branch = seed.branch;
      if (seed.commit) observation.commit = seed.commit;
      if (seed.executionOutcome !== undefined) observation.executionOutcome = seed.executionOutcome;
      if (seed.verificationOutcome !== undefined) observation.verificationOutcome = seed.verificationOutcome;
      if (seed.verificationDiagnostics) {
        observation.verificationDiagnostics = seed.verificationDiagnostics;
      }
      if (seed.publicationDiagnostic) observation.publicationDiagnostic = seed.publicationDiagnostic;
      await route.fulfill({
        status: 200,
        headers: {
          "content-type": "text/event-stream",
          "cache-control": "no-cache",
        },
        body: `${seed.ssePrelude ?? ""}${sseFrame(observation)}`,
      });
    },
  );
  await page.route(
    (url) => /\/v1\/seeds\/runs\/[^/]+$/.test(new URL(url).pathname),
    async (route) => {
      await route.fulfill({
        status: 200,
        json: {
          handle: seed.handle,
          phytomerId: seed.phytomerId,
          substrate: seed.substrate ?? "opentendril",
          goal: seed.goal,
          status: seed.status,
          executionOutcome: seed.durableExecutionOutcome ?? seed.executionOutcome,
          verificationOutcome: seed.durableVerificationOutcome ?? seed.verificationOutcome,
          iterations: seed.iterations ?? 1,
          branch: seed.branch,
          commit: seed.commit,
          fruitRepository: seed.fruitRepository,
          fruitPublicationState: seed.fruitPublicationState,
          diff: seed.diff,
          logs: seed.logs,
          verificationDiagnostics: seed.verificationDiagnostics,
          publicationDiagnostic: seed.publicationDiagnostic,
          startedAt: "2026-09-26T00:00:00Z",
        },
      });
    },
  );
  return { watches: () => watches };
}

async function stableWatchCount(read: () => number, expected: number) {
  const started = Date.now();
  await expect
    .poll(() => {
      const count = read();
      if (count !== expected) return count;
      return Date.now() - started >= 400 ? expected : -1;
    })
    .toBe(expected);
}

const unresolvedRetryStorageKey = "opentendril.unresolvedSeedRetry";

async function unresolvedRetryEnvelope(
  page: Page,
): Promise<{ request?: Record<string, unknown>; message?: string } | null> {
  return page.evaluate((key) => {
    const raw = sessionStorage.getItem(key);
    if (!raw) return null;
    return JSON.parse(raw) as { request?: Record<string, unknown>; message?: string };
  }, unresolvedRetryStorageKey);
}

test.describe("Canonical Seed workbench", () => {
  test("parses Phytomer observation frames split across byte chunks", async () => {
    const encoder = new TextEncoder();
    const parts = [
      "event: observa",
      'tion\r\ndata: {"handle":"seed-1","status":"run',
      'ning","iterations":2}\n',
      "\n: comment\nid: 7\nretry: 1000\nfoo: ignored\nevent: heartbeat\ndata: ignore-me\n\n",
      'event: error\ndata: {"error":"watch closed"}',
    ];
    const events: string[] = [];
    const observations: Array<Record<string, unknown>> = [];
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        for (const part of parts) controller.enqueue(encoder.encode(part));
        controller.close();
      },
    });

    await expect(
      readSSEFrames(stream, (frame) => {
        events.push(frame.event);
        if (frame.event === "observation") observations.push(JSON.parse(frame.data) as Record<string, unknown>);
        if (frame.event === "error") throw new Error(frame.data);
      }),
    ).rejects.toThrow(/watch closed/);

    expect(events).toEqual(["observation", "heartbeat", "error"]);
    expect(observations).toEqual([
      { handle: "seed-1", status: "running", iterations: 2 },
    ]);
  });

  test("dispatches normal work without verifier controls and does not call chat completions", async ({
    page,
  }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    const grows: Array<Record<string, unknown>> = [];
    const chatCalls: string[] = [];
    page.on("request", (request) => {
      if (request.url().includes("/v1/chat/completions")) chatCalls.push(request.url());
    });
    const surface = await serveSeed(page, {
      phytomerId: "tendril-canonical-1",
      handle: "seed-canonical-1",
      goal: "make the tests pass",
      status: "running",
      substrate: "opentendril",
      iterations: 1,
      terrariumProvider: "docker",
      provider: "grok",
      model: "grok-4",
      ssePrelude:
        ": comment\nid: 9\nretry: 1000\nfoo: ignored\nevent: heartbeat\ndata: ignore-me\n\n",
    });
    await page.route("**/v1/seeds/grow", async (route) => {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      grows.push(body);
      backend.setSessions([
        makeSession({ sessionId: "tendril-canonical-1", origin: "rest" }),
      ]);
      await route.fulfill({
        status: 202,
        json: {
          handle: "seed-canonical-1",
          phytomerId: "tendril-canonical-1",
          status: "running",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await expect(page.locator(".verifier-fields")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Add argument" })).toHaveCount(0);
    await expect(page.getByTestId("seed-bounds")).not.toHaveAttribute("open");
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill("make the tests pass");
    await page.getByTestId("seed-bounds").locator("summary").click();
    await page.getByLabel("Max iterations").fill("99");
    await page.getByLabel("Timeout seconds").fill("30");
    await page.getByRole("button", { name: "Start work" }).click();

    await expect(page.getByTestId("seed-goal")).toHaveText("make the tests pass");
    await expect(page.locator(".chat-head .mono")).toHaveText("tendril-canonical-1");
    await expect(page.getByTestId("terrarium-provider")).toContainText("Docker");
    await expect(page.getByTestId("terrarium-provider-note")).toHaveCount(0);
    await expect(page.getByTestId("seed-model")).toContainText("grok / grok-4");
    expect(chatCalls).toEqual([]);
    expect(grows).toHaveLength(1);
    expect(grows[0]).toMatchObject({
      substrate: "opentendril",
      goal: "make the tests pass",
      detached: true,
      origin: "rest",
      maxIterations: 99,
      timeoutSeconds: 30,
    });
    expect(grows[0]).not.toHaveProperty("verify");
    expect(grows[0].idempotencyKey).toEqual(expect.stringMatching(uuidPattern));
    expect(grows[0].idempotencyKey).not.toContain("make the tests pass");
    expect(grows[0].idempotencyKey).not.toContain("opentendril");
    expect(new Set(grows.map((body) => body.idempotencyKey)).size).toBe(1);
    const watch = surface.watches()[0];
    expect(watch.headers().authorization).toBe(`Bearer ${testApiKey}`);
    expect(watch.url()).not.toContain(testApiKey);
    expect(watch.url()).not.toContain("key=");
    await stableWatchCount(() => surface.watches().length, 1);
  });

  test("aborts the prior watch when active work changes and does not double-watch it", async ({
    page,
  }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    const watches: Array<{ id: string; request: Request }> = [];
    let growCount = 0;
    await page.route("**/v1/seeds/grow", async (route) => {
      growCount += 1;
      const id = growCount === 1 ? "tendril-watch-a" : "tendril-watch-b";
      backend.setSessions([makeSession({ sessionId: id, origin: "rest" })]);
      await route.fulfill({
        status: 202,
        json: { handle: `seed-${growCount}`, phytomerId: id, status: "running" },
      });
    });
    await page.route(
      (url) => /\/v1\/seeds\/runs\/[^/]+$/.test(new URL(url).pathname),
      async (route) => {
        const handle = decodeURIComponent(
          new URL(route.request().url()).pathname.split("/").pop() ?? "",
        );
        const phytomerId = handle === "seed-1" ? "tendril-watch-a" : "tendril-watch-b";
        await route.fulfill({
          status: 200,
          json: {
            handle,
            phytomerId,
            substrate: "opentendril",
            goal: handle === "seed-1" ? "first task" : "second task",
            status: "running",
            iterations: 0,
            startedAt: "2026-09-26T00:00:00Z",
          },
        });
      },
    );
    await page.route(
      (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
      async (route) => {
        const request = route.request();
        const id = phytomerIdFromPath(request.url());
        watches.push({ id, request });
        if (id === "tendril-watch-a") {
          await new Promise<void>((resolve) => {
            const timer = setInterval(() => {
              if (request.failure()) {
                clearInterval(timer);
                resolve();
              }
            }, 20);
            setTimeout(() => {
              clearInterval(timer);
              resolve();
            }, 8000);
          });
          try {
            await route.fulfill({ status: 204, body: "" });
          } catch {
            // The page already aborted this watch.
          }
          return;
        }
        await route.fulfill({
          status: 200,
          headers: { "content-type": "text/event-stream" },
          body: sseFrame({
            handle: "seed-2",
            phytomerId: id,
            substrate: "opentendril",
            status: "running",
            iterations: 0,
            sprouts: [],
          }),
        });
      },
    );

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill("first task");
    await page.getByRole("button", { name: "Start work" }).click();
    await expect(page.getByTestId("seed-goal")).toHaveText("first task");
    await expect.poll(() => watches.filter((watch) => watch.id === "tendril-watch-a").length).toBe(1);
    await page.locator(".session-card").click();
    await stableWatchCount(
      () => watches.filter((watch) => watch.id === "tendril-watch-a").length,
      1,
    );

    await page.getByRole("button", { name: "New work" }).click();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill("second task");
    await page.getByRole("button", { name: "Start work" }).click();
    await expect
      .poll(() => watches.find((watch) => watch.id === "tendril-watch-a")?.request.failure())
      .toBeTruthy();
    expect(watches.filter((watch) => watch.id === "tendril-watch-a")).toHaveLength(1);
    await expect.poll(() => watches.some((watch) => watch.id === "tendril-watch-b")).toBe(true);
    expect(growCount).toBe(2);
  });

  test("a terminal observation closes the watch", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-terminal", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    const surface = await serveSeed(page, {
      phytomerId: "tendril-terminal",
      handle: "seed-terminal",
      goal: "finish the bounded task",
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "not-requested",
      iterations: 2,
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-goal")).toHaveText("finish the bounded task");
    await expect(page.getByTestId("seed-status")).toHaveText("settled");
    await expect(page.getByTestId("execution-outcome")).toHaveText("completed");
    await expect(page.getByTestId("verification-outcome")).toHaveText("not-requested");
    await expect(page.getByTestId("verification-outcome")).not.toHaveText("passed");
    await expect(page.getByTestId("verification-diagnostics")).toContainText(
      "No per-iteration verification diagnostics",
    );
    await expect(page.getByTestId("continuation-form")).toHaveCount(0);
    await expect(page.getByTestId("fruit-absent")).toBeVisible();
    await stableWatchCount(() => surface.watches().length, 1);
  });

  test("shows a recorded host boundary and a missing provider as unknown", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-boundary", origin: "rest" });
    const dockerRun = {
      ...makeRun(session.sessionId, "docker-run"),
      terrariumProvider: "docker",
    };
    await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [dockerRun] },
      eventsBySession: { [session.sessionId]: [makeEvent(session.sessionId, "docker-run", 7)] },
    });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-boundary",
      goal: "inspect the boundary",
      status: "running",
      terrariumProvider: "host",
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("terrarium-provider")).toContainText("Host execution");
    await expect(page.getByTestId("terrarium-provider-note")).toHaveText(
      "Host execution bypasses Terrarium isolation.",
    );
    await page.locator(".runs .run-row").click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-terrarium-provider")).toContainText("Docker");
    await expect(drawer.getByTestId("run-terrarium-provider")).not.toContainText(
      "bypasses Terrarium isolation",
    );
    await expect(page.locator(".chat-head .mono")).toHaveText(session.sessionId);
  });

  test("leaves an absent Terrarium provider unknown on the workbench and the run", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-unknown-boundary", origin: "cli" });
    const run = makeRun(session.sessionId, "unknown-provider-run");
    await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [run] },
    });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-unknown-boundary",
      goal: "historical provider",
      status: "running",
      omitTerrarium: true,
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("terrarium-provider")).toContainText("Unknown");
    await expect(page.getByTestId("terrarium-provider-note")).toHaveCount(0);
    await expect(page.getByTestId("terrarium-provider")).not.toContainText("Docker");
    await page.locator(".runs .run-row").click();
    const drawer = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(drawer.getByTestId("run-terrarium-provider")).toContainText("Unknown");
  });

  test("continues the running Seed and shows a terminal-race rejection without starting another Seed", async ({
    page,
  }) => {
    const seedSession = makeSession({
      sessionId: "tendril-seed-live",
      origin: "rest",
      lastActiveAt: "2026-09-04T00:00:00Z",
    });
    const historical = makeSession({
      sessionId: "tendril-historical",
      origin: "mcp",
      lastActiveAt: "2026-09-01T00:00:00Z",
    });
    const historicalRun = makeRun(historical.sessionId, "run-hist");
    await mockStemBackend(page, {
      sessions: [seedSession, historical],
      runsBySession: {
        [seedSession.sessionId]: [],
        [historical.sessionId]: [historicalRun],
      },
      eventsBySession: {
        [historical.sessionId]: [makeEvent(historical.sessionId, historicalRun.runId, 11)],
      },
    });
    await serveSeed(page, {
      phytomerId: seedSession.sessionId,
      handle: "seed-live",
      goal: "keep the public API stable",
      status: "running",
    });
    const continues: Array<{ url: string; body: Record<string, unknown> }> = [];
    const grows: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "POST" && request.url().includes("/v1/seeds/grow")) {
        grows.push(request.url());
      }
    });
    await page.route(
      (url) => /\/v1\/phytomers\/[^/]+\/continue$/.test(new URL(url).pathname),
      async (route) => {
        continues.push({
          url: route.request().url(),
          body: route.request().postDataJSON() as Record<string, unknown>,
        });
        await route.fulfill({
          status: 409,
          body: "phytomer is not continuation-eligible",
        });
      },
    );

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-goal")).toHaveText("keep the public API stable");
    await page
      .getByRole("button", {
        name: "Open Sprout run transcript for run-hist in Phytomer historical",
      })
      .click();
    await expect(page.getByTestId("seed-work-context")).toBeVisible();
    await expect(page.locator(".chat-head .mono")).toHaveText(seedSession.sessionId);
    await page.getByLabel("Continue this Seed").fill("preserve the argv verifier");
    await page.getByRole("button", { name: "Continue work" }).click();

    await expect(page.getByTestId("continuation-error")).toContainText(
      "phytomer is not continuation-eligible",
    );
    expect(continues).toHaveLength(1);
    expect(continues[0].url).toContain("/v1/phytomers/tendril-seed-live/continue");
    expect(continues[0].body).toMatchObject({
      intent: "preserve the argv verifier",
      sessionId: "tendril-seed-live",
    });
    expect(continues[0].body.idempotencyKey).toEqual(expect.stringMatching(uuidPattern));
    expect(continues[0].body.idempotencyKey).not.toBe("tendril-seed-live");
    expect(grows).toEqual([]);
    await expect(page.getByTestId("continuation-form")).toBeVisible();
  });

  test("reconstructs the durable goal and Fruit review state after refresh", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-refresh", origin: "rest" });
    const backend = await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-refresh",
      goal: "refresh the docs",
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "not-requested",
      substrate: "docs",
      iterations: 2,
      branch: "tendril/seed-refresh",
      commit: "abc123def",
      fruitRepository: "opentendril/opentendril",
      fruitPublicationState: "published",
      diff: "diff --git a/README.md b/README.md\n+reviewed line",
      logs: "Sprout checkpoint recorded",
    });
    await page.route("**/v1/fruit", async (route) => {
      await route.fulfill({
        status: 200,
        json: {
          items: [
            {
              producerKind: "sprout",
              producerIdentity: "tendril/seed-refresh",
              reviewState: "merged",
              repository: "decoy/repo",
              branch: "tendril/seed-refresh",
              commit: "abc123def",
              pullRequest: 99,
            },
            {
              producerKind: "seed",
              producerIdentity: "seed-refresh",
              phytomerId: session.sessionId,
              reviewState: "outstanding",
              repository: "opentendril/opentendril",
              branch: "tendril/seed-refresh",
              commit: "abc123def",
              pullRequest: 12,
            },
          ],
          counts: {
            outstanding: 1,
            unknown: 0,
            closedUnmerged: 0,
            merged: 1,
            total: 2,
          },
        },
      });
    });
    const grows: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "POST" && request.url().includes("/v1/seeds/grow")) {
        grows.push(request.url());
      }
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-goal")).toHaveText("refresh the docs");
    await expect(page.getByTestId("phytomer-label")).toHaveText("refresh the docs");
    await expect(page.getByTestId("seed-status")).toHaveText("settled");
    await expect(page.getByTestId("execution-outcome")).toHaveText("completed");
    await expect(page.getByTestId("verification-outcome")).toHaveText("not-requested");
    await expect(page.getByTestId("verification-outcome")).not.toHaveText("passed");
    await expect(page.getByTestId("fruit-branch")).toHaveText("tendril/seed-refresh");
    await expect(page.getByTestId("fruit-commit")).toHaveText("abc123def");
    await expect(page.getByTestId("fruit-repository")).toHaveText("opentendril/opentendril");
    await expect(page.getByTestId("fruit-publication-state")).toHaveText("published");
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
    await expect(page.getByTestId("verification-result")).toHaveText("not-requested");
    await expect(page.getByTestId("verification-result")).not.toHaveText("passed");
    await expect(page.getByTestId("fruit-pull-request")).toHaveText("Pull request 12");
    await expect(page.getByTestId("fruit-result")).not.toContainText("merged");
    await expect(page.getByTestId("fruit-result")).not.toContainText("main");
    await expect(page.getByText(/default branch changed/i)).toHaveCount(0);
    await expect(page.getByText("diff --git a/README.md")).toBeHidden();
    await page.getByTestId("seed-diff").locator("summary").click();
    await expect(page.getByText("diff --git a/README.md")).toBeVisible();
    const stored = await page.evaluate(() => JSON.stringify(window.localStorage));
    expect(stored).not.toContain("refresh the docs");

    await page.reload();
    await openWorkPage(page);
    await expect(page.getByTestId("seed-goal")).toHaveText("refresh the docs", { timeout: 10000 });
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
    const readsBeforeReconnect = backend.sessionListReads();
    await backend.disconnectSocket();
    await expect.poll(() => backend.sessionListReads()).toBeGreaterThan(readsBeforeReconnect);
    expect(grows).toEqual([]);
  });

  test("keeps historical outcomes unknown and ignores unrelated Fruit inventory", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-exhausted", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-exhausted",
      goal: "try until the bounds end",
      status: "exhausted",
      iterations: 3,
      failureCategory: "provider-request-rejected",
      failureStage: "provider-preflight",
      diagnosticCode: "provider-preflight-rejected",
      providerDiagnostic: { statusCode: 429, message: "provider rate limit" },
      verificationDiagnostics: [
        {
          iteration: 3,
          outcome: "predicate-failed",
          exitCode: 1,
          timedOut: false,
          message: "tests failed",
        },
      ],
    });
    await page.route("**/v1/fruit", async (route) => {
      await route.fulfill({
        status: 200,
        json: {
          items: [
            {
              producerKind: "seed",
              producerIdentity: "seed-unrelated",
              phytomerId: session.sessionId,
              reviewState: "outstanding",
              repository: "opentendril/opentendril",
              branch: "tendril/invented",
              commit: "deadbeef",
              pullRequest: 4,
            },
          ],
          counts: {
            outstanding: 1,
            unknown: 0,
            closedUnmerged: 0,
            merged: 0,
            total: 1,
          },
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-status")).toHaveText("exhausted");
    await expect(page.getByTestId("execution-outcome")).toHaveText(
      "Unknown (historical or not reported)",
    );
    await expect(page.getByTestId("verification-outcome")).toHaveText(
      "Unknown (historical or not reported)",
    );
    await expect(page.getByTestId("verification-outcome")).not.toHaveText("not-requested");
    await expect(page.getByTestId("verification-result")).toHaveText(
      "Unknown (historical or not reported)",
    );
    await expect(page.getByTestId("verification-diagnostics")).toContainText("predicate-failed");
    await expect(page.getByTestId("verification-diagnostics")).toContainText("tests failed");
    await expect(page.getByTestId("sprout-failure")).toContainText("provider-request-rejected");
    await expect(page.getByTestId("sprout-failure")).toContainText("provider-preflight");
    await expect(page.getByTestId("sprout-failure")).toContainText("provider-preflight-rejected");
    await page.getByTestId("technical-details").locator("summary").click();
    await expect(page.getByTestId("technical-details")).toContainText("provider rate limit");
    await expect(page.getByTestId("fruit-absent")).toBeVisible();
    await expect(page.getByTestId("fruit-absent")).toHaveText("Stem did not report Fruit provenance.");
    await expect(page.getByTestId("fruit-branch")).toHaveCount(0);
    await expect(page.getByTestId("fruit-review-state")).toHaveCount(0);
    await expect(page.getByTestId("fruit-result")).not.toContainText("outstanding");
    await expect(page.getByTestId("fruit-result")).not.toContainText("tendril/invented");
  });

  test("uses overall outcomes separately from per-iteration diagnostics", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-outcome-evidence", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-outcome-evidence",
      goal: "retain verification evidence",
      status: "settled",
      executionOutcome: "completed",
      durableVerificationOutcome: "passed",
      durableExecutionOutcome: "sprout-failed",
      verificationDiagnostics: [
        {
          iteration: 1,
          outcome: "predicate-failed",
          exitCode: 1,
          timedOut: false,
          message: "first candidate did not satisfy the predicate",
        },
        { iteration: 2, outcome: "passed", exitCode: 0, timedOut: false },
      ],
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-status")).toHaveText("settled");
    await expect(page.getByTestId("execution-outcome")).toHaveText("completed");
    await expect(page.getByTestId("verification-outcome")).toHaveText("passed");
    await expect(page.getByTestId("fruit-execution-outcome")).toHaveText("completed");
    await expect(page.getByTestId("verification-result")).toHaveText("passed");
    await expect(page.getByTestId("verification-diagnostics")).toContainText(
      "Iteration 1: predicate-failed",
    );
    await expect(page.getByTestId("verification-diagnostics")).toContainText(
      "Iteration 2: passed",
    );
    await expect(page.getByTestId("verification-result")).not.toContainText("predicate-failed");
    await expect(page.getByTestId("fruit-result")).not.toContainText("objective achieved");
  });

  test("settled no-verifier work reports missing Fruit provenance without an objective judgement", async ({
    page,
  }) => {
    const session = makeSession({ sessionId: "tendril-settled-no-fruit", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-settled-no-fruit",
      goal: "inspect a settled run",
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "not-requested",
      durableVerificationOutcome: "passed",
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-status")).toHaveText("settled");
    await expect(page.getByTestId("execution-outcome")).toHaveText("completed");
    await expect(page.getByTestId("verification-outcome")).toHaveText("not-requested");
    await expect(page.getByTestId("fruit-absent")).toHaveText("Stem did not report Fruit provenance.");
    await expect(page.getByTestId("fruit-result")).not.toContainText("success");
    await expect(page.getByTestId("fruit-result")).not.toContainText("failure");
  });

  test("shows Fruit provenance reported by the matching Stem inventory", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-inventory-fruit", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-inventory-fruit",
      goal: "review the Stem-reported Fruit",
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "not-requested",
    });
    await page.route("**/v1/fruit", async (route) => {
      await route.fulfill({
        status: 200,
        json: {
          items: [
            {
              producerKind: "seed",
              producerIdentity: "seed-inventory-fruit",
              phytomerId: session.sessionId,
              reviewState: "outstanding",
              repository: "opentendril/opentendril",
              branch: "tendril/seed-inventory-fruit",
              commit: "f00dbabe",
            },
          ],
          counts: { outstanding: 1, unknown: 0, closedUnmerged: 0, merged: 0, total: 1 },
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("fruit-repository")).toHaveText("opentendril/opentendril");
    await expect(page.getByTestId("fruit-branch")).toHaveText("tendril/seed-inventory-fruit");
    await expect(page.getByTestId("fruit-commit")).toHaveText("f00dbabe");
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
  });

  test("shows a publication diagnostic without claiming Fruit was published", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-publish-failed", origin: "rest" });
    await mockStemBackend(page, { sessions: [session] });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-publish-failed",
      goal: "publish the result",
      status: "fruit-publication-failed",
      publicationDiagnostic: {
        failureCategory: "fruit-publication",
        executionStatus: "satisfied",
        phase: "publication",
        outcome: "publication-failed",
        retrySafe: false,
        message: "remote rejected the update",
      },
    });
    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("fruit-status")).toHaveText("fruit-publication-failed");
    await expect(page.getByTestId("publication-diagnostic")).toContainText(
      "remote rejected the update",
    );
    await expect(page.getByTestId("sprout-failure")).toHaveCount(0);
    await expect(page.getByTestId("fruit-absent")).toBeVisible();
    await expect(page.getByTestId("fruit-branch")).toHaveCount(0);
    await expect(page.getByTestId("fruit-result")).not.toContainText("published");
  });

  test("keeps the original idempotency key after an ambiguous transport failure", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      const original = crypto.randomUUID.bind(crypto);
      let count = 0;
      crypto.randomUUID = () => {
        count += 1;
        (window as Window & { __uuidCount?: number }).__uuidCount = count;
        return original();
      };
    });
    const backend = await mockStemBackend(page, { sessions: [] });
    const posts: Array<Record<string, unknown>> = [];
    await serveSeed(page, {
      phytomerId: "tendril-retry",
      handle: "seed-retry",
      goal: "retry the same seed",
      status: "running",
    });
    await page.route("**/v1/seeds/grow", async (route) => {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      posts.push(body);
      if (posts.length === 1) {
        await route.abort("failed");
        return;
      }
      backend.setSessions([makeSession({ sessionId: "tendril-retry", origin: "rest" })]);
      await route.fulfill({
        status: 202,
        json: { handle: "seed-retry", phytomerId: "tendril-retry", status: "running" },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill("retry the same seed");
    const readsBefore = backend.sessionListReads();
    await page.getByRole("button", { name: "Start work" }).click();

    await expect(page.getByTestId("dispatch-ambiguous")).toContainText(
      "The dispatch outcome is uncertain",
    );
    await expect.poll(() => backend.sessionListReads()).toBeGreaterThan(readsBefore);
    expect(posts).toHaveLength(1);
    const retained = await page.getByTestId("dispatch-idempotency-key").textContent();
    expect(retained).toBe(posts[0].idempotencyKey);
    expect(retained).toEqual(expect.stringMatching(uuidPattern));
    const keysBeforeRetry = await page.evaluate(
      () => (window as Window & { __uuidCount?: number }).__uuidCount,
    );
    expect(keysBeforeRetry).toBe(1);

    await expect(page.getByRole("button", { name: "Discard uncertain dispatch" })).toHaveCount(0);

    await page.getByRole("button", { name: "Retry dispatch" }).click();
    await expect(page.getByTestId("seed-goal")).toHaveText("retry the same seed");
    expect(posts).toHaveLength(2);
    expect(posts[1].idempotencyKey).toBe(posts[0].idempotencyKey);
    expect(posts[1].goal).toBe(posts[0].goal);
    expect(posts[1]).toEqual(posts[0]);
    expect(posts[0]).not.toHaveProperty("verify");
    expect(posts[1].substrate).toBe(posts[0].substrate);
    const keysAfterRetry = await page.evaluate(
      () => (window as Window & { __uuidCount?: number }).__uuidCount,
    );
    expect(keysAfterRetry).toBe(keysBeforeRetry);
    expect(await unresolvedRetryEnvelope(page)).toBeNull();
  });

  test("presents an explicit Seed rejection without dispatching again", async ({ page }) => {
    await page.addInitScript(() => {
      const original = crypto.randomUUID.bind(crypto);
      let count = 0;
      crypto.randomUUID = () => {
        count += 1;
        (window as Window & { __uuidCount?: number }).__uuidCount = count;
        return original();
      };
    });
    await mockStemBackend(page, { sessions: [] });
    const posts: Array<Record<string, unknown>> = [];
    await page.route("**/v1/seeds/grow", async (route) => {
      posts.push(route.request().postDataJSON() as Record<string, unknown>);
      await route.fulfill({
        status: 403,
        body: "delegation denied: substrate is outside the grant",
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("docs");
    await page.getByLabel("Task").fill("a rejected task");
    await page.getByRole("button", { name: "Start work" }).click();

    await expect(page.getByTestId("dispatch-rejected")).toContainText(
      "delegation denied: substrate is outside the grant",
    );
    await expect(page.getByTestId("dispatch-ambiguous")).toHaveCount(0);
    await expect(page.getByTestId("new-work-form")).toBeVisible();
    await stableWatchCount(() => posts.length, 1);
    expect(
      await page.evaluate(() => (window as Window & { __uuidCount?: number }).__uuidCount),
    ).toBe(1);
    expect(await unresolvedRetryEnvelope(page)).toBeNull();
  });

  test("does not attach a concurrent Seed that shares the goal and Substrate", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      const original = crypto.randomUUID.bind(crypto);
      let count = 0;
      crypto.randomUUID = () => {
        count += 1;
        (window as Window & { __uuidCount?: number }).__uuidCount = count;
        return original();
      };
    });
    const backend = await mockStemBackend(page, { sessions: [] });
    const posts: Array<Record<string, unknown>> = [];
    const impostorWatches: string[] = [];
    const impostorCollects: string[] = [];
    const sharedGoal = "shared goal text";
    await serveSeed(page, {
      phytomerId: "tendril-authoritative",
      handle: "seed-authoritative",
      goal: sharedGoal,
      status: "running",
      substrate: "opentendril",
    });
    // Registered after serveSeed so this Phytomer can answer the watch. Greenhouse
    // must still not treat the shared goal and Substrate as the failed write.
    await page.route(
      (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
      async (route) => {
        const id = phytomerIdFromPath(route.request().url());
        if (id !== "tendril-impostor") {
          await route.fallback();
          return;
        }
        impostorWatches.push(route.request().url());
        await route.fulfill({
          status: 200,
          headers: { "content-type": "text/event-stream" },
          body: sseFrame({
            handle: "seed-impostor",
            phytomerId: "tendril-impostor",
            substrate: "opentendril",
            status: "running",
            iterations: 1,
            sprouts: [],
          }),
        });
      },
    );
    await page.route(
      (url) => /\/v1\/seeds\/runs\/[^/]+$/.test(new URL(url).pathname),
      async (route) => {
        if (!route.request().url().includes("/seed-impostor")) {
          await route.fallback();
          return;
        }
        impostorCollects.push(route.request().url());
        await route.fulfill({
          status: 200,
          json: {
            handle: "seed-impostor",
            phytomerId: "tendril-impostor",
            substrate: "opentendril",
            goal: sharedGoal,
            status: "running",
            iterations: 1,
            startedAt: "2026-09-26T00:00:00Z",
          },
        });
      },
    );
    await page.route("**/v1/seeds/grow", async (route) => {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      posts.push(body);
      if (posts.length === 1) {
        backend.setSessions([makeSession({ sessionId: "tendril-impostor", origin: "rest" })]);
        await route.abort("failed");
        return;
      }
      backend.setSessions([
        makeSession({ sessionId: "tendril-impostor", origin: "rest" }),
        makeSession({ sessionId: "tendril-authoritative", origin: "rest" }),
      ]);
      await route.fulfill({
        status: 202,
        json: {
          handle: "seed-authoritative",
          phytomerId: "tendril-authoritative",
          status: "running",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill(sharedGoal);
    await page.getByRole("button", { name: "Start work" }).click();

    await expect(page.getByTestId("dispatch-ambiguous")).toContainText(
      "The dispatch outcome is uncertain",
    );
    await expect(page.getByRole("group", { name: "Phytomer impostor" })).toBeVisible();
    const started = Date.now();
    await expect
      .poll(() => {
        if (impostorWatches.length !== 0 || impostorCollects.length !== 0) return "attached";
        return Date.now() - started >= 1000 ? "stable" : "waiting";
      })
      .toBe("stable");
    await expect(page.locator(".chat-head .mono")).toHaveText("none");
    await expect(page.getByTestId("active-seed-work")).toHaveCount(0);
    await expect(page.getByTestId("seed-goal")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Discard uncertain dispatch" })).toHaveCount(0);
    expect(posts).toHaveLength(1);
    const retained = await page.getByTestId("dispatch-idempotency-key").textContent();
    expect(retained).toBe(posts[0].idempotencyKey);

    await page.getByRole("button", { name: "Retry dispatch" }).click();
    await expect(page.locator(".chat-head .mono")).toHaveText("tendril-authoritative");
    await expect(page.getByTestId("seed-goal")).toHaveText(sharedGoal);
    await expect(page.getByTestId("dispatch-ambiguous")).toHaveCount(0);
    expect(posts).toHaveLength(2);
    expect(posts[1].idempotencyKey).toBe(posts[0].idempotencyKey);
    expect(posts[1].goal).toBe(posts[0].goal);
    expect(posts[1].substrate).toBe(posts[0].substrate);
    expect(posts[1]).toEqual(posts[0]);
    expect(posts[0]).not.toHaveProperty("verify");
    expect(impostorWatches).toEqual([]);
    expect(impostorCollects).toEqual([]);
    expect(
      await page.evaluate(() => (window as Window & { __uuidCount?: number }).__uuidCount),
    ).toBe(1);
  });

  test("restores the unresolved Seed retry after reload and does not dispatch it", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      const original = crypto.randomUUID.bind(crypto);
      let count = 0;
      crypto.randomUUID = () => {
        count += 1;
        (window as Window & { __uuidCount?: number }).__uuidCount = count;
        return original();
      };
    });
    const backend = await mockStemBackend(page, { sessions: [] });
    const posts: Array<Record<string, unknown>> = [];
    await serveSeed(page, {
      phytomerId: "tendril-reloaded",
      handle: "seed-reloaded",
      goal: "survive the reload",
      status: "running",
      substrate: "docs",
    });
    await page.route("**/v1/seeds/grow", async (route) => {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      posts.push(body);
      if (posts.length === 1) {
        await route.abort("failed");
        return;
      }
      backend.setSessions([makeSession({ sessionId: "tendril-reloaded", origin: "rest" })]);
      await route.fulfill({
        status: 202,
        json: { handle: "seed-reloaded", phytomerId: "tendril-reloaded", status: "running" },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "docs" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("docs");
    await page.getByLabel("Task").fill("survive the reload");
    await page.getByRole("button", { name: "Start work" }).click();
    await expect(page.getByTestId("dispatch-ambiguous")).toContainText(
      "The dispatch outcome is uncertain",
    );
    const retained = await page.getByTestId("dispatch-idempotency-key").textContent();
    expect(retained).toBe(posts[0].idempotencyKey);
    const beforeReload = await unresolvedRetryEnvelope(page);
    expect(beforeReload?.request).toMatchObject({
      substrate: "docs",
      goal: "survive the reload",
      detached: true,
      origin: "rest",
      idempotencyKey: posts[0].idempotencyKey,
    });

    await page.reload();
    await openWorkPage(page);
    await expect(page.getByTestId("dispatch-idempotency-key")).toHaveText(retained ?? "", {
      timeout: 10000,
    });
    await stableWatchCount(() => posts.length, 1);
    const afterReload = await unresolvedRetryEnvelope(page);
    expect(afterReload?.request).toMatchObject(beforeReload?.request ?? {});
    await expect(page.getByTestId("dispatch-ambiguous")).toContainText("survive the reload");
    await expect(page.getByTestId("dispatch-ambiguous")).toContainText("docs");
    await expect(page.getByTestId("new-work-form")).toHaveCount(0);
    expect(beforeReload?.request).not.toHaveProperty("verify");
    await expect(page.getByRole("button", { name: "Discard uncertain dispatch" })).toHaveCount(0);
    expect(
      await page.evaluate(() => (window as Window & { __uuidCount?: number }).__uuidCount ?? 0),
    ).toBe(0);

    await page.getByRole("button", { name: "Retry dispatch" }).click();
    await expect(page.getByTestId("seed-goal")).toHaveText("survive the reload");
    await expect(page.locator(".chat-head .mono")).toHaveText("tendril-reloaded");
    expect(posts).toHaveLength(2);
    expect(posts[1]).toEqual(posts[0]);
    expect(
      await page.evaluate(() => (window as Window & { __uuidCount?: number }).__uuidCount ?? 0),
    ).toBe(0);
    expect(await unresolvedRetryEnvelope(page)).toBeNull();
  });

  test("restores and retries a retained legacy verifier request exactly", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    const legacyRequest = {
      substrate: "docs",
      goal: "retry the accepted legacy request",
      verify: ["go", "test", "./...", "hello world", "foo;bar"],
      detached: true,
      origin: "rest",
      idempotencyKey: "5d487760-7cf5-4c3b-9bbc-56eb68086258",
    };
    await page.addInitScript((request: Record<string, unknown>) => {
      sessionStorage.setItem(
        "opentendril.unresolvedSeedRetry",
        JSON.stringify({ request, message: "The dispatch outcome is uncertain." }),
      );
    }, legacyRequest);
    const posts: Array<Record<string, unknown>> = [];
    await page.route("**/v1/seeds/grow", async (route) => {
      posts.push(route.request().postDataJSON() as Record<string, unknown>);
      backend.setSessions([makeSession({ sessionId: "tendril-legacy-retry", origin: "rest" })]);
      await route.fulfill({
        status: 202,
        json: {
          handle: "seed-legacy-retry",
          phytomerId: "tendril-legacy-retry",
          status: "running",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("dispatch-ambiguous")).toBeVisible();
    await expect(page.getByTestId("dispatch-idempotency-key")).toHaveText(
      legacyRequest.idempotencyKey,
    );
    await expect(page.getByTestId("retained-legacy-verifier").locator("li")).toHaveText(
      legacyRequest.verify,
    );
    await expect(page.locator(".verifier-fields")).toHaveCount(0);
    await expect(page.getByLabel("Verifier executable")).toHaveCount(0);
    await expect(page.getByTestId("new-work-form")).toHaveCount(0);
    await expect.poll(() => posts.length).toBe(0);

    await page.reload();
    await openWorkPage(page);
    await expect(page.getByTestId("dispatch-idempotency-key")).toHaveText(
      legacyRequest.idempotencyKey,
      { timeout: 10000 },
    );
    await expect.poll(() => posts.length).toBe(0);
    expect((await unresolvedRetryEnvelope(page))?.request).toEqual(legacyRequest);

    await page.getByRole("button", { name: "Retry dispatch" }).click();
    await expect.poll(() => unresolvedRetryEnvelope(page)).toBeNull();
    await expect(page.getByTestId("dispatch-ambiguous")).toHaveCount(0);
    expect(posts).toHaveLength(1);
    expect(posts[0]).toEqual(legacyRequest);
    expect(await unresolvedRetryEnvelope(page)).toBeNull();
  });

  test("stays ambiguous when a successful Seed response has no canonical identity", async ({
    page,
  }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    const posts: Array<Record<string, unknown>> = [];
    await serveSeed(page, {
      phytomerId: "tendril-repaired",
      handle: "seed-repaired",
      goal: "repair the response",
      status: "running",
      substrate: "opentendril",
    });
    await page.route("**/v1/seeds/grow", async (route) => {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      posts.push(body);
      if (posts.length === 1) {
        await route.fulfill({ status: 202, json: { status: "running" } });
        return;
      }
      backend.setSessions([makeSession({ sessionId: "tendril-repaired", origin: "rest" })]);
      await route.fulfill({
        status: 202,
        json: { handle: "seed-repaired", phytomerId: "tendril-repaired", status: "running" },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("option", { name: "opentendril" })).toBeAttached();
    await page.getByLabel("Substrate").selectOption("opentendril");
    await page.getByLabel("Task").fill("repair the response");
    await page.getByRole("button", { name: "Start work" }).click();

    await expect(page.getByTestId("dispatch-ambiguous")).toContainText(
      "did not include a Seed handle and Phytomer",
    );
    await expect(page.locator(".chat-head .mono")).toHaveText("none");
    await expect(page.getByTestId("active-seed-work")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Discard uncertain dispatch" })).toHaveCount(0);
    expect(posts).toHaveLength(1);
    const envelope = await unresolvedRetryEnvelope(page);
    expect(envelope?.request?.idempotencyKey).toBe(posts[0].idempotencyKey);

    await page.getByRole("button", { name: "Retry dispatch" }).click();
    await expect(page.getByTestId("seed-goal")).toHaveText("repair the response");
    await expect(page.locator(".chat-head .mono")).toHaveText("tendril-repaired");
    expect(posts).toHaveLength(2);
    expect(posts[1].idempotencyKey).toBe(posts[0].idempotencyKey);
    expect(posts[1].goal).toBe(posts[0].goal);
    expect(posts[1]).toEqual(posts[0]);
    expect(posts[0]).not.toHaveProperty("verify");
    expect(await unresolvedRetryEnvelope(page)).toBeNull();
  });

  test("classifies only a 404 watch as historical non-Seed work", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-historical-watch", origin: "cli" });
    const run = makeRun(session.sessionId, "run-historical-watch");
    await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [run] },
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-workbench")).toHaveAttribute("data-watch-phase", "not-seed");
    await expect(page.getByTestId("new-work-form")).toBeVisible();
    await expect(page.getByTestId("watch-error")).toHaveCount(0);
    await expect(page.getByTestId("active-seed-work")).toHaveCount(0);
    await expect(page.locator(".runs .run-row")).toHaveCount(1);
    await expect(page.locator(".chat-head .mono")).toHaveText(session.sessionId);
  });

  test("shows a non-event-stream watch response as a watch error", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-bad-watch", origin: "cli" });
    const run = makeRun(session.sessionId, "run-bad-watch");
    await mockStemBackend(page, {
      sessions: [session],
      runsBySession: { [session.sessionId]: [run] },
    });
    await page.route(
      (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
      async (route) => {
        await route.fulfill({
          status: 200,
          headers: { "content-type": "application/json" },
          body: JSON.stringify({
            handle: "seed-should-not-attach",
            phytomerId: session.sessionId,
            status: "running",
            iterations: 1,
            substrate: "opentendril",
          }),
        });
      },
    );

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-workbench")).toHaveAttribute("data-watch-phase", "error");
    await expect(page.getByTestId("watch-error")).toContainText("not an event stream");
    await expect(page.getByTestId("new-work-form")).toHaveCount(0);
    await expect(page.getByTestId("active-seed-work")).toHaveCount(0);
    await expect(page.getByTestId("seed-goal")).toHaveCount(0);
    await expect(page.locator(".runs .run-row")).toHaveCount(1);
    await expect(page.locator(".chat-head .mono")).toHaveText(session.sessionId);
  });

  test("keeps malformed Phytomer observation data a watch error", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-malformed-watch", origin: "cli" });
    await mockStemBackend(page, { sessions: [session] });
    await page.route(
      (url) => /\/v1\/phytomers\/[^/]+\/watch$/.test(new URL(url).pathname),
      async (route) => {
        await route.fulfill({
          status: 200,
          headers: { "content-type": "text/event-stream" },
          body: "event: observation\ndata: not-json\n\n",
        });
      },
    );

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("seed-workbench")).toHaveAttribute("data-watch-phase", "error");
    await expect(page.getByTestId("watch-error")).toContainText(
      "Phytomer watch observation was not valid JSON",
    );
    await expect(page.getByTestId("new-work-form")).toHaveCount(0);
    await expect(page.getByTestId("active-seed-work")).toHaveCount(0);
  });
});

function makePending(overrides: Partial<PendingConfirmation> = {}): PendingConfirmation {
  return {
    id: "pending-1",
    pollen: "pollen-1",
    operationClass: "git.push",
    substrate: "opentendril",
    impact: "publish",
    createdAt: "2026-09-01T12:00:00Z",
    expiresAt: "2026-09-01T13:00:00Z",
    ...overrides,
  };
}

type StemMock = Awaited<ReturnType<typeof mockStemBackend>>;

async function openGreenhouse(
  page: Page,
  backend: StemMock,
  options?: { clock?: boolean; settlePending?: boolean },
) {
  if (options?.clock) {
    await page.clock.install({ time: new Date("2026-09-01T12:00:00.000Z") });
  }
  await completeOnboarding(page, testApiKey);
  await expect(page.getByText("EventBus live")).toBeVisible();
  await expect.poll(() => backend.pendingGetStarts()).toBeGreaterThan(0);
  if (options?.settlePending !== false) {
    await expect.poll(() => backend.pendingGetSettled()).toBe(backend.pendingGetStarts());
  }
  if (options?.clock) {
    const now = await page.evaluate(() => Date.now());
    await page.clock.pauseAt(now + 250);
  }
}

function postsTo(paths: string[], suffix: string): string[] {
  return paths.filter((path) => path.endsWith(suffix));
}


test.describe("Shared Greenhouse navigation and activity", () => {
  test("uses consistent selected-button navigation for all five views", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await openGreenhouse(page, backend, { clock: true });

    const navigation = page.getByRole("navigation", { name: "Primary navigation" });
    const labels = ["Canopy", "Cultivation", "Fruit", "Plots", "Help"];
    await expect(navigation.getByRole("button")).toHaveCount(labels.length);
    await expect(navigation.locator(".nav-indicator")).toHaveCount(0);

    for (const label of labels) {
      const button = navigation.getByRole("button", { name: label, exact: true });
      await expect(button).toHaveAttribute("title", "Open " + label);
      await button.click();
      await expect(button).toHaveAttribute("aria-current", "page");
    }

    await expect(page.getByTestId("activity-toggle")).toBeVisible();
  });

  test("keeps pending approvals actionable while navigating between pages", async ({ page }) => {
    const item = makePending({
      id: "confirm-shared-activity",
      pollen: "shared-pollen",
      operationClass: "git.push",
      substrate: "opentendril",
      impact: "publish",
    });
    const backend = await mockStemBackend(page, { sessions: [], pending: [item] });
    await openGreenhouse(page, backend, { clock: true });

    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 1 pending approval");
    const pendingReads = backend.pendingGetStarts();
    await page.getByTestId("pending-attention").click();
    await expect(page.getByTestId("pending-confirmation")).toBeVisible();

    const navigation = page.getByRole("navigation", { name: "Primary navigation" });
    await navigation.getByRole("button", { name: "Help", exact: true }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    await expect(page.getByTestId("pending-confirmation")).toBeVisible();
    await navigation.getByRole("button", { name: "Canopy", exact: true }).click();
    await expect(page.getByTestId("pending-confirmation")).toBeVisible();
    expect(backend.pendingGetStarts()).toBe(pendingReads);
  });
});

test.describe("Botanist pending confirmations", () => {
  test("an empty pending list creates no attention noise", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await openGreenhouse(page, backend, { clock: true });

    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
    await expect(page.getByTestId("pending-notice")).toHaveCount(0);
    await expect(page.getByTestId("pending-error")).toHaveCount(0);
    await expect(page.getByText(/Needs attention/)).toHaveCount(0);
    expect(backend.pendingExchanges().every((entry) => entry.authorization === `Bearer ${testApiKey}`)).toBe(true);
  });

  test("shows one open confirmation from the REST list", async ({ page }) => {
    const item = {
      ...makePending({
        id: "confirm-visible",
        pollen: "cli-pollen",
        operationClass: "git.push",
        substrate: "opentendril",
        impact: "publish",
        expiresAt: "2026-09-01T13:30:00Z",
      }),
      grant: { secret: "do-not-render-grant-secret" },
    } as PendingConfirmation;
    const backend = await mockStemBackend(page, { sessions: [], pending: [item] });
    await openGreenhouse(page, backend, { clock: true });

    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 1 pending approval");
    await page.getByTestId("pending-attention").click();
    const row = page.getByTestId("pending-confirmation");
    await expect(row.getByTestId("pending-pollen")).toHaveText("cli-pollen");
    await expect(row.getByTestId("pending-operation")).toHaveText("git.push");
    await expect(row.getByTestId("pending-substrate")).toHaveText("opentendril");
    await expect(row.getByTestId("pending-impact")).toHaveText("publish");
    await expect(row.getByTestId("pending-expiry")).toHaveAttribute("dateTime", "2026-09-01T13:30:00Z");
    await expect(row.getByTestId("pending-id")).toBeHidden();
    await expect(page.getByText("do-not-render-grant-secret")).toHaveCount(0);
    const stored = await page.evaluate(() => ({
      local: JSON.stringify(window.localStorage),
      session: JSON.stringify(window.sessionStorage),
    }));
    expect(stored.local).not.toContain("confirm-visible");
    expect(stored.session).not.toContain("confirm-visible");
    expect(backend.pendingExchanges()[0]?.authorization).toBe(`Bearer ${testApiKey}`);
    expect(backend.pendingExchanges()[0]?.path).toBe("/v1/delegation/pending");
  });

  test("shows every open confirmation without a per-item read", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [
        makePending({ id: "confirm-a", pollen: "pollen-a", impact: "read" }),
        makePending({ id: "confirm-b", pollen: "pollen-b", operationClass: "seed.grow", substrate: "docs" }),
      ],
    });
    await openGreenhouse(page, backend, { clock: true });

    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 2 pending approval");
    expect(backend.pendingGetStarts()).toBe(1);
    await page.getByTestId("pending-attention").click();
    await expect(page.getByTestId("pending-pollen")).toHaveText(["pollen-a", "pollen-b"]);
  });

  test("discovers a new confirmation by polling without reconnecting the EventBus", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await openGreenhouse(page, backend, { clock: true });
    const before = backend.pendingGetStarts();
    backend.setPending([makePending({ id: "confirm-polled", pollen: "polled-pollen" })]);

    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
    await page.clock.runFor(5000);
    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 1 pending approval");
    await expect(page.getByText("EventBus live")).toBeVisible();
    expect(backend.pendingGetStarts()).toBe(before + 1);
    await page.getByTestId("pending-attention").click();
    await expect(page.getByTestId("pending-pollen")).toHaveText("polled-pollen");
  });

  test("keeps at most one pending list read in flight", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [
        makePending({ id: "confirm-a" }),
        makePending({ id: "confirm-b", pollen: "pollen-b" }),
        makePending({ id: "confirm-c", pollen: "pollen-c" }),
      ],
    });
    await openGreenhouse(page, backend, { clock: true });
    expect(backend.pendingGetStarts()).toBe(1);

    await page.clock.runFor(5000);
    await expect.poll(() => backend.pendingGetSettled()).toBe(2);
    expect(backend.pendingGetStarts()).toBe(2);
    expect(backend.maxConcurrentPendingReads()).toBe(1);
  });

  test("a slow pending GET does not overlap the next interval", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    const release = backend.holdPendingGets();
    await completeOnboarding(page, testApiKey);
    await expect(page.getByText("EventBus live")).toBeVisible();
    await expect.poll(() => backend.pendingGetStarts()).toBe(1);

    await page.waitForTimeout(6_000);
    expect(backend.pendingGetStarts()).toBe(1);
    expect(backend.maxConcurrentPendingReads()).toBe(1);

    release();
    await expect.poll(() => backend.pendingGetSettled()).toBe(1);
    expect(backend.pendingGetStarts()).toBe(1);
    expect(backend.maxConcurrentPendingReads()).toBe(1);
  });

  test("reconnect hydration refreshes pending confirmations without a second timer", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await openGreenhouse(page, backend, { clock: true });
    expect(backend.pendingGetStarts()).toBe(1);

    await page.clock.runFor(5000);
    await expect.poll(() => backend.pendingGetSettled()).toBe(2);
    expect(backend.pendingGetStarts()).toBe(2);

    await backend.disconnectSocket();
    await page.clock.runFor(500);
    await expect(page.getByText("EventBus live")).toBeVisible();
    await expect.poll(() => backend.pendingGetSettled()).toBe(3);
    expect(backend.pendingGetStarts()).toBe(3);

    await page.clock.runFor(4_600);
    await expect.poll(() => backend.pendingGetSettled()).toBe(4);
    const duringGap = backend.pendingGetStarts();
    await page.clock.runFor(700);
    expect(backend.pendingGetStarts()).toBe(duringGap);
  });

  test("shutdown stops the recurring pending refresh", async ({ page }) => {
    const backend = await mockStemBackend(page, { sessions: [] });
    await openGreenhouse(page, backend, { clock: true });
    const starts = backend.pendingGetStarts();

    await page.getByRole("button", { name: "Uproot" }).click();
    await expect(page.getByRole("button", { name: "Take root" })).toBeVisible();
    await page.clock.runFor(20_000);
    expect(backend.pendingGetStarts()).toBe(starts);
  });

  test("approve stays visible until a GET that starts after the POST settles", async ({ page }) => {
    const before = makePending({ id: "confirm-approve", pollen: "pollen-before" });
    const after = makePending({
      id: "confirm-from-get",
      pollen: "pollen-from-get",
      operationClass: "git.publish",
      substrate: "docs",
      impact: "publish-from-get",
    });
    const backend = await mockStemBackend(page, { sessions: [], pending: [before] });
    const posts: string[] = [];
    page.on("request", (request) => {
      if (request.method() !== "POST") return;
      posts.push(new URL(request.url()).pathname);
    });
    await openGreenhouse(page, backend, { clock: true });

    const releaseGets = backend.holdPendingGets();
    await page.clock.runFor(5000);
    await expect.poll(() => backend.pendingGetStarts()).toBe(2);

    await page.getByTestId("pending-attention").click();
    const releasePost = backend.holdNextPendingAction();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-approve" }).click();
    await expect(page.getByText("Recording approval…")).toBeVisible();
    await expect(page.getByTestId("pending-pollen")).toHaveText("pollen-before");
    await expect(
      page.getByRole("button", { name: "Approve pending confirmation confirm-approve" }),
    ).toBeDisabled();
    expect(backend.pendingGetStarts()).toBe(2);

    releasePost();
    await expect
      .poll(() => backend.pendingExchanges().some((entry) => entry.path.endsWith("/approve") && entry.settledAt > 0))
      .toBe(true);
    expect(backend.pendingGetStarts()).toBe(2);
    const post = backend.pendingExchanges().find((entry) => entry.path.endsWith("/approve"));
    expect(post?.path).toBe("/v1/delegation/pending/confirm-approve/approve");
    expect(post?.authorization).toBe(`Bearer ${testApiKey}`);

    backend.setPending([after]);
    releaseGets();
    await expect.poll(() => backend.pendingGetStarts()).toBe(3);
    await expect.poll(() => backend.pendingGetSettled()).toBe(3);
    const getsAfterPost = backend
      .pendingExchanges()
      .filter((entry) => entry.method === "GET" && entry.startedAt >= (post?.settledAt ?? Number.POSITIVE_INFINITY));
    expect(getsAfterPost.length).toBeGreaterThan(0);
    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "recorded");
    await expect(page.getByTestId("pending-notice")).toHaveText("Approval recorded");
    await expect(page.getByTestId("pending-pollen")).toHaveText("pollen-from-get");
    await expect(page.getByTestId("pending-impact")).toHaveText("publish-from-get");
    await expect(page.getByText("pollen-before")).toHaveCount(0);
    expect(postsTo(posts, "/approve")).toEqual(["/v1/delegation/pending/confirm-approve/approve"]);
    expect(posts.some((path) => /resume|seeds\/grow|sprouts|chat\/completions/.test(path))).toBe(false);
    expect(backend.maxConcurrentPendingReads()).toBe(1);
  });

  test("deny has the same reconciliation boundary as approve", async ({ page }) => {
    const before = makePending({ id: "confirm-deny", pollen: "deny-before", impact: "mutate" });
    const after = makePending({
      id: "confirm-deny-get",
      pollen: "deny-from-get",
      operationClass: "files.write",
      substrate: "docs",
      impact: "mutate-from-get",
    });
    const backend = await mockStemBackend(page, { sessions: [], pending: [before] });
    const posts: string[] = [];
    page.on("request", (request) => {
      if (request.method() !== "POST") return;
      posts.push(new URL(request.url()).pathname);
    });
    await openGreenhouse(page, backend, { clock: true });

    const releaseGets = backend.holdPendingGets();
    await page.clock.runFor(5000);
    await expect.poll(() => backend.pendingGetStarts()).toBe(2);
    await page.getByTestId("pending-attention").click();
    const releasePost = backend.holdNextPendingAction();
    await page.getByRole("button", { name: "Deny pending confirmation confirm-deny" }).click();
    await expect(page.getByText("Recording denial…")).toBeVisible();
    await expect(page.getByTestId("pending-pollen")).toHaveText("deny-before");
    await expect(page.getByRole("button", { name: "Deny pending confirmation confirm-deny" })).toBeDisabled();

    releasePost();
    await expect
      .poll(() => backend.pendingExchanges().some((entry) => entry.path.endsWith("/deny") && entry.settledAt > 0))
      .toBe(true);
    expect(backend.pendingGetStarts()).toBe(2);
    const post = backend.pendingExchanges().find((entry) => entry.path.endsWith("/deny"));
    expect(post?.path).toBe("/v1/delegation/pending/confirm-deny/deny");
    expect(post?.authorization).toBe(`Bearer ${testApiKey}`);

    backend.setPending([after]);
    releaseGets();
    await expect.poll(() => backend.pendingGetSettled()).toBe(3);
    expect(
      backend
        .pendingExchanges()
        .some((entry) => entry.method === "GET" && entry.startedAt >= (post?.settledAt ?? Number.POSITIVE_INFINITY)),
    ).toBe(true);
    await expect(page.getByTestId("pending-notice")).toHaveText("Denial recorded");
    await expect(page.getByTestId("pending-pollen")).toHaveText("deny-from-get");
    expect(posts).toEqual(["/v1/delegation/pending/confirm-deny/deny"]);
    expect(posts.some((path) => /resume|seeds\/grow|sprouts|chat\/completions/.test(path))).toBe(false);
  });

  test("a missing confirmation is stale, then reconciled from the list", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-missing", pollen: "gone-pollen" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.planNextPendingAction({
      type: "http",
      status: 404,
      body: "pending confirmation not found\n",
    });
    backend.setPending([]);
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-missing" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "stale");
    await expect(page.getByTestId("pending-notice")).toContainText("no matching pending confirmation");
    await expect(page.getByTestId("pending-notice")).not.toContainText("Approval recorded");
    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
  });

  test("an expired confirmation is not recorded as approval", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-expired" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.planNextPendingAction({
      type: "http",
      status: 409,
      body: "pending confirmation expired\n",
    });
    backend.setPending([]);
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-expired" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "stale");
    await expect(page.getByTestId("pending-notice")).toContainText("has expired");
    await expect(page.getByTestId("pending-notice")).not.toContainText("Approval recorded");
    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
  });

  test("a confirmation that is no longer open stays unsuccessful", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-closed" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.planNextPendingAction({
      type: "http",
      status: 409,
      body: "pending confirmation is not open\n",
    });
    backend.setPending([]);
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Deny pending confirmation confirm-closed" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "stale");
    await expect(page.getByTestId("pending-notice")).toContainText("no longer open");
    await expect(page.getByTestId("pending-notice")).toContainText("Denial was not recorded");
    await expect(page.getByText("Denial recorded")).toHaveCount(0);
    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
  });

  test("a generic POST failure keeps the displayed confirmation", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-error", pollen: "still-here" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.planNextPendingAction({
      type: "http",
      status: 500,
      body: "authorizer unavailable",
    });
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-error" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "failed");
    await expect(page.getByTestId("pending-notice")).toContainText("Approval was not recorded");
    await expect(page.getByTestId("pending-notice")).toContainText("authorizer unavailable");
    await expect(page.getByTestId("pending-notice")).not.toContainText("Approval recorded");
    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", /Activity, 1 pending approval/);
    await expect(page.getByTestId("pending-pollen")).toHaveText("still-here");
  });

  test("a successful POST with a failed list read keeps the prior list", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-unreconciled", pollen: "still-pending" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.failNextPendingGet(500, "pending list unavailable");
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-unreconciled" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "unreconciled");
    await expect(page.getByTestId("pending-notice")).toContainText(
      "Approval response was received, but the pending list could not be reconciled.",
    );
    await expect(page.getByTestId("pending-notice")).not.toContainText("Approval recorded");
    await expect(page.getByTestId("pending-error")).toContainText("could not be refreshed");
    await expect(page.getByTestId("pending-pollen")).toHaveText("still-pending");
    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", /Activity, 1 pending approval/);
  });

  test("an ambiguous POST stays failed when a later list changes", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-ambiguous", pollen: "before-abort" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    backend.planNextPendingAction({ type: "abort" });
    backend.setPending([makePending({ id: "later-list", pollen: "later-list" })]);
    await page.getByTestId("pending-attention").click();
    await page.getByRole("button", { name: "Approve pending confirmation confirm-ambiguous" }).click();

    await expect(page.getByTestId("pending-notice")).toHaveAttribute("data-phase", "failed");
    await expect(page.getByTestId("pending-notice")).toContainText("outcome is uncertain");
    await expect(page.getByText("Approval recorded")).toHaveCount(0);
    await expect(page.getByTestId("pending-pollen")).toHaveText("later-list");
    await expect(page.getByText("before-abort")).toHaveCount(0);
  });

  test("a past local expiry does not remove or resolve the confirmation", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "confirm-past", expiresAt: "2020-01-01T00:00:00Z", pollen: "still-open" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    await page.getByTestId("pending-attention").click();
    await expect(page.getByTestId("pending-expiry")).toHaveAttribute("dateTime", "2020-01-01T00:00:00Z");
    await expect(page.getByTestId("pending-expiry-relative")).toHaveText("local clock is past this expiry");

    await page.clock.runFor(120_000);
    await expect(page.getByTestId("pending-pollen")).toHaveText("still-open");
    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 1 pending approval");
    expect(backend.pendingExchanges().some((entry) => entry.method === "POST")).toBe(false);
  });

  test("EventBus frames do not create pending confirmations", async ({ page }) => {
    const backend = await mockStemBackend(page, {
      sessions: [],
      pending: [makePending({ id: "from-rest", pollen: "from-rest" })],
    });
    await openGreenhouse(page, backend, { clock: true });
    const starts = backend.pendingGetStarts();
    backend.emit({
      type: "pending-confirmation",
      data: {
        id: "from-bus",
        pollen: "from-bus",
        operationClass: "git.push",
        substrate: "opentendril",
        impact: "publish",
      },
    });
    await expect(page.getByTestId("pending-attention")).toHaveAttribute("aria-label", "Activity, 1 pending approval");
    await page.getByTestId("pending-attention").click();
    await expect(page.getByTestId("pending-pollen")).toHaveText(["from-rest"]);
    await expect(page.getByText("from-bus")).toHaveCount(0);
    expect(backend.pendingGetStarts()).toBe(starts);
  });

  test("a pending read failure leaves the rest of the workbench usable", async ({ page }) => {
    const session = makeSession({
      sessionId: "tendril-still-here",
      origin: "cli",
    });
    const backend = await mockStemBackend(page, {
      sessions: [session],
      sproutRuns: [makeRun(session.sessionId, "run-still-here")],
    });
    backend.failPendingReads(503, "pending unavailable");
    await openGreenhouse(page, backend, { clock: true });
    await openWorkPage(page);

    await expect(page.getByText("hydration failed")).toHaveCount(0);
    await expect(page.getByText("EventBus live")).toBeVisible();
    await expect(page.getByText("still-here", { exact: true })).toBeVisible();
    await page.getByTestId("activity-toggle").click();
    await expect(page.getByTestId("pending-error")).toContainText("could not be refreshed (503)");
    await expect(page.getByTestId("pending-attention")).toHaveCount(0);
  });
});

test("Canopy opens exact work, Fruit, and Plot records while retaining Workbench context", async ({ page }) => {
  const activeId = "tendril-e2e-dashboard-active";
  const historicalId = "tendril-e2e-dashboard-historical";
  const activeSession = makeSession({
    sessionId: activeId,
    lastActiveAt: "2026-09-03T12:00:00Z",
    preferences: { substrate: "active-substrate" },
  });
  const historicalSession = makeSession({
    sessionId: historicalId,
    lastActiveAt: "2026-09-02T12:00:00Z",
    preferences: { substrate: "history-substrate" },
  });
  const activeRun = makeRun(activeId, "dashboard-active-run");
  const historicalRun = makeRun(historicalId, "dashboard-historical-run");
  const fruit: FruitInventoryItem = {
    fruitId: "fruit-dashboard-exact",
    producerKind: "sprout",
    producerIdentity: historicalRun.runId,
    phytomerId: historicalId,
    repository: "example/project",
    branch: "feature/dashboard-record",
    commit: "d".repeat(40),
    createdAt: "2026-09-02T12:00:00Z",
    reviewState: "outstanding",
    disposition: "unreviewed",
    visibility: "active",
  };
  const workspace: LifecycleRunWorkspace = {
    allocationRunId: "dashboard-plot-exact",
    repository: "example/project",
    path: "/tmp/dashboard-plot-exact",
    branch: "sprout/dashboard-plot-exact",
    createdAt: "2026-09-02T12:00:00Z",
    ownershipState: "matched",
    clean: false,
    cleanKnown: true,
    autoReconcileable: false,
    reason: "retained for review",
  };
  const lifecycle = emptyLifecycleInventory();
  lifecycle.fruit = [fruit];
  lifecycle.fruitCounts = { outstanding: 1, unknown: 0, closedUnmerged: 0, merged: 0, total: 1 };
  lifecycle.runWorkspaces = [workspace];
  lifecycle.sources = [
    { source: "fruit", state: "available", itemCount: 1 },
    { source: "run-workspace", state: "available", itemCount: 1 },
    { source: "delegated-workspace", state: "available", itemCount: 0 },
  ];
  await mockStemBackend(page, {
    sessions: [activeSession, historicalSession],
    runsBySession: {
      [activeId]: [activeRun],
      [historicalId]: [historicalRun],
    },
    eventsBySession: {
      [activeId]: [makeEvent(activeId, activeRun.runId, 1)],
      [historicalId]: [makeEvent(historicalId, historicalRun.runId, 2)],
    },
    lifecycle,
  });
  await page.route("**/v1/lifecycle/run-workspaces/dashboard-plot-exact", async (route) => {
    await route.fulfill({ status: 200, json: workspace });
  });

  await completeOnboarding(page, testApiKey);
  await openWorkPage(page);
  const activeWorkbenchContext = await page.locator(".chat-head .mono").textContent();
  await openHomePage(page);
  const historicalRecord = page.locator(
    `[data-session-id="${historicalId}"] button[aria-label^="Review captured work in Phytomer"]`,
  );
  await historicalRecord.click();
  const review = page.getByRole("dialog", { name: "Engineering output review" });
  await expect(review).toBeVisible();
  await expect(review).toContainText(historicalRun.transcript || "");
  await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");

  await page.getByRole("button", { name: "Close review" }).click();
  await openHomePage(page);
  const dashboardFruit = page.locator(
    '[data-testid="dashboard-fruit-record"][data-fruit-id="fruit-dashboard-exact"]',
  );
  await dashboardFruit.getByRole("button").click();
  await expect(
    page.locator('[data-testid="lifecycle-fruit-row"][data-fruit-id="fruit-dashboard-exact"]'),
  ).toHaveAttribute("data-focused", "true");

  await openHomePage(page);
  await page.locator(
    '[data-testid="dashboard-workspace-record"][data-allocation-run-id="dashboard-plot-exact"] button',
  ).click();
  await expect(page.getByTestId("workspace-inspection-panel")).toContainText("dashboard-plot-exact");
  await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");
});

test.describe("Workbench information architecture", () => {
  test("labels work by Seed goal, then transcript, then Phytomer", async ({ page }) => {
    const seedSession = makeSession({
      sessionId: "tendril-seed-label",
      origin: "rest",
      lastActiveAt: "2026-09-04T00:00:00Z",
    });
    const cli = makeSession({
      sessionId: "tendril-cli-label",
      origin: "cli",
      lastActiveAt: "2026-09-03T00:00:00Z",
    });
    const mcp = makeSession({
      sessionId: "tendril-mcp-label",
      origin: "mcp",
      lastActiveAt: "2026-09-02T00:00:00Z",
    });
    const rest = makeSession({
      sessionId: "tendril-rest-label",
      origin: "rest",
      lastActiveAt: "2026-09-01T00:00:00Z",
    });
    await mockStemBackend(page, {
      sessions: [seedSession, cli, mcp, rest],
      runsBySession: {
        [seedSession.sessionId]: [makeRun(seedSession.sessionId, "run-seed")],
        [cli.sessionId]: [
          {
            ...makeRun(cli.sessionId, "run-cli"),
            transcript: "repair the cli report",
          },
        ],
        [mcp.sessionId]: [makeRun(mcp.sessionId, "run-mcp")],
        [rest.sessionId]: [],
      },
    });
    await serveSeed(page, {
      phytomerId: seedSession.sessionId,
      handle: "seed-label",
      goal: "document the workbench",
      status: "running",
      substrate: "docs",
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByRole("heading", { name: "Cultivation", exact: true, level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: "+ Sprout" })).toHaveCount(0);
    await expect(page.getByText("No work observed yet")).toHaveCount(0);

    const seedCard = page.getByRole("group", { name: "Phytomer seed-label" });
    await expect(seedCard.getByTestId("phytomer-label")).toHaveText("document the workbench");
    const cliCard = page.getByRole("group", { name: "Phytomer cli-label" });
    await expect(cliCard.getByTestId("phytomer-label")).toHaveText("repair the cli report");
    await expect(cliCard.getByText("cli", { exact: true })).toBeVisible();
    const mcpCard = page.getByRole("group", { name: "Phytomer mcp-label" });
    await expect(mcpCard.getByText("mcp", { exact: true })).toBeVisible();
    await expect(mcpCard.getByTestId("phytomer-label")).toHaveText("transcript for run-mcp");
    const restCard = page.getByRole("group", { name: "Phytomer rest-label" });
    await expect(restCard.getByTestId("phytomer-label")).toHaveText("Phytomer");
    await expect(restCard.getByText("rest", { exact: true })).toBeVisible();
  });
});

test.describe("lifecycle inventory", () => {
  test("Home distinguishes first observation, unavailable sources, and stale retained counts", async ({ page }) => {
    const unavailable = emptyLifecycleInventory();
    unavailable.sources = [
      { source: "fruit", state: "unavailable", reason: "history database unavailable", itemCount: 0 },
      { source: "run-workspace", state: "unavailable", reason: "workspace root unavailable", itemCount: 0 },
      {
        source: "delegated-workspace",
        state: "unavailable",
        reason: "delegated workspace root unavailable",
        itemCount: 0,
      },
    ];
    unavailable.fruit = null;
    unavailable.fruitCounts = { outstanding: 98, unknown: 1, closedUnmerged: 0, merged: 0, total: 99 };
    unavailable.runWorkspaces = [];
    unavailable.delegatedWorkspaces = [];

    const available = emptyLifecycleInventory();
    available.fruitCounts = { outstanding: 2, unknown: 1, closedUnmerged: 0, merged: 0, total: 3 };
    available.runWorkspaces = [];
    available.delegatedWorkspaces = [];
    let lifecycleReads = 0;
    let releaseFirstRead: () => void = () => {};
    let signalFirstRead: () => void = () => {};
    const firstReadGate = new Promise<void>((resolve) => {
      releaseFirstRead = resolve;
    });
    const firstReadStarted = new Promise<void>((resolve) => {
      signalFirstRead = resolve;
    });

    await mockStemBackend(page, { sessions: [], lifecycle: unavailable });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      if (lifecycleReads === 1) {
        signalFirstRead();
        await firstReadGate;
        await route.fulfill({ status: 200, json: unavailable });
      } else if (lifecycleReads === 2) {
        await route.fulfill({ status: 200, json: available });
      } else {
        await route.fulfill({ status: 503, contentType: "text/plain", body: "observation unavailable" });
      }
    });

    await completeOnboarding(page, testApiKey);
    await openHomePage(page);
    await firstReadStarted;
    await expect(page.getByTestId("home-fruit-observation")).toContainText("Loading");
    await expect(page.getByTestId("home-run-workspace-count")).toHaveText("Loading");
    await expect(page.getByText("99 output records reported")).toHaveCount(0);

    releaseFirstRead();
    await expect(page.getByTestId("home-fruit-observation")).toContainText("Unavailable");
    await expect(page.getByTestId("home-run-workspace-count")).toHaveText("Unavailable");
    await expect(page.getByTestId("home-delegated-workspace-count")).toHaveText("Unavailable");
    await expect(page.getByText("99 output records reported")).toHaveCount(0);

    await openWorkspacesPage(page);
    await page.getByTestId("refresh-lifecycle-inventory").click();
    await expect.poll(() => lifecycleReads).toBe(2);
    await openHomePage(page);
    await expect(page.getByText("3 output records reported")).toBeVisible();
    await expect(page.getByTestId("home-run-workspace-count")).toHaveText("0 reported");

    await openWorkspacesPage(page);
    await page.getByTestId("refresh-lifecycle-inventory").click();
    await expect.poll(() => lifecycleReads).toBe(3);
    await openHomePage(page);
    await expect(page.getByText("3 output records reported · last observation is stale")).toBeVisible();
    await expect(
      page.getByText("Previously observed; refresh failed, so this evidence is stale.").first(),
    ).toBeVisible();
  });

  test("keeps successful and indeterminate Fruit dispositions visible across navigation without retries", async ({ page }) => {
    const firstId = "fruit-navigation-success";
    const secondId = "fruit-navigation-indeterminate";
    const firstItem = {
      fruitId: firstId,
      producerKind: "sprout",
      producerIdentity: "sprout-navigation-success",
      repository: "owner/repo",
      branch: "feature/navigation-success",
      commit: "abc123",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const secondItem = {
      ...firstItem,
      fruitId: secondId,
      producerIdentity: "sprout-navigation-indeterminate",
      branch: "feature/navigation-indeterminate",
      commit: "def456",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 2 };
    lifecycle.fruit = [firstItem, secondItem];
    let current = lifecycle;
    let lifecycleReads = 0;
    let dispositionCalls = 0;

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      const body = route.request().postDataJSON() as {
        disposition: "keep" | "archive";
        expected: { lastEventId: number };
      };
      const id = /\/v1\/lifecycle\/fruit\/([^/]+)\/disposition$/.exec(route.request().url())?.[1];
      const item = current.fruit?.find((candidate) => candidate.fruitId === id);
      if (!item) throw new Error("fixture Fruit was not found");
      const visibility = body.disposition === "archive" ? "archived" : "active";
      const event = {
        eventId: body.expected.lastEventId + 1,
        fruitId: item.fruitId,
        previousEventId: body.expected.lastEventId,
        identity: {
          producerKind: item.producerKind,
          producerIdentity: item.producerIdentity,
          repository: item.repository,
          branch: item.branch,
          commit: item.commit,
        },
        disposition: body.disposition,
        visibility,
        recordedAt: "2026-12-25T00:00:00Z",
        acknowledgeGitStateUnverified: false,
        observedReviewState: item.reviewState,
        observedAt: "2026-12-25T00:00:00Z",
      };
      const updated = { ...item, disposition: body.disposition, visibility, dispositionEvent: event };
      current = {
        ...current,
        fruit: current.fruit?.map((candidate) => candidate.fruitId === item.fruitId ? updated : candidate) ?? null,
      };
      if (item.fruitId === secondId) {
        await route.fulfill({ status: 504, contentType: "text/plain", body: "response outcome unavailable" });
      } else {
        await route.fulfill({ status: 200, json: { item: updated, event, changed: true } });
      }
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    await page.getByTestId(`archive-fruit-${firstId}`).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "successful");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");

    await openWorkPage(page);
    await page.getByTestId("activity-toggle").click();
    await expect(page.getByTestId("fruit-navigation-feedback")).toHaveAttribute("data-phase", "complete");
    await expect(page.getByTestId("fruit-navigation-feedback")).toContainText("visibility: archived");
    await page.getByRole("button", { name: "Review Fruit" }).click();
    await expect(page.getByTestId("fruit-disposition-feedback")).toBeVisible();
    expect(lifecycleReads).toBe(1);
    expect(dispositionCalls).toBe(1);

    await page.getByTestId(`archive-fruit-${secondId}`).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("outcome is indeterminate");

    await openWorkspacesPage(page);
    await page.getByTestId("activity-toggle").click();
    await expect(page.getByTestId("fruit-navigation-feedback")).toHaveAttribute("data-phase", "unresolved");
    await expect(page.getByRole("button", { name: "Open Fruit to reconcile" })).toBeVisible();
    await page.getByRole("button", { name: "Open Fruit to reconcile" }).click();
    await expect(page.getByTestId("fruit-disposition-feedback")).toBeVisible();
    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect.poll(() => lifecycleReads).toBe(2);
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("Persisted Archive state is confirmed");
    expect(dispositionCalls).toBe(2);
    expect(lifecycleReads).toBe(2);
  });

  test("distinguishes Home release loading from unavailable evidence", async ({ page }) => {
    const lifecycle = emptyLifecycleInventory();
    let releaseInitial: () => void = () => {};
    let signalInitial: () => void = () => {};
    const initialStarted = new Promise<void>((resolve) => {
      signalInitial = resolve;
    });
    const initialGate = new Promise<void>((resolve) => {
      releaseInitial = resolve;
    });

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      signalInitial();
      await initialGate;
      await route.fulfill({
        status: 503,
        contentType: "text/plain",
        body: "private release check response",
      });
    });

    await completeOnboarding(page, testApiKey);
    await initialStarted;
    const status = page.getByTestId("home-release-observation");
    await expect(status).toHaveAttribute("data-state", "loading");
    await expect(status).toContainText("Loading release information.");

    releaseInitial();
    await expect(status).toHaveAttribute("data-state", "unavailable");
    await expect(status).toContainText("no previous observation");
    await expect(status).not.toContainText("private release check response");
  });

  test("labels previously observed Home release information stale after a failed refresh", async ({ page }) => {
    const lifecycle = emptyLifecycleInventory();
    lifecycle.release = {
      installedVersion: "0.5.4",
      availableVersion: "0.5.5",
      state: "available",
      checkedAt: "2026-12-19T00:00:00Z",
      lastSuccessfulCheck: "2026-12-19T00:00:00Z",
    };
    let lifecycleReads = 0;
    let holdRefresh = false;
    let failRefresh = false;
    let releaseRefresh: () => void = () => {};
    let signalRefresh: () => void = () => {};
    const refreshStarted = new Promise<void>((resolve) => {
      signalRefresh = resolve;
    });
    const refreshGate = new Promise<void>((resolve) => {
      releaseRefresh = resolve;
    });

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      if (holdRefresh) {
        holdRefresh = false;
        signalRefresh();
        await refreshGate;
      }
      if (failRefresh) {
        failRefresh = false;
        await route.fulfill({
          status: 504,
          contentType: "text/plain",
          body: "private release check response",
        });
        return;
      }
      await route.fulfill({ status: 200, json: lifecycle });
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    const release = page.getByTestId("release-availability");
    const status = page.getByTestId("home-release-observation");
    await expect(status).toHaveAttribute("data-state", "observed");
    await expect(release).toContainText("0.5.4");
    await expect(release).toContainText("0.5.5");

    await openWorkspacesPage(page);
    holdRefresh = true;
    failRefresh = true;
    await page.getByRole("button", { name: "Refresh evidence" }).click();
    await refreshStarted;
    await openHomePage(page);
    await expect(status).toHaveAttribute("data-state", "refreshing");
    await expect(status).toContainText("Previously observed release information; refresh in progress.");

    releaseRefresh();
    await expect(status).toHaveAttribute("data-state", "stale");
    await expect(status).toContainText("Previously observed release information is stale");
    await expect(status).not.toContainText("private release check response");
    await expect(release).toContainText("0.5.4");
    await expect(release).toContainText("0.5.5");
    expect(lifecycleReads).toBe(2);
  });

  test("shows read-only release availability without installation controls", async ({ page }) => {
    const lifecycle = emptyLifecycleInventory();
    lifecycle.release = {
      installedVersion: "0.5.4",
      availableVersion: "0.5.5",
      state: "available",
      checkedAt: "2026-12-19T00:00:00Z",
      lastSuccessfulCheck: "2026-12-19T00:00:00Z",
    };
    await mockStemBackend(page, { sessions: [], lifecycle });
    await completeOnboarding(page, testApiKey);
    const release = page.getByTestId("release-availability");
    await expect(release).toContainText("0.5.4");
    await expect(release).toContainText("0.5.5");
    await expect(release).toContainText("available");
    await expect(release.getByRole("button")).toHaveCount(0);
    await expect(page.getByTestId("home-release-observation")).toHaveAttribute("data-state", "observed");
    await expect(page.getByTestId("home-release-observation")).toContainText("Release information observed.");
  });

  test("shows unavailable evidence separately from an observed empty source", async ({ page }) => {
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources = [
      { source: "fruit", state: "unavailable", reason: "history database unavailable", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 0 },
      {
        source: "delegated-workspace",
        state: "unavailable",
        reason: "delegated workspace root is unavailable",
        itemCount: 0,
      },
    ];
    lifecycle.fruit = null;
    lifecycle.runWorkspaces = [];
    lifecycle.delegatedWorkspaces = null;
    await mockStemBackend(page, { sessions: [], lifecycle });
    await completeOnboarding(page, testApiKey);
    await openFruitPage(page);

    await expect(page.getByRole("heading", { name: "Fruit", exact: true, level: 1 })).toBeVisible();
    await expect(page.getByTestId("lifecycle-unavailable-fruit")).toContainText(
      "history database unavailable",
    );
    await openWorkspacesPage(page);
    await expect(page.getByTestId("lifecycle-empty-run-workspace")).toHaveText(
      "No execution workspaces were reported.",
    );
    await expect(page.getByTestId("lifecycle-unavailable-delegated-workspace")).toContainText(
      "delegated workspace root is unavailable",
    );
    await expect(page.getByRole("button", { name: /abandon|reconcile|delete|archive/i })).toHaveCount(0);
  });

  test("shows an unknown Fruit row beside retained workspaces", async ({ page }) => {
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources = [
      { source: "fruit", state: "available", itemCount: 1 },
      { source: "run-workspace", state: "available", itemCount: 1 },
      { source: "delegated-workspace", state: "available", itemCount: 1 },
    ];
    lifecycle.fruit = [
      {
        producerKind: "Seed",
        producerIdentity: "seed-unknown",
        repository: "owner/repo",
        branch: "feature/unknown",
        commit: "abc123",
        reviewState: "unknown",
        unknownReason: "repository-unavailable",
      },
    ];
    lifecycle.runWorkspaces = [
      {
        allocationRunId: "allocation-retained",
        repository: "/repo/sample",
        branch: "sprout/task-retained",
        ownershipState: "missing-registry",
        clean: false,
        cleanKnown: false,
        autoReconcileable: false,
        reason: "owned-reference registry is missing; destructive recovery is refused",
      },
    ];
    lifecycle.delegatedWorkspaces = [
      {
        pollen: "pollen",
        substrate: "demo",
        repository: "/repo/demo",
        path: "/tmp/workspaces/demo/pollen",
        currentBranch: "",
        clean: false,
        cleanKnown: false,
        fruitState: "unverified",
        fruitEvidence: "",
        workspaceVerified: false,
        branchOwned: false,
        autoReclaimable: false,
        reason: "workspace directory is not an exact configured Substrate; evidence is unavailable and it is retained",
      },
    ];
    await mockStemBackend(page, { sessions: [], lifecycle });
    await completeOnboarding(page, testApiKey);
    await openFruitPage(page);

    const fruitPage = page.getByTestId("fruit-page");
    await expect(fruitPage.getByTestId("lifecycle-fruit-row")).toContainText("repository-unavailable");
    await expect(fruitPage.getByTestId("lifecycle-fruit-row")).toContainText("unknown");
    await expect(fruitPage.getByRole("button", { name: /\b(abandon|reconcile|delete)\b/i })).toHaveCount(0);

    await openWorkspacesPage(page);
    const workspacesPage = page.getByTestId("workspaces-page");
    await expect(workspacesPage.locator('[data-kind="lifecycle-run-workspace-row"]')).toContainText("allocation-retained");
    await expect(workspacesPage.locator('[data-kind="lifecycle-run-workspace-row"]')).toContainText("Retention reason");
    await expect(workspacesPage.locator('[data-kind="lifecycle-run-workspace-row"]')).toContainText("Cleanliness not known");
    await expect(workspacesPage.locator('[data-kind="lifecycle-delegated-row"]')).toContainText("it is retained");
    await expect(workspacesPage.getByRole("button", { name: /\b(abandon|reconcile|delete)\b/i })).toHaveCount(0);
  });

  test("targets the exact retained workspace from Activity without another lifecycle read", async ({ page }) => {
    let inventoryReads = 0;
    let inspectReads = 0;
    const target = {
      allocationRunId: "alloc-target",
      repository: "/repo/demo",
      path: "/tmp/run-workspaces/alloc-target",
      branch: "sprout/task-target",
      head: "deadbeef",
      headKnown: true,
      ownershipState: "matched",
      historyState: "matched",
      clean: false,
      cleanKnown: true,
      uniqueCommits: 1,
      uniqueCommitsKnown: true,
      autoReconcileable: false,
      reason: "retained target workspace",
    };
    const decoy = { ...target, allocationRunId: "alloc-decoy", path: "/tmp/run-workspaces/alloc-decoy" };
    const current = emptyLifecycleInventory();
    current.sources = [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 2 },
      { source: "delegated-workspace", state: "available", itemCount: 1 },
    ];
    current.runWorkspaces = [decoy, target];
    current.delegatedWorkspaces = [
      {
        pollen: "pollen-target",
        substrate: "docs",
        repository: "/repo/docs",
        path: "/tmp/delegated/docs",
        currentBranch: "sprout/docs",
        clean: false,
        cleanKnown: true,
        fruitState: "unknown",
        fruitEvidence: "retained",
        workspaceVerified: true,
        branchOwned: true,
        autoReclaimable: false,
        reason: "retained delegated workspace",
      },
    ];

    await mockStemBackend(page, { sessions: [], lifecycle: current });
    await page.route("**/v1/lifecycle", async (route) => {
      if (route.request().method() === "GET") inventoryReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-target", async (route) => {
      inspectReads += 1;
      await route.fulfill({ status: 503, body: "workspace evidence is temporarily unavailable" });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkspacesPage(page);
    const readsBeforeInspect = inventoryReads;
    await page.getByTestId("inspect-run-workspace-alloc-target").click();
    await page.getByTestId("activity-toggle").click();
    const feedback = page.getByTestId("workspace-navigation-feedback");
    await expect(feedback).toHaveAttribute("data-phase", "error");
    await expect(feedback).toContainText("RunWorkspace alloc-target");
    await expect(feedback).toContainText("workspace evidence is temporarily unavailable");
    expect(inspectReads).toBe(1);

    const readsBeforeNavigation = inventoryReads;
    await feedback.getByRole("button", { name: "Open Plots" }).click();
    await expect(page.getByRole("region", { name: "Plots", exact: true }).locator("h1")).toHaveText("Plots");
    const focusedTarget = page.locator('.plot-row[aria-pressed="true"]');
    await expect(focusedTarget).toHaveCount(1);
    await expect(focusedTarget).toContainText("alloc-target");
    await expect(focusedTarget).toHaveAttribute("aria-pressed", "true");
    expect(inventoryReads).toBe(readsBeforeNavigation);
    expect(readsBeforeInspect).toBeLessThanOrEqual(readsBeforeNavigation);
  });

  test("keeps a later Plot selection and its delete target when inspections return out of order", async ({ page }) => {
    let releaseSlow: () => void = () => {};
    let signalSlow: () => void = () => {};
    const slowGate = new Promise<void>((resolve) => { releaseSlow = resolve; });
    const slowStarted = new Promise<void>((resolve) => { signalSlow = resolve; });
    const slowReport = {
      allocationRunId: "alloc-slow",
      repository: "/repo/slow",
      path: "/tmp/run-workspaces/alloc-slow",
      branch: "sprout/slow",
      head: "111111",
      headKnown: true,
      ownershipState: "matched",
      historyState: "matched",
      clean: true,
      cleanKnown: true,
      uniqueCommits: 0,
      uniqueCommitsKnown: true,
      autoReconcileable: false,
      reason: "first inspection is delayed",
    };
    const selectedReport = {
      ...slowReport,
      allocationRunId: "alloc-selected",
      repository: "/repo/selected",
      path: "/tmp/run-workspaces/alloc-selected",
      branch: "sprout/selected",
      head: "222222",
      reason: "selected workspace remains available for Botanist review",
    };
    let current = emptyLifecycleInventory();
    current.sources = [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 2 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ];
    current.runWorkspaces = [slowReport, selectedReport];
    const deleteTargets: string[] = [];
    let slowReads = 0;
    let selectedReads = 0;

    await mockStemBackend(page, { sessions: [], lifecycle: current });
    await page.route("**/v1/lifecycle", async (route) => {
      await route.fulfill({ status: 200, json: current });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-slow", async (route) => {
      slowReads += 1;
      signalSlow();
      await slowGate;
      await route.fulfill({ status: 200, json: slowReport });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-selected", async (route) => {
      selectedReads += 1;
      await route.fulfill({ status: 200, json: selectedReport });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-selected/abandon", async (route) => {
      const payload = route.request().postDataJSON() as { expected?: { allocationRunId?: string } };
      deleteTargets.push(payload.expected?.allocationRunId || "missing");
      current = emptyLifecycleInventory();
      await route.fulfill({
        status: 200,
        json: {
          report: selectedReport,
          workspaceRemoved: true,
          branchDeleted: false,
          branchPreserved: true,
          branchReason: "committed Fruit remains preserved",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkspacesPage(page);
    const slowRow = page.getByTestId("inspect-run-workspace-alloc-slow");
    const selectedRow = page.getByTestId("inspect-run-workspace-alloc-selected");
    try {
      await slowRow.click();
      await slowStarted;
      await expect(page.getByTestId("workspace-inspection-loading")).toContainText("alloc-slow");
      await selectedRow.click();
      await expect(selectedRow).toHaveAttribute("aria-pressed", "true");
      await expect(slowRow).toHaveAttribute("aria-pressed", "false");
      const panel = page.getByTestId("workspace-inspection-panel");
      await expect(panel).toContainText("alloc-selected");
      await expect(panel).toContainText("/repo/selected");
      await expect(page.getByTestId("workspace-confirm-checkbox")).toHaveCount(0);

      const staleResponse = page.waitForResponse((response) =>
        new URL(response.url()).pathname === "/v1/lifecycle/run-workspaces/alloc-slow",
      );
      releaseSlow();
      await staleResponse;
      await expect(panel).toContainText("alloc-selected");
      await expect(panel).not.toContainText("/repo/slow");

      await page.getByTestId("begin-delete-workspace").click();
      await page.getByTestId("workspace-confirm-checkbox").check();
      await page.getByTestId("confirm-abandon-workspace").click();
      await expect(page.getByTestId("workspace-action-notice")).toContainText("branch preserved");
      expect(deleteTargets).toEqual(["alloc-selected"]);
      expect(slowReads).toBe(1);
      expect(selectedReads).toBe(1);
    } finally {
      releaseSlow();
    }
  });

  test("selects a clean execution workspace, confirms reconciliation only when requested, and ignores a closed inspection response", async ({ page }) => {
    let inventoryReads = 0;
    let inspectionReads = 0;
    let reconcileCalls = 0;
    let releaseReconcile = () => {};
    const heldReconciliation = new Promise<void>((resolve) => {
      releaseReconcile = resolve;
    });
    const report = {
      allocationRunId: "alloc-clean",
      repository: "/repo/demo",
      path: "/tmp/run-workspaces/alloc-clean",
      branch: "sprout/task-clean",
      head: "deadbeef",
      fruitRepository: "example/project",
      fruitBranch: "feature/plot-review",
      fruitCommit: "a".repeat(40),
      headKnown: true,
      ownershipState: "matched",
      historyState: "matched",
      clean: true,
      cleanKnown: true,
      uniqueCommits: 0,
      uniqueCommitsKnown: true,
      autoReconcileable: true,
      reason: "RunWorkspace is clean and terminal, and its owned branch has no commits beyond the recorded base",
    };
    let current = emptyLifecycleInventory();
    current.sources = [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 1 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ];
    current.runWorkspaces = [report];

    await mockStemBackend(page, { sessions: [], lifecycle: current });
    await page.route("**/v1/lifecycle", async (route) => {
      inventoryReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-clean", async (route) => {
      inspectionReads += 1;
      await route.fulfill({ status: 200, json: report });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-clean/reconcile", async (route) => {
      reconcileCalls += 1;
      await heldReconciliation;
      await route.fulfill({
        status: 200,
        json: {
          report,
          workspaceRemoved: false,
          branchDeleted: false,
          branchPreserved: true,
          branchReason: "the workspace is retained for this observation",
        },
      });
    });

    try {
      await completeOnboarding(page, testApiKey);
      await openWorkspacesPage(page);
      const beforeReads = inventoryReads;

      await page.getByTestId("inspect-run-workspace-alloc-clean").click();
      const inspectPanel = page.getByTestId("workspace-inspection-panel");
      await expect(inspectPanel).toContainText("alloc-clean");
      const fruitGitLinks = inspectPanel.getByTestId("plot-fruit-git-links");
      await expect(fruitGitLinks.getByRole("link", { name: "Fruit repository ↗" })).toHaveAttribute("href", "https://github.com/example/project");
      await expect(fruitGitLinks.getByRole("link", { name: "Fruit branch ↗" })).toHaveAttribute("href", "https://github.com/example/project/tree/feature/plot-review");
      await expect(fruitGitLinks.getByRole("link", { name: "Fruit commit ↗" })).toHaveAttribute("href", `https://github.com/example/project/commit/${"a".repeat(40)}`);
      await expect(inspectPanel).toContainText("Delete removes this exact linked workspace");
      await expect(inspectPanel).toContainText("may also remove its owned local branch");
      await expect(inspectPanel).toContainText("Fruit claims and remote branch references are not deleted");
      await expect(page.getByTestId("workspace-confirm-checkbox")).toHaveCount(0);
      await expect(page.getByTestId("begin-delete-workspace")).toBeEnabled();

      await page.getByTestId("begin-reconcile-workspace").click();
      await page.getByTestId("workspace-confirm-checkbox").check();
      await page.getByTestId("confirm-reconcile-workspace").click();
      await expect.poll(() => reconcileCalls).toBe(1);
      await inspectPanel.getByRole("button", { name: "Close Plot details" }).click();
      await expect(inspectPanel).toHaveCount(0);
      releaseReconcile();

      await expect(page.getByTestId("workspace-action-notice")).toContainText("worktree retained");
      await expect(inspectPanel).toHaveCount(0);
      expect(reconcileCalls).toBe(1);
      expect(inventoryReads).toBeGreaterThan(beforeReads);

      await page.getByTestId("inspect-run-workspace-alloc-clean").click();
      await expect(inspectPanel).toContainText("alloc-clean");
      await expect.poll(() => inspectionReads).toBe(2);
    } finally {
      releaseReconcile();
    }
  });

  test("surfaces stale confirmation refusal, blocks dirty abandonment, and preserves Fruit", async ({ page }) => {
    let inventoryReads = 0;
    let abandonPayloads: Array<Record<string, unknown>> = [];
    const cleanReport = {
      allocationRunId: "alloc-fruit",
      repository: "/repo/demo",
      path: "/tmp/run-workspaces/alloc-fruit",
      branch: "sprout/task-fruit",
      head: "cafebabe",
      headKnown: true,
      ownershipState: "matched",
      historyState: "matched",
      clean: true,
      cleanKnown: true,
      uniqueCommits: 1,
      uniqueCommitsKnown: true,
      autoReconcileable: false,
      reason: "execution-complete checkpoint is absent; automatic recovery is refused",
    };
    const dirtyReport = {
      ...cleanReport,
      clean: false,
      reason: "RunWorkspace contains uncommitted, untracked, ignored, or submodule changes; it is retained",
    };
    let current = emptyLifecycleInventory();
    current.sources = [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 1 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ];
    current.runWorkspaces = [cleanReport];
    let inspectCount = 0;

    await mockStemBackend(page, { sessions: [], lifecycle: current });
    await page.route("**/v1/lifecycle", async (route) => {
      inventoryReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-fruit", async (route) => {
      inspectCount += 1;
      await route.fulfill({ status: 200, json: inspectCount === 2 ? dirtyReport : cleanReport });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-fruit/abandon", async (route) => {
      abandonPayloads.push(route.request().postDataJSON() as Record<string, unknown>);
      if (abandonPayloads.length === 1) {
        await route.fulfill({
          status: 409,
          body: "workspace evidence changed after inspection; inspect it again before abandonment",
        });
        return;
      }
      current = emptyLifecycleInventory();
      await route.fulfill({
        status: 200,
        json: {
          report: cleanReport,
          workspaceRemoved: true,
          branchDeleted: false,
          branchPreserved: true,
          branchReason: "branch carries committed Fruit and remains available for review",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkspacesPage(page);
    await page.getByTestId("inspect-run-workspace-alloc-fruit").click();
    await page.getByTestId("begin-delete-workspace").click();
    await page.getByTestId("workspace-confirm-checkbox").check();
    const beforeStaleReads = inventoryReads;
    await page.getByTestId("confirm-abandon-workspace").click();

    await expect(page.getByTestId("workspace-action-notice")).toContainText("409");
    await expect(page.getByTestId("workspace-action-notice")).toContainText("changed after inspection");
    expect(abandonPayloads[0]?.confirm).toBe(true);
    expect((abandonPayloads[0]?.expected as Record<string, unknown>)?.head).toBe("cafebabe");
    expect(inventoryReads).toBeGreaterThan(beforeStaleReads);

    await page.getByTestId("refresh-workspace-evidence").click();
    await expect(page.getByTestId("workspace-abandon-blocked")).toContainText("uncommitted changes");
    await expect(page.getByTestId("begin-delete-workspace")).toBeDisabled();

    await page.getByTestId("refresh-workspace-evidence").click();
    await page.getByTestId("begin-delete-workspace").click();
    await page.getByTestId("workspace-confirm-checkbox").check();
    await page.getByTestId("confirm-abandon-workspace").click();
    await expect(page.getByTestId("workspace-action-notice")).toContainText("branch preserved");
    await expect(page.getByTestId("lifecycle-empty-run-workspace")).toBeVisible();
  });

  test("blocks dirty delegated workspace and confirms clean Fruit-preserving abandonment", async ({ page }) => {
    let inventoryReads = 0;
    let abandonCalls: Array<Record<string, unknown>> = [];
    const dirtyDelegated = {
      pollen: "claude",
      substrate: "demo",
      repository: "/repo/demo",
      path: "/tmp/workspaces/demo/claude",
      currentBranch: "tendril/claude/work",
      head: "111111",
      clean: false,
      cleanKnown: true,
      fruitState: "unverified",
      fruitEvidence: "no forge credentials",
      workspaceVerified: true,
      branchOwned: true,
      uniqueWork: true,
      uniqueWorkKnown: true,
      autoReclaimable: false,
      reason: "workspace contains tracked, untracked, ignored, or submodule changes; it is retained",
    };
    const cleanDelegated = {
      ...dirtyDelegated,
      clean: true,
      reason: "branch contains unique committed Fruit; it is retained",
    };
    let current = emptyLifecycleInventory();
    current.sources = [
      { source: "fruit", state: "available", itemCount: 0 },
      { source: "run-workspace", state: "available", itemCount: 0 },
      { source: "delegated-workspace", state: "available", itemCount: 1 },
    ];
    current.delegatedWorkspaces = [dirtyDelegated];
    let inspectCount = 0;

    await mockStemBackend(page, { sessions: [], lifecycle: current });
    await page.route("**/v1/lifecycle", async (route) => {
      inventoryReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    await page.route("**/v1/lifecycle/delegated-workspaces/inspect", async (route) => {
      inspectCount += 1;
      await route.fulfill({ status: 200, json: inspectCount === 1 ? dirtyDelegated : cleanDelegated });
    });
    await page.route("**/v1/lifecycle/delegated-workspaces/abandon", async (route) => {
      abandonCalls.push(route.request().postDataJSON() as Record<string, unknown>);
      current = emptyLifecycleInventory();
      await route.fulfill({
        status: 200,
        json: {
          report: cleanDelegated,
          worktreeRemoved: true,
          branchDeleted: false,
          branchPreserved: true,
          branchReason: "branch contains unique Fruit without verified merged evidence",
        },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkspacesPage(page);
    await page.getByTestId("inspect-delegated-workspace-demo-claude").click();
    await expect(page.getByTestId("workspace-abandon-blocked")).toContainText("uncommitted changes");
    await expect(page.getByTestId("begin-delete-workspace")).toBeDisabled();
    expect(abandonCalls).toHaveLength(0);

    await page.getByTestId("refresh-workspace-evidence").click();
    const beforeReads = inventoryReads;
    await page.getByTestId("begin-delete-workspace").click();
    const inspection = page.getByTestId("workspace-inspection-panel");
    await expect(inspection).toContainText("may remove its exact owned local branch");
    await expect(inspection).toContainText("branch remains available for review");
    await expect(inspection).toContainText("Fruit claims and remote branch references are not deleted");
    await page.getByTestId("workspace-confirm-checkbox").check();
    await page.getByTestId("confirm-abandon-workspace").click();
    await expect(page.getByTestId("workspace-action-notice")).toContainText("branch preserved");
    await expect(page.getByTestId("lifecycle-empty-delegated-workspace")).toBeVisible();
    expect(abandonCalls).toHaveLength(1);
    expect(abandonCalls[0]?.pollen).toBe("claude");
    expect(abandonCalls[0]?.substrate).toBe("demo");
    expect(abandonCalls[0]?.confirm).toBe(true);
    expect(inventoryReads).toBeGreaterThan(beforeReads);
  });

  test("manages active, archived, and all Fruit views with unknown acknowledgement and Seed matching preserved", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-fruit-archival", origin: "rest" });
    const outstandingId = `fruit-${"1".repeat(64)}`;
    const unknownId = `fruit-${"2".repeat(64)}`;
    const archivedSeedItem = {
      fruitId: outstandingId,
      producerKind: "seed",
      producerIdentity: "seed-fruit-archival",
      phytomerId: session.sessionId,
      repository: "opentendril/opentendril",
      branch: "tendril/seed-fruit-archival",
      commit: "aaa111",
      publicationState: "published",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const unknownItem = {
      fruitId: unknownId,
      producerKind: "sprout",
      producerIdentity: "sprout-fruit-unknown",
      repository: "github.com/org/unavailable",
      branch: "review/unknown",
      commit: "bbb222",
      publicationState: "published",
      reviewState: "unknown",
      unknownReason: "repository-unavailable",
      disposition: "unreviewed",
      visibility: "active",
    };
    const counts = { outstanding: 1, unknown: 1, closedUnmerged: 0, merged: 0, total: 2 };
    let fruitItems = [archivedSeedItem, unknownItem];
    const dispositionPayloads: Array<{ url: string; body: Record<string, unknown> }> = [];
    let nextEventId = 1;
    let failNextStale = false;

    const currentLifecycle = () => ({
      sources: [
        { source: "fruit", state: "available", itemCount: fruitItems.length },
        { source: "run-workspace", state: "available", itemCount: 0 },
        { source: "delegated-workspace", state: "available", itemCount: 0 },
      ],
      fruit: fruitItems,
      fruitCounts: counts,
      runWorkspaces: [],
      delegatedWorkspaces: [],
    });

    await mockStemBackend(page, { sessions: [session], lifecycle: currentLifecycle() });
    await serveSeed(page, {
      phytomerId: session.sessionId,
      handle: "seed-fruit-archival",
      goal: "preserve archived Seed review state",
      status: "settled",
      executionOutcome: "completed",
      verificationOutcome: "not-requested",
      branch: "tendril/seed-fruit-archival",
      commit: "aaa111",
      fruitRepository: "opentendril/opentendril",
      fruitPublicationState: "published",
    });
    await page.route("**/v1/fruit", async (route) => {
      await route.fulfill({ status: 200, json: { items: fruitItems, counts } });
    });
    await page.route("**/v1/lifecycle", async (route) => {
      await route.fulfill({ status: 200, json: currentLifecycle() });
    });
    await page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      const url = route.request().url();
      const body = route.request().postDataJSON() as Record<string, unknown>;
      dispositionPayloads.push({ url, body });
      if (failNextStale) {
        failNextStale = false;
        await route.fulfill({
          status: 409,
          body: "Fruit evidence or disposition changed; inspect again before confirming",
        });
        return;
      }
      const id = /\/v1\/lifecycle\/fruit\/([^/]+)\/disposition$/.exec(url)?.[1];
      const action = body.disposition as "keep" | "archive";
      const visibility = action === "archive" ? "archived" : "active";
      let updatedItem: (typeof fruitItems)[number] | undefined;
      let event: Record<string, unknown> | undefined;
      fruitItems = fruitItems.map((item) => {
        if (item.fruitId !== id) return item;
        event = {
          eventId: nextEventId++,
          fruitId: item.fruitId,
          previousEventId: (item as { dispositionEvent?: { eventId: number } }).dispositionEvent?.eventId ?? 0,
          identity: {
            producerKind: item.producerKind,
            producerIdentity: item.producerIdentity,
            repository: item.repository,
            branch: item.branch,
            commit: item.commit,
          },
          disposition: action,
          visibility,
          recordedAt: "2026-12-20T12:00:00Z",
          acknowledgeGitStateUnverified: Boolean(body.acknowledgeGitStateUnverified),
          observedReviewState: item.reviewState,
          ...(item.unknownReason ? { observedUnknownReason: item.unknownReason } : {}),
          observedAt: "2026-12-20T12:00:00Z",
        };
        updatedItem = { ...item, disposition: action, visibility, dispositionEvent: event } as typeof item;
        return updatedItem;
      });
      await route.fulfill({
        status: 200,
        json: { item: updatedItem, event, changed: true },
      });
    });

    await completeOnboarding(page, testApiKey);
    await openWorkPage(page);
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
    await openFruitPage(page);
    await expect(page.getByTestId("fruit-review-pressure")).toContainText("1 awaiting review, 1 with unknown status");
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(2);

    // Archive unknown Fruit: must require explicit unverified acknowledgement.
    await page.getByTestId(`archive-fruit-${unknownId}`).click();
    const confirmation = page.getByTestId("fruit-disposition-panel");
    await expect(confirmation).toContainText("Git review unknown");
    await expect(confirmation).toContainText("Not yet reviewed");
    await expect(confirmation).toContainText("Active");
    await expect(confirmation).not.toContainText("unreviewed");
    await expect(page.getByTestId("fruit-unknown-warning")).toContainText("repository-unavailable");
    await page.getByTestId("fruit-confirm-checkbox").check();
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeDisabled();
    await page.getByTestId("fruit-ack-unverified-checkbox").check();
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeEnabled();
    await page.getByTestId("confirm-fruit-disposition").click();

    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");
    expect(dispositionPayloads[0]?.body.acknowledgeGitStateUnverified).toBe(true);
    await expect(page.getByTestId("fruit-view-active")).toContainText("Active (1)");
    await expect(page.getByTestId("fruit-view-archived")).toContainText("Archived (1)");
    await expect(page.getByTestId("fruit-view-all")).toContainText("All (2)");

    // Archived view keeps unknown reviewState, unknownReason, and acknowledgement visible.
    await page.getByTestId("fruit-view-archived").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(1);
    await expect(page.getByTestId("lifecycle-fruit-row")).toContainText("unknown");
    await expect(page.getByTestId("lifecycle-fruit-row")).toContainText("repository-unavailable");
    await expect(page.getByTestId("lifecycle-fruit-row")).toContainText("acknowledged");

    // Archive outstanding Seed Fruit: review-pressure count and Seed matching stay outstanding.
    await page.getByTestId("fruit-view-active").click();
    await page.getByTestId(`archive-fruit-${outstandingId}`).click();
    await expect(page.getByTestId("fruit-unknown-warning")).toHaveCount(0);
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-review-pressure")).toContainText("1 awaiting review, 1 with unknown status");
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
    await expect(page.getByTestId("fruit-visibility")).toHaveText("Visibility: archived");

    // All view shows both archived rows; stale 409 refusal surfaces explicitly; restore returns to Active.
    await page.getByTestId("fruit-view-all").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(2);
    failNextStale = true;
    await page.getByTestId(`keep-fruit-${outstandingId}`).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("409");
    await expect(page.getByTestId("fruit-disposition-panel")).toBeVisible();

    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: active");
    await page.getByTestId("fruit-view-active").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(1);
    await expect(page.getByTestId("lifecycle-fruit-row")).toContainText("Kept active");
    await expect(page.getByTestId("fruit-review-state")).toHaveText("outstanding");
  });

  test("shows pending disposition, blocks duplicate submission, and applies the authoritative response without rescans", async ({ page }) => {
    const fruitId = "fruit-disposition-pending";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-disposition-pending",
      repository: "owner/repo",
      branch: "feature/disposition",
      commit: "abc123",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [item];
    let current = lifecycle;
    let lifecycleReads = 0;
    let fruitReads = 0;
    let dispositionCalls = 0;
    let releasePost: () => void = () => {};
    let signalPost: () => void = () => {};
    const postStarted = new Promise<void>((resolve) => {
      signalPost = resolve;
    });
    const postGate = new Promise<void>((resolve) => {
      releasePost = resolve;
    });

    const backend = await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    page.route("**/v1/fruit", async (route) => {
      fruitReads += 1;
      await route.fulfill({
        status: 200,
        json: {
          items: [],
          counts: { outstanding: 0, unknown: 0, closedUnmerged: 0, merged: 0, total: 0 },
        },
      });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      signalPost();
      await postGate;
      const body = route.request().postDataJSON() as {
        disposition: "keep" | "archive";
        expected: { lastEventId: number };
      };
      const visibility = body.disposition === "archive" ? "archived" : "active";
      const event = {
        eventId: body.expected.lastEventId + 1,
        fruitId,
        previousEventId: body.expected.lastEventId,
        identity: {
          producerKind: item.producerKind,
          producerIdentity: item.producerIdentity,
          repository: item.repository,
          branch: item.branch,
          commit: item.commit,
        },
        disposition: body.disposition,
        visibility,
        recordedAt: "2026-12-25T00:00:00Z",
        acknowledgeGitStateUnverified: false,
        observedReviewState: item.reviewState,
        observedAt: "2026-12-25T00:00:00Z",
      };
      const updated = { ...item, disposition: body.disposition, visibility, dispositionEvent: event };
      current = { ...current, fruit: [updated] };
      await route.fulfill({ status: 200, json: { item: updated, event, changed: true } });
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    await page.getByTestId("archive-fruit-" + fruitId).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await postStarted;

    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "pending");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("Recording Archive disposition");
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeDisabled();
    expect(dispositionCalls).toBe(1);

    releasePost();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");
    await page.getByTestId("fruit-view-archived").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveAttribute("data-visibility", "archived");
    await expect(page.getByTestId("fruit-view-active")).toContainText("Active (0)");
    await expect(page.getByTestId("fruit-view-archived")).toContainText("Archived (1)");
    expect(lifecycleReads).toBe(1);
    expect(fruitReads).toBe(0);
    expect(dispositionCalls).toBe(1);
    expect(backend.lastSessionsAuthHeader()).toBe("Bearer " + testApiKey);
  });

  test("preserves successful Fruit and stale inventory across late and failed observations", async ({ page }) => {
    const fruitId = "fruit-disposition-race";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-disposition-race",
      repository: "owner/repo",
      branch: "feature/race",
      commit: "def456",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [item];
    let current = lifecycle;
    let lifecycleReads = 0;
    let fruitReads = 0;
    let dispositionCalls = 0;
    let holdNextLifecycle = false;
    let failNextLifecycle = false;
    let releaseHeld: () => void = () => {};
    let signalHeld: () => void = () => {};
    const heldStarted = new Promise<void>((resolve) => {
      signalHeld = resolve;
    });
    const heldGate = new Promise<void>((resolve) => {
      releaseHeld = resolve;
    });

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      const snapshot = JSON.parse(JSON.stringify(current)) as LifecycleInventory;
      if (holdNextLifecycle) {
        holdNextLifecycle = false;
        signalHeld();
        await heldGate;
      }
      if (failNextLifecycle) {
        failNextLifecycle = false;
        await route.fulfill({
          status: 504,
          contentType: "text/html",
          body: "<!doctype html><html><body><h1>Gateway Timeout</h1>private gateway body</body></html>",
        });
        return;
      }
      await route.fulfill({ status: 200, json: snapshot });
    });
    page.route("**/v1/fruit", async (route) => {
      fruitReads += 1;
      await route.fulfill({ status: 200, json: { items: [], counts: { outstanding: 0, unknown: 0, closedUnmerged: 0, merged: 0, total: 0 } } });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      const body = route.request().postDataJSON() as {
        disposition: "keep" | "archive";
        expected: { lastEventId: number };
      };
      const visibility = body.disposition === "archive" ? "archived" : "active";
      const event = {
        eventId: body.expected.lastEventId + 1,
        fruitId,
        previousEventId: body.expected.lastEventId,
        identity: {
          producerKind: item.producerKind,
          producerIdentity: item.producerIdentity,
          repository: item.repository,
          branch: item.branch,
          commit: item.commit,
        },
        disposition: body.disposition,
        visibility,
        recordedAt: "2026-12-25T00:00:00Z",
        acknowledgeGitStateUnverified: false,
        observedReviewState: item.reviewState,
        observedAt: "2026-12-25T00:00:00Z",
      };
      const updated = { ...item, disposition: body.disposition, visibility, dispositionEvent: event };
      current = { ...current, fruit: [updated] };
      await route.fulfill({ status: 200, json: { item: updated, event, changed: true } });
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    holdNextLifecycle = true;
    await page.getByRole("button", { name: "Refresh evidence" }).click();
    await heldStarted;

    await page.getByTestId("archive-fruit-" + fruitId).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");
    expect(dispositionCalls).toBe(1);

    releaseHeld();
    await expect.poll(() => lifecycleReads).toBe(2);
    await page.getByTestId("fruit-view-archived").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveAttribute("data-visibility", "archived");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");

    failNextLifecycle = true;
    await page.getByRole("button", { name: "Refresh evidence" }).click();
    await expect(page.getByTestId("lifecycle-stale-inventory")).toContainText("previously observed information (stale)");
    await expect(page.getByTestId("lifecycle-stale-inventory")).not.toContainText("private gateway body");
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveAttribute("data-visibility", "archived");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");
    expect(lifecycleReads).toBe(3);
    expect(fruitReads).toBe(0);
  });

  test("does not retry after a pre-persistence transport failure or treat unchanged evidence as terminal", async ({ page }) => {
    const fruitId = "fruit-disposition-before-persist";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-before-persist",
      repository: "owner/repo",
      branch: "feature/before",
      commit: "ghi789",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [item];
    let current = lifecycle;
    let lifecycleReads = 0;
    let dispositionCalls = 0;

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      await route.abort("failed");
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    await page.getByTestId("archive-fruit-" + fruitId).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeDisabled();
    expect(dispositionCalls).toBe(1);

    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("did not confirm the requested persisted state");
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeDisabled();
    expect(dispositionCalls).toBe(1);

    const event = {
      eventId: 1,
      fruitId,
      previousEventId: 0,
      identity: {
        producerKind: item.producerKind,
        producerIdentity: item.producerIdentity,
        repository: item.repository,
        branch: item.branch,
        commit: item.commit,
      },
      disposition: "archive",
      visibility: "archived",
      recordedAt: "2026-12-25T00:00:00Z",
      acknowledgeGitStateUnverified: false,
      observedReviewState: item.reviewState,
      observedAt: "2026-12-25T00:00:00Z",
    };
    const unrelatedCursorEvent = { ...event, previousEventId: 9 };
    current = {
      ...current,
      fruit: [{ ...item, disposition: "archive", visibility: "archived", dispositionEvent: unrelatedCursorEvent }],
    };
    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("did not confirm the requested persisted state");
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");

    const wrongClaimEvent = {
      ...event,
      identity: { ...event.identity, branch: "feature/not-this-claim" },
    };
    current = {
      ...current,
      fruit: [{ ...item, disposition: "archive", visibility: "archived", dispositionEvent: wrongClaimEvent }],
    };
    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("did not confirm the requested persisted state");

    current = { ...current, fruit: [{ ...item, disposition: "archive", visibility: "archived", dispositionEvent: event }] };
    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("Persisted Archive state is confirmed at event 1");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("does not establish whether the original request committed");
    await page.getByTestId("fruit-view-archived").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveAttribute("data-visibility", "archived");
    await expect(page.getByTestId("keep-fruit-" + fruitId)).toBeDisabled();
    expect(dispositionCalls).toBe(1);
    expect(lifecycleReads).toBe(5);
  });

  test("reconciles a transport failure after persistence from the exact lifecycle event", async ({ page }) => {
    const fruitId = "fruit-disposition-after-persist";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-after-persist",
      repository: "owner/repo",
      branch: "feature/after",
      commit: "jkl012",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [item];
    let current = lifecycle;
    let lifecycleReads = 0;
    let dispositionCalls = 0;

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      await route.fulfill({ status: 200, json: current });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      const body = route.request().postDataJSON() as {
        disposition: "keep" | "archive";
        expected: { lastEventId: number };
      };
      const event = {
        eventId: body.expected.lastEventId + 13,
        fruitId,
        previousEventId: body.expected.lastEventId,
        identity: {
          producerKind: item.producerKind,
          producerIdentity: item.producerIdentity,
          repository: item.repository,
          branch: item.branch,
          commit: item.commit,
        },
        disposition: body.disposition,
        visibility: "archived",
        recordedAt: "2026-12-25T00:00:00Z",
        acknowledgeGitStateUnverified: false,
        observedReviewState: item.reviewState,
        observedAt: "2026-12-25T00:00:00Z",
      };
      current = { ...current, fruit: [{ ...item, disposition: "archive", visibility: "archived", dispositionEvent: event }] };
      await route.abort("failed");
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    await page.getByTestId("archive-fruit-" + fruitId).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("confirm-fruit-disposition")).toBeDisabled();
    expect(dispositionCalls).toBe(1);

    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("Persisted Archive state is confirmed at event 13");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("does not establish whether the original request committed");
    await page.getByTestId("fruit-view-archived").click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveAttribute("data-visibility", "archived");
    await expect(page.getByTestId("keep-fruit-" + fruitId)).toBeDisabled();
    expect(dispositionCalls).toBe(1);
    expect(lifecycleReads).toBe(2);
  });

  test("does not offer Seed review when a Fruit record has no exact producer identity", async ({ page }) => {
    const session = makeSession({ sessionId: "tendril-fruit-missing-seed-identity", origin: "rest" });
    const fruit = {
      fruitId: "fruit-missing-seed-identity",
      producerKind: "seed",
      producerIdentity: "",
      phytomerId: session.sessionId,
      repository: "example/project",
      branch: "feature/missing-seed-identity",
      commit: "abc123",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [fruit];

    await mockStemBackend(page, { sessions: [session], lifecycle });
    await completeOnboarding(page, testApiKey);
    await openFruitPage(page);

    const row = page.getByTestId("lifecycle-fruit-row");
    await expect(row).toHaveCount(1);
    await expect(row.getByTestId("review-fruit-fruit-missing-seed-identity")).toHaveCount(0);
    await expect(row).toContainText("Captured engineering evidence is not linked to this Fruit record.");
  });

  test("keeps Plot inspection available while a Fruit outcome remains indeterminate", async ({ page }) => {
    const fruitId = "fruit-indeterminate-plot-selection";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-indeterminate-plot-selection",
      repository: "owner/repo",
      branch: "feature/indeterminate-plot-selection",
      commit: "c".repeat(40),
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const plot = {
      allocationRunId: "alloc-indeterminate-fruit",
      repository: "/repo/indeterminate-fruit",
      path: "/tmp/run-workspaces/indeterminate-fruit",
      branch: "sprout/indeterminate-fruit",
      ownershipState: "matched",
      historyState: "matched",
      clean: false,
      cleanKnown: true,
      autoReconcileable: false,
      reason: "uncommitted workspace is retained",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources = [
      { source: "fruit", state: "available", itemCount: 1 },
      { source: "run-workspace", state: "available", itemCount: 1 },
      { source: "delegated-workspace", state: "available", itemCount: 0 },
    ];
    lifecycle.fruit = [item];
    lifecycle.runWorkspaces = [plot];

    await mockStemBackend(page, { sessions: [], lifecycle });
    await page.route("**/v1/lifecycle", async (route) => {
      await route.fulfill({ status: 200, json: lifecycle });
    });
    await page.route("**/v1/lifecycle/run-workspaces/alloc-indeterminate-fruit", async (route) => {
      await route.fulfill({ status: 200, json: plot });
    });
    await page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      await route.abort("failed");
    });

    await completeOnboarding(page, testApiKey);
    await openFruitPage(page);
    await page.getByTestId(`archive-fruit-${fruitId}`).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId(`archive-fruit-${fruitId}`)).toBeDisabled();

    await openWorkspacesPage(page);
    const row = page.getByTestId("inspect-run-workspace-alloc-indeterminate-fruit");
    await expect(row).toBeEnabled();
    await row.click();
    await expect(page.getByTestId("workspace-inspection-panel")).toContainText("alloc-indeterminate-fruit");
    await expect(page.getByTestId("workspace-abandon-blocked")).toContainText("uncommitted changes");
  });

  test("keeps an unresolved disposition blocked across reload and shows feedback without inventory", async ({ page }) => {
    const fruitId = "fruit-disposition-reload";
    const item = {
      fruitId,
      producerKind: "sprout",
      producerIdentity: "sprout-disposition-reload",
      repository: "owner/repo",
      branch: "feature/reload",
      commit: "reload123",
      reviewState: "outstanding",
      disposition: "unreviewed",
      visibility: "active",
    };
    const lifecycle = emptyLifecycleInventory();
    lifecycle.sources[0] = { source: "fruit", state: "available", itemCount: 1 };
    lifecycle.fruit = [item];
    let lifecycleReads = 0;
    let lifecycleUnavailable = false;
    let dispositionCalls = 0;
    let releasePost: () => void = () => {};
    let signalPost: () => void = () => {};
    const postStarted = new Promise<void>((resolve) => {
      signalPost = resolve;
    });
    const postGate = new Promise<void>((resolve) => {
      releasePost = resolve;
    });

    await mockStemBackend(page, { sessions: [], lifecycle });
    page.route("**/v1/lifecycle", async (route) => {
      lifecycleReads += 1;
      if (lifecycleUnavailable) {
        await route.fulfill({
          status: 503,
          contentType: "text/html",
          body: "<!doctype html><html><body>private unavailable response</body></html>",
        });
        return;
      }
      await route.fulfill({ status: 200, json: lifecycle });
    });
    page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      dispositionCalls += 1;
      signalPost();
      await postGate;
      try {
        await route.abort("failed");
      } catch {
        // Reload may already have cancelled the in-flight browser request.
      }
    });

    await completeOnboarding(page, testApiKey);
    await expect.poll(() => lifecycleReads).toBe(1);
    await openFruitPage(page);
    await page.getByTestId("archive-fruit-" + fruitId).click();
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await postStarted;
    await expect.poll(async () =>
      page.evaluate(() => window.sessionStorage.getItem("opentendril.unresolvedFruitDisposition")),
    ).not.toBeNull();

    lifecycleUnavailable = true;
    await page.reload();
    releasePost();
    await expect.poll(() => lifecycleReads).toBe(2);
    await openFruitPage(page);
    await expect(page.getByTestId("lifecycle-request-error")).toBeVisible();
    await expect(page.getByTestId("fruit-disposition-feedback")).toBeVisible();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("fruit-action-notice")).toContainText("unresolved when this page reloaded");
    await expect(page.locator('[aria-label="Fruit"]')).toHaveCount(0);
    await expect(page.getByTestId("fruit-action-notice")).not.toContainText("private unavailable response");

    lifecycleUnavailable = false;
    await page.getByRole("button", { name: "Refresh evidence" }).click();
    await expect.poll(() => lifecycleReads).toBe(3);
    await expect(page.getByTestId("lifecycle-fruit-row")).toBeVisible();
    await expect(page.getByTestId("archive-fruit-" + fruitId)).toBeDisabled();
    await expect(page.getByTestId("keep-fruit-" + fruitId)).toBeDisabled();
    await page.getByTestId("reconcile-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("did not confirm the requested persisted state");
    await expect(page.getByTestId("archive-fruit-" + fruitId)).toBeDisabled();
    expect(dispositionCalls).toBe(1);
    expect(lifecycleReads).toBe(4);
  });

});
