// Central command-center store.
//
// Hydration contract (the "no flash of empty" rule): on boot or reconnect we
// (1) open the WebSocket immediately and buffer whatever it emits,
// (2) hydrate cold state from REST (/v1/sessions + per-session history),
// (3) replay persisted event records into the garden, then flush the live
//     buffer on top, then switch to pass-through live mode.
// Previously rendered state is never cleared while this runs. The swap is a
// merge, so a refresh mid-orchestration re-grows the garden from history and
// picks up the live feed without a visible seam.

import { create } from "zustand";
import { currentConnection } from "./connection";
import {
  stemApi,
  websocketUrl,
  StemApiError,
  NotSeedWatchError,
  isAbortError,
} from "../lib/api";
import { newIdempotencyKey } from "../lib/idempotency";
import { seedStatusIsTerminal } from "../lib/seed";
import { StemSocket, type WsStatus } from "../lib/ws";
import {
  applyGardenEvent,
  emptyGarden,
  type GardenState,
} from "./garden";
import type {
  ChatMessage,
  ContinuationRequest,
  DelegatedWorkspaceAbandonResult,
  EventRecord,
  FruitDispositionExpected,
  FruitDispositionInput,
  FruitDispositionResult,
  FruitInventoryItem,
  FruitInventory,
  LifecycleDelegatedWorkspace,
  LifecycleInventory,
  LifecycleRunWorkspace,
  PendingConfirmation,
  PhytomerObservation,
  Preferences,
  RunWorkspaceResult,
  SeedGrowRequest,
  SeedRun,
  Session,
  SproutRun,
  StemEvent,
} from "../lib/types";

const TICKER_LIMIT = 60;
const ACTIVE_SESSION_KEY = "opentendril.activeSession";
const UNRESOLVED_FRUIT_DISPOSITION_KEY = "opentendril.unresolvedFruitDisposition";
const RECENT_SESSION_LIMIT = 10;
const MAX_BACKGROUND_RUN_REQUESTS = 3;
const RUN_REFRESH_DEBOUNCE_MS = 250;
const SESSION_REFRESH_DEBOUNCE_MS = 750;
export const PENDING_CONFIRMATION_REFRESH_MS = 5000;

export type Hydration = "idle" | "hydrating" | "ready" | "error";
export type EvidenceState = "loading" | "ready" | "error";
export type SeedReviewPhase = "idle" | "loading" | "ready" | "unavailable" | "error";

export interface SeedReviewStatus {
  phase: SeedReviewPhase;
  message?: string;
}

export interface DrilldownTarget {
  run: SproutRun;
  events: EventRecord[];
  evidenceState: EvidenceState;
  evidenceError?: string;
}

export type SeedDispatchPhase = "idle" | "pending" | "ambiguous" | "rejected";

export interface SeedDispatchState {
  phase: SeedDispatchPhase;
  request?: SeedGrowRequest;
  message?: string;
}

export type PhytomerWatchPhase =
  | "idle"
  | "connecting"
  | "open"
  | "terminal"
  | "not-seed"
  | "error";

export interface PhytomerWatchState {
  phase: PhytomerWatchPhase;
  error?: string;
}

export type ContinuationPhase = "idle" | "pending" | "rejected" | "ambiguous";

export interface ContinuationState {
  phase: ContinuationPhase;
  phytomerId?: string;
  intent?: string;
  idempotencyKey?: string;
  message?: string;
}

export type FruitLoadStatus = "idle" | "loading" | "ready" | "error";
export type LifecycleLoadStatus = FruitLoadStatus;

export type WorkspaceInspection =
  | {
      kind: "run-workspace";
      allocationRunId: string;
      report: LifecycleRunWorkspace;
    }
  | {
      kind: "delegated-workspace";
      pollen: string;
      substrate: string;
      report: LifecycleDelegatedWorkspace;
    };

export type WorkspaceTarget =
  | { kind: "run-workspace"; allocationRunId: string }
  | { kind: "delegated-workspace"; pollen: string; substrate: string };

export interface WorkspaceNotice {
  kind: "success" | "error";
  message: string;
  target: WorkspaceTarget;
}

export type FruitDispositionPhase = "pending" | "successful" | "rejected" | "indeterminate";

export interface FruitDispositionOperation {
  phase: FruitDispositionPhase;
  fruitId: string;
  disposition: FruitDispositionInput["disposition"];
  expected: FruitDispositionExpected;
  message: string;
  persistedStateConfirmed?: boolean;
  persistedEventId?: number;
}

export type PendingStatus = "idle" | "loading" | "ready" | "error";
export type PendingActionKind = "approve" | "deny";

export interface PendingActionState {
  id: string;
  kind: PendingActionKind;
}

export type PendingNoticePhase = "recorded" | "stale" | "failed" | "unreconciled";

export interface PendingNotice {
  phase: PendingNoticePhase;
  message: string;
}

export interface SeedWorkInput {
  substrate: string;
  goal: string;
  maxIterations?: number;
  timeoutSeconds?: number;
}

interface StemStore {
  wsStatus: WsStatus;
  hydration: Hydration;
  hydrationError: string | null;

  sessions: Session[];
  activeSessionId: string | null;
  messagesBySession: Record<string, ChatMessage[]>;
  runsBySession: Record<string, SproutRun[]>;
  eventsBySession: Record<string, EventRecord[]>;
  eventsStatusBySession: Record<string, EvidenceState>;
  garden: GardenState;
  ticker: StemEvent[];
  drilldown: DrilldownTarget | null;
  seedReviewPhytomerId: string | null;
  seedReviewStatusByPhytomer: Record<string, SeedReviewStatus>;
  configuredSubstrates: string[];
  // False until boot has restored any unresolved Seed retry. New dispatch stays closed.
  dispatchReady: boolean;
  seedDispatch: SeedDispatchState;
  seedRunByPhytomer: Record<string, SeedRun>;
  seedCollectErrorByPhytomer: Record<string, string>;
  knownSeedHandleByPhytomer: Record<string, string>;
  observationByPhytomer: Record<string, PhytomerObservation>;
  watchByPhytomer: Record<string, PhytomerWatchState>;
  continuation: ContinuationState;
  fruitInventory: FruitInventory | null;
  fruitStatus: FruitLoadStatus;
  fruitError: string | null;
  lifecycleInventory: LifecycleInventory | null;
  lifecycleStatus: LifecycleLoadStatus;
  lifecycleError: string | null;
  lifecycleObservedAt: string | null;
  workspaceInspection: WorkspaceInspection | null;
  workspaceInspectionObservedAt: string | null;
  workspaceInspecting: boolean;
  workspaceOperationTarget: WorkspaceTarget | null;
  workspaceActionBusy: boolean;
  workspaceNotice: WorkspaceNotice | null;
  fruitDispositionOperation: FruitDispositionOperation | null;
  fruitDispositionReconciling: boolean;
  // Last successful GET /v1/delegation/pending. Never written from EventBus
  // frames and never stored in browser persistence.
  pendingConfirmations: PendingConfirmation[];
  pendingStatus: PendingStatus;
  pendingError: string | null;
  pendingAction: PendingActionState | null;
  pendingNotice: PendingNotice | null;

  boot: () => void;
  loadLifecycleInventory: () => Promise<void>;
  inspectRunWorkspace: (allocationRunId: string) => Promise<void>;
  reconcileRunWorkspace: (allocationRunId: string) => Promise<void>;
  abandonRunWorkspace: (
    allocationRunId: string,
    expected: LifecycleRunWorkspace,
  ) => Promise<void>;
  inspectDelegatedWorkspace: (pollen: string, substrate: string) => Promise<void>;
  abandonDelegatedWorkspace: (
    pollen: string,
    substrate: string,
    expected: LifecycleDelegatedWorkspace,
  ) => Promise<void>;
  recordFruitDisposition: (
    fruitId: string,
    input: FruitDispositionInput,
  ) => Promise<boolean>;
  reconcileFruitDisposition: () => Promise<boolean>;
  clearWorkspaceInspection: () => void;
  shutdown: () => void;
  selectSession: (sessionId: string) => void;
  updatePreferences: (preferences: Preferences) => Promise<void>;
  resolvePendingConfirmation: (id: string, kind: PendingActionKind) => Promise<void>;
  startSeed: (input: SeedWorkInput) => Promise<void>;
  retrySeedDispatch: () => Promise<void>;
  continueSeed: (intent: string) => Promise<void>;
  retryContinuation: () => Promise<void>;
  openDrilldown: (run: SproutRun) => void;
  openSeedReview: (phytomerId: string, expectedHandle?: string) => void;
  closeDrilldown: () => void;
}

function recordToStemEvent(record: EventRecord): StemEvent {
  return {
    type: record.type,
    timestamp: record.createdAt,
    source: record.source,
    sessionId: record.sessionId || undefined,
    data: record.data,
  };
}

/** Per-token stream frames are too chatty for the ticker; keep boundaries. */
function tickerWorthy(event: StemEvent): boolean {
  if (event.type === "connected") return false;
  if (event.type === "stream-token") {
    const kind = event.data?.["type"];
    return kind === "stream.start" || kind === "stream.end";
  }
  return true;
}


function normalizedLifecycleInventory(inventory: LifecycleInventory): LifecycleInventory {
  return {
    sources: inventory.sources ?? [],
    fruit: inventory.fruit ?? null,
    fruitCounts: inventory.fruitCounts,
    runWorkspaces: inventory.runWorkspaces ?? null,
    delegatedWorkspaces: inventory.delegatedWorkspaces ?? null,
    release: inventory.release,
  };
}

function upsertFruitItem(items: FruitInventoryItem[], item: FruitInventoryItem): FruitInventoryItem[] {
  const index = items.findIndex((candidate) => candidate.fruitId === item.fruitId);
  if (index < 0) return [...items, item];
  return items.map((candidate, currentIndex) => (currentIndex === index ? item : candidate));
}

function itemFromDispositionResult(result: FruitDispositionResult): FruitInventoryItem {
  return {
    ...result.item,
    disposition: result.event.disposition,
    visibility: result.event.visibility,
    dispositionEvent: result.event,
  };
}

function applyFruitItemToLifecycle(
  inventory: LifecycleInventory | null,
  item: FruitInventoryItem,
): LifecycleInventory | null {
  if (!inventory?.fruit) return inventory;
  const fruit = upsertFruitItem(inventory.fruit, item);
  return {
    ...inventory,
    fruit,
    sources: inventory.sources.map((source) =>
      source.source === "fruit" ? { ...source, itemCount: fruit.length } : source,
    ),
  };
}

function applyFruitItemToInventory(
  inventory: FruitInventory | null,
  item: FruitInventoryItem,
): FruitInventory | null {
  if (!inventory) return inventory;
  return { ...inventory, items: upsertFruitItem(inventory.items, item) };
}

function dispositionEvidenceMatches(
  inventory: LifecycleInventory,
  operation: FruitDispositionOperation,
): boolean {
  const item = inventory.fruit?.find((candidate) => candidate.fruitId === operation.fruitId);
  const event = item?.dispositionEvent;
  if (!item || !event) return false;

  const expected = operation.expected;
  const targetVisibility = operation.disposition === "archive" ? "archived" : "active";
  const identityMatches =
    event.identity.producerKind === expected.producerKind &&
    event.identity.producerIdentity === expected.producerIdentity &&
    event.identity.repository === expected.repository &&
    event.identity.branch === expected.branch &&
    event.identity.commit === expected.commit;
  const evidenceMatches =
    event.observedReviewState === expected.reviewState &&
    event.observedUnknownReason === expected.unknownReason &&
    event.observedPullRequest === expected.pullRequest;
  const newEventFollowsExpected =
    event.eventId > expected.lastEventId && event.previousEventId === expected.lastEventId;
  const unchangedEvidenceAlreadyMatches =
    event.eventId === expected.lastEventId &&
    expected.disposition === operation.disposition &&
    expected.visibility === targetVisibility;

  return (
    item.disposition === operation.disposition &&
    item.visibility === targetVisibility &&
    event.disposition === operation.disposition &&
    event.visibility === targetVisibility &&
    identityMatches &&
    evidenceMatches &&
    (newEventFollowsExpected || unchangedEvidenceAlreadyMatches)
  );
}

function dispositionSuccessMessage(result: FruitDispositionResult): string {
  if (result.event.disposition === "archive") {
    return result.changed
      ? "Fruit archived (visibility: " +
          result.event.visibility +
          "; Git review state remains " +
          result.item.reviewState +
          ")."
      : "Fruit already archived with identical evidence (event " +
          result.event.eventId +
          "; Git review state remains " +
          result.item.reviewState +
          ").";
  }
  return result.changed
    ? "Fruit marked keep (visibility: " +
        result.event.visibility +
        "; Git review state remains " +
        result.item.reviewState +
        ")."
    : "Fruit already marked keep with identical evidence (event " +
        result.event.eventId +
        "; Git review state remains " +
        result.item.reviewState +
        ").";
}

function definiteDispositionRejection(error: unknown): boolean {
  return (
    error instanceof StemApiError &&
    error.status >= 400 &&
    error.status < 500 &&
    error.status !== 408
  );
}

let socket: StemSocket | null = null;
let liveBuffer: StemEvent[] | null = null; // non-null while hydrating
let sessionRefreshTimer: number | null = null;
let pendingSessionRefreshIds = new Set<string>();
let runRefreshTimers = new Map<string, number>();
let activeRunRequests = 0;
let runRequestQueue: Array<() => void> = [];
let drilldownRequestId = 0;
let watchAbort: AbortController | null = null;
let watchPhytomerId: string | null = null;
let watchInFlight = false;
let fruitRequestId = 0;
let lifecycleRequestId = 0;
let workspaceInspectRequestId = 0;
let pendingLoopStarted = false;
let pendingTimer: number | null = null;
let pendingInFlight: Promise<boolean> | null = null;

const IDLE_DISPATCH: SeedDispatchState = { phase: "idle" };
const IDLE_CONTINUATION: ContinuationState = { phase: "idle" };

// One unresolved Seed write. Retry metadata only: the Stem still owns lifecycle.
const UNRESOLVED_SEED_RETRY_KEY = "opentendril.unresolvedSeedRetry";

const UNCERTAIN_TRANSPORT_MESSAGE =
  "The dispatch outcome is uncertain. The Stem may have accepted this Seed. Retry uses this same request.";

const UNCERTAIN_RESPONSE_MESSAGE =
  "The dispatch outcome is uncertain. The Stem response did not include a Seed handle and Phytomer.";

interface UnresolvedSeedRetry {
  request: SeedGrowRequest;
  message: string;
}

function isNonEmptyString(value: unknown): value is string {
  return typeof value === "string" && value.trim() !== "";
}

function isOptionalCount(value: unknown): boolean {
  return (
    value === undefined ||
    (typeof value === "number" && Number.isSafeInteger(value) && value >= 0)
  );
}

function isSeedGrowRequest(value: unknown): value is SeedGrowRequest {
  if (!value || typeof value !== "object") return false;
  const request = value as SeedGrowRequest;
  const rawRequest = value as Record<string, unknown>;
  if (!isNonEmptyString(request.substrate) || !isNonEmptyString(request.goal)) return false;
  if (!isNonEmptyString(request.idempotencyKey)) return false;
  if (request.origin !== "rest" || request.detached !== true) return false;
  if (
    Object.prototype.hasOwnProperty.call(rawRequest, "verify") &&
    (!Array.isArray(rawRequest.verify) ||
      rawRequest.verify.length === 0 ||
      !rawRequest.verify.every((token) => typeof token === "string"))
  ) {
    return false;
  }
  return isOptionalCount(request.maxIterations) && isOptionalCount(request.timeoutSeconds);
}

function isFruitDispositionExpected(value: unknown): value is FruitDispositionExpected {
  if (!value || typeof value !== "object") return false;
  const expected = value as FruitDispositionExpected;
  return (
    isNonEmptyString(expected.producerKind) &&
    isNonEmptyString(expected.producerIdentity) &&
    isNonEmptyString(expected.repository) &&
    isNonEmptyString(expected.branch) &&
    isNonEmptyString(expected.commit) &&
    ["outstanding", "merged", "closed-unmerged", "unknown"].includes(expected.reviewState) &&
    (expected.unknownReason === undefined || typeof expected.unknownReason === "string") &&
    (expected.pullRequest === undefined ||
      (typeof expected.pullRequest === "number" && Number.isSafeInteger(expected.pullRequest))) &&
    ["unreviewed", "keep", "archive"].includes(expected.disposition) &&
    ["active", "archived"].includes(expected.visibility) &&
    Number.isSafeInteger(expected.lastEventId) &&
    expected.lastEventId >= 0
  );
}

function isUnresolvedFruitDisposition(value: unknown): value is FruitDispositionOperation {
  if (!value || typeof value !== "object") return false;
  const operation = value as FruitDispositionOperation;
  return (
    (operation.phase === "pending" || operation.phase === "indeterminate") &&
    isNonEmptyString(operation.fruitId) &&
    (operation.disposition === "keep" || operation.disposition === "archive") &&
    isFruitDispositionExpected(operation.expected) &&
    typeof operation.message === "string" &&
    (operation.persistedStateConfirmed === undefined ||
      typeof operation.persistedStateConfirmed === "boolean") &&
    (operation.persistedEventId === undefined ||
      (Number.isSafeInteger(operation.persistedEventId) && operation.persistedEventId > 0))
  );
}

function readUnresolvedFruitDisposition(): FruitDispositionOperation | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.sessionStorage.getItem(UNRESOLVED_FRUIT_DISPOSITION_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as unknown;
    if (!isUnresolvedFruitDisposition(parsed)) return null;
    const persistedStateConfirmed = parsed.persistedStateConfirmed === true;
    return {
      ...parsed,
      phase: "indeterminate",
      message: persistedStateConfirmed && parsed.persistedEventId
        ? persistedDispositionMessage(parsed.disposition, parsed.persistedEventId)
        : "A Fruit disposition request was unresolved when this page reloaded. Reconcile its persisted state before retrying; request attribution cannot be inferred from an unchanged inventory.",
    };
  } catch {
    return null;
  }
}

function persistUnresolvedFruitDisposition(operation: FruitDispositionOperation): boolean {
  try {
    if (typeof window === "undefined") return false;
    window.sessionStorage.setItem(UNRESOLVED_FRUIT_DISPOSITION_KEY, JSON.stringify(operation));
    return true;
  } catch {
    return false;
  }
}

function clearUnresolvedFruitDisposition() {
  try {
    if (typeof window === "undefined") return;
    window.sessionStorage.removeItem(UNRESOLVED_FRUIT_DISPOSITION_KEY);
  } catch {
    // A stale marker after a definite outcome is conservative: reload stays blocked.
  }
}

function persistedDispositionMessage(disposition: "keep" | "archive", eventId: number): string {
  const label = disposition === "archive" ? "Archive" : "Keep";
  return (
    `Persisted ${label} state is confirmed at event ${eventId}. HistoryDB has no request correlation key, ` +
    "so this event does not establish whether the original request committed. The action remains blocked."
  );
}

function readUnresolvedSeedRetry(): UnresolvedSeedRetry | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.sessionStorage.getItem(UNRESOLVED_SEED_RETRY_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { request?: unknown; message?: unknown };
    if (!isSeedGrowRequest(parsed.request)) return null;
    const message =
      typeof parsed.message === "string" && parsed.message.trim()
        ? parsed.message
        : UNCERTAIN_TRANSPORT_MESSAGE;
    return { request: parsed.request, message };
  } catch {
    return null;
  }
}

function persistUnresolvedSeedRetry(request: SeedGrowRequest, message: string) {
  try {
    if (typeof window === "undefined") return;
    const envelope: UnresolvedSeedRetry = { request, message };
    window.sessionStorage.setItem(UNRESOLVED_SEED_RETRY_KEY, JSON.stringify(envelope));
  } catch {
    // The in-memory request still blocks a new Seed on this page.
  }
}

function clearUnresolvedSeedRetry() {
  try {
    if (typeof window === "undefined") return;
    window.sessionStorage.removeItem(UNRESOLVED_SEED_RETRY_KEY);
  } catch {
    // The authoritative outcome is still recorded in memory.
  }
}

function ambiguousFromStorage(): SeedDispatchState | null {
  const unresolved = readUnresolvedSeedRetry();
  if (!unresolved) return null;
  return {
    phase: "ambiguous",
    request: unresolved.request,
    message: unresolved.message,
  };
}

function emptyFruitCounts(): FruitInventory["counts"] {
  return {
    outstanding: 0,
    unknown: 0,
    closedUnmerged: 0,
    merged: 0,
    total: 0,
  };
}

function recentSessions(sessions: Session[]): Session[] {
  return [...sessions]
    .sort((a, b) => {
      const aTime = Date.parse(a.lastActiveAt);
      const bTime = Date.parse(b.lastActiveAt);
      const safeATime = Number.isFinite(aTime) ? aTime : Number.NEGATIVE_INFINITY;
      const safeBTime = Number.isFinite(bTime) ? bTime : Number.NEGATIVE_INFINITY;
      if (safeATime !== safeBTime) return safeBTime - safeATime;
      return a.sessionId.localeCompare(b.sessionId);
    })
    .slice(0, RECENT_SESSION_LIMIT);
}

function withRunRequestLimit<T>(request: () => Promise<T>): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const start = () => {
      activeRunRequests += 1;
      void (async () => {
        try {
          resolve(await request());
        } catch (error) {
          reject(error);
        } finally {
          activeRunRequests -= 1;
          runRequestQueue.shift()?.();
        }
      })();
    };

    if (activeRunRequests < MAX_BACKGROUND_RUN_REQUESTS) start();
    else runRequestQueue.push(start);
  });
}

function correlatedEvents(run: SproutRun, events: EventRecord[]): EventRecord[] {
  return events.filter(
    (event) =>
      (run.stepId && event.source === run.stepId) ||
      (run.stepId && event.data?.["stepId"] === run.stepId),
  );
}

function mergeEventRecords(
  persisted: EventRecord[],
  current: EventRecord[],
): EventRecord[] {
  const byId = new Map<number, EventRecord>();
  for (const event of persisted) byId.set(event.id, event);
  for (const event of current) byId.set(event.id, event);
  return [...byId.values()].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

function isSproutLifecycleEvent(type: string): boolean {
  return (
    type === "sprout-emerged" ||
    type === "sprout-matured" ||
    type === "sprout-withered"
  );
}

export const useStem = create<StemStore>()((set, get) => {
  const seedReviewWatches = new Map<string, { controller: AbortController; timeoutId: number }>();
  const seedCollections = new Map<string, Promise<SeedRun | null>>();

  function cancelSeedReviewWatch(phytomerId: string) {
    const pending = seedReviewWatches.get(phytomerId);
    if (!pending) return;
    window.clearTimeout(pending.timeoutId);
    pending.controller.abort();
    seedReviewWatches.delete(phytomerId);
    set((state) => ({
      seedReviewStatusByPhytomer: {
        ...state.seedReviewStatusByPhytomer,
        [phytomerId]: { phase: "idle" },
      },
    }));
  }

  function cancelSeedReviewWatches() {
    for (const phytomerId of seedReviewWatches.keys()) cancelSeedReviewWatch(phytomerId);
  }

  function foldEvent(event: StemEvent) {
    set((state) => {
      const next: Partial<StemStore> = {
        garden: applyGardenEvent(state.garden, event),
      };
      if (tickerWorthy(event)) {
        next.ticker = [...state.ticker.slice(-(TICKER_LIMIT - 1)), event];
      }
      if (event.sessionId && state.eventsBySession[event.sessionId]) {
        next.eventsBySession = {
          ...state.eventsBySession,
          [event.sessionId]: [
            ...state.eventsBySession[event.sessionId],
            {
              id: Date.now() + Math.random(),
              sessionId: event.sessionId,
              type: event.type,
              source: event.source,
              data: event.data,
              createdAt: event.timestamp ?? new Date().toISOString(),
            },
          ],
        };
      }
      return next;
    });

    if (!event.sessionId) return;

    const knownSession = get().sessions.some(
      (session) => session.sessionId === event.sessionId,
    );
    if (!knownSession) {
      scheduleSessionRefresh(event.sessionId);
    } else if (isSproutLifecycleEvent(event.type)) {
      scheduleRunRefresh(event.sessionId);
    }
  }

  function scheduleSessionRefresh(sessionId: string) {
    pendingSessionRefreshIds.add(sessionId);
    if (sessionRefreshTimer !== null) return;
    sessionRefreshTimer = window.setTimeout(async () => {
      sessionRefreshTimer = null;
      const refreshIds = [...pendingSessionRefreshIds];
      pendingSessionRefreshIds.clear();
      try {
        const { sessions } = await stemApi.listSessions(currentConnection());
        set({ sessions });
        await Promise.all(refreshIds.map((id) => hydrateSessionRuns(id)));
      } catch {
        // transient; the next event will retry
      }
    }, SESSION_REFRESH_DEBOUNCE_MS);
  }

  function scheduleRunRefresh(sessionId: string) {
    const pending = runRefreshTimers.get(sessionId);
    if (pending !== undefined) window.clearTimeout(pending);
    const timer = window.setTimeout(() => {
      runRefreshTimers.delete(sessionId);
      void hydrateSessionRuns(sessionId);
    }, RUN_REFRESH_DEBOUNCE_MS);
    runRefreshTimers.set(sessionId, timer);
  }

  function onLiveEvent(event: StemEvent) {
    if (liveBuffer) {
      liveBuffer.push(event);
      return;
    }
    foldEvent(event);
  }

  async function fetchSessionRuns(sessionId: string): Promise<SproutRun[]> {
    const response = await withRunRequestLimit(() =>
      stemApi.sproutRuns(currentConnection(), sessionId),
    );
    return (response.sproutRuns ?? []).map((run) => ({
      ...run,
      sessionId: run.sessionId ?? sessionId,
    }));
  }

  async function hydrateSessionRuns(sessionId: string): Promise<void> {
    try {
      const runs = await fetchSessionRuns(sessionId);
      set((state) => ({
        runsBySession: { ...state.runsBySession, [sessionId]: runs },
      }));
    } catch {
      // A later refresh or session selection can retry this observation read.
    }
  }

  async function hydrateRecentRuns(sessions: Session[]): Promise<void> {
    await Promise.all(sessions.map((session) => hydrateSessionRuns(session.sessionId)));
  }

  async function hydrateSessionData(
    sessionId: string,
    includeRuns = true,
  ): Promise<EventRecord[]> {
    const conn = currentConnection();
    set((state) => ({
      eventsStatusBySession: {
        ...state.eventsStatusBySession,
        [sessionId]: "loading",
      },
    }));
    const [messages, runs, events] = await Promise.all([
      stemApi.messages(conn, sessionId).catch(() => ({ messages: [] as ChatMessage[] })),
      includeRuns
        ? fetchSessionRuns(sessionId).catch(() => null)
        : Promise.resolve(null),
      stemApi.events(conn, sessionId).catch(() => null),
    ]);
    const persistedEvents = events?.events ?? [];
    set((state) => {
      const next: Partial<StemStore> = {
        messagesBySession: {
          ...state.messagesBySession,
          [sessionId]: messages.messages ?? [],
        },
        eventsStatusBySession: {
          ...state.eventsStatusBySession,
          [sessionId]: events ? "ready" : "error",
        },
      };
      if (runs) {
        next.runsBySession = { ...state.runsBySession, [sessionId]: runs };
      }
      if (events) {
        next.eventsBySession = {
          ...state.eventsBySession,
          [sessionId]: mergeEventRecords(
            persistedEvents,
            state.eventsBySession[sessionId] ?? [],
          ),
        };
      }
      return next;
    });
    return persistedEvents;
  }

  async function hydrateSeedReviewEvents(phytomerId: string) {
    const current = get().eventsStatusBySession[phytomerId];
    if (current === "ready" || current === "loading") return;
    set((state) => ({
      eventsStatusBySession: {
        ...state.eventsStatusBySession,
        [phytomerId]: "loading",
      },
    }));
    try {
      const response = await stemApi.events(currentConnection(), phytomerId);
      const persistedEvents = response.events ?? [];
      set((state) => ({
        eventsBySession: {
          ...state.eventsBySession,
          [phytomerId]: mergeEventRecords(persistedEvents, state.eventsBySession[phytomerId] ?? []),
        },
        eventsStatusBySession: {
          ...state.eventsStatusBySession,
          [phytomerId]: "ready",
        },
      }));
    } catch {
      set((state) => ({
        eventsStatusBySession: {
          ...state.eventsStatusBySession,
          [phytomerId]: "error",
        },
      }));
    }
  }

  function stillWatching(phytomerId: string, controller: AbortController): boolean {
    return watchPhytomerId === phytomerId && watchAbort === controller;
  }

  function stopWatch() {
    watchAbort?.abort();
    watchAbort = null;
    watchPhytomerId = null;
    watchInFlight = false;
  }

  async function collectSeedIntoStore(handle: string, phytomerId: string): Promise<SeedRun | null> {
    const inFlight = seedCollections.get(handle);
    if (inFlight) return inFlight;
    const collection = (async (): Promise<SeedRun | null> => {
      try {
        const run = await stemApi.collectSeed(currentConnection(), handle);
        const id = run.phytomerId || phytomerId;
        set((state) => {
          const errors = { ...state.seedCollectErrorByPhytomer };
          delete errors[phytomerId];
          delete errors[id];
          return {
            seedRunByPhytomer: { ...state.seedRunByPhytomer, [id]: run },
            seedCollectErrorByPhytomer: errors,
          };
        });
        if (seedStatusIsTerminal(run.status)) void loadFruitInventory();
        return run;
      } catch (err) {
        const message =
          err instanceof StemApiError ? `${err.status}: ${err.message}` : String(err);
        set((state) => ({
          seedCollectErrorByPhytomer: {
            ...state.seedCollectErrorByPhytomer,
            [phytomerId]: message,
          },
        }));
        return null;
      }
    })();
    seedCollections.set(handle, collection);
    try {
      return await collection;
    } finally {
      if (seedCollections.get(handle) === collection) seedCollections.delete(handle);
    }
  }

  async function loadLifecycleInventory() {
    const requestId = ++lifecycleRequestId;
    set({ lifecycleStatus: "loading", lifecycleError: null });
    try {
      const inventory = normalizedLifecycleInventory(
        await stemApi.lifecycleInventory(currentConnection()),
      );
      if (requestId !== lifecycleRequestId) return;
      set((state) => {
        const operation = state.fruitDispositionOperation;
        const stateConfirmed =
          operation?.phase === "indeterminate" &&
          dispositionEvidenceMatches(inventory, operation);
        const observedItem = stateConfirmed
          ? inventory.fruit?.find((item) => item.fruitId === operation.fruitId)
          : undefined;
        return {
          lifecycleInventory: inventory,
          lifecycleStatus: "ready",
          lifecycleError: null,
          lifecycleObservedAt: new Date().toISOString(),
          ...(stateConfirmed && operation && observedItem?.dispositionEvent
            ? {
                fruitDispositionOperation: {
                  ...operation,
                  phase: "indeterminate" as const,
                  persistedStateConfirmed: true,
                  persistedEventId: observedItem.dispositionEvent.eventId,
                  message: persistedDispositionMessage(
                    operation.disposition,
                    observedItem.dispositionEvent.eventId,
                  ),
                },
                fruitInventory: applyFruitItemToInventory(state.fruitInventory, observedItem),
              }
            : {}),
        };
      });
      const operation = get().fruitDispositionOperation;
      if (operation?.phase === "indeterminate") persistUnresolvedFruitDisposition(operation);
    } catch (err) {
      if (requestId !== lifecycleRequestId) return;
      set({
        lifecycleStatus: "error",
        lifecycleError: workspaceErrorMessage(err),
      });
    }
  }
  function workspaceErrorMessage(err: unknown): string {
    return err instanceof StemApiError
      ? `${err.status}: ${err.message}`
      : err instanceof Error
        ? err.message
        : String(err);
  }

  function summarizeRunWorkspaceResult(action: string, result: RunWorkspaceResult): string {
    const worktree = result.workspaceRemoved ? "worktree removed" : "worktree retained";
    const branch = result.branchDeleted
      ? "empty branch removed"
      : result.branchPreserved
        ? "branch preserved"
        : "branch unchanged";
    const reason = result.branchReason || result.report.reason;
    return `${action}: ${worktree}; ${branch}${reason ? `. ${reason}` : ""}`;
  }

  function summarizeDelegatedResult(result: DelegatedWorkspaceAbandonResult): string {
    const worktree = result.worktreeRemoved ? "worktree removed" : "worktree retained";
    const branch = result.branchDeleted
      ? "local branch removed"
      : result.branchPreserved
        ? "branch preserved"
        : "branch unchanged";
    return `Delete: ${worktree}; ${branch}${result.branchReason ? `. ${result.branchReason}` : ""}`;
  }

  async function inspectRunWorkspace(allocationRunId: string) {
    const target: WorkspaceTarget = { kind: "run-workspace", allocationRunId };
    const requestId = ++workspaceInspectRequestId;
    set({
      workspaceInspection: null,
      workspaceInspectionObservedAt: null,
      workspaceInspecting: true,
      workspaceOperationTarget: target,
      workspaceNotice: null,
    });
    try {
      const report = await stemApi.inspectRunWorkspace(currentConnection(), allocationRunId);
      if (requestId !== workspaceInspectRequestId) return;
      if (report.allocationRunId && report.allocationRunId !== allocationRunId) {
        throw new Error("The Stem returned evidence for a different execution workspace.");
      }
      set({
        workspaceInspection: { kind: "run-workspace", allocationRunId, report },
        workspaceInspectionObservedAt: new Date().toISOString(),
        workspaceInspecting: false,
        workspaceOperationTarget: null,
      });
    } catch (err) {
      if (requestId !== workspaceInspectRequestId) return;
      set({
        workspaceInspection: null,
        workspaceInspectionObservedAt: null,
        workspaceInspecting: false,
        workspaceOperationTarget: null,
        workspaceNotice: {
          kind: "error",
          message: `Evidence could not be read for this Plot: ${workspaceErrorMessage(err)}`,
          target,
        },
      });
    }
  }

  async function reconcileRunWorkspace(allocationRunId: string) {
    if (get().workspaceActionBusy) return;
    const target: WorkspaceTarget = { kind: "run-workspace", allocationRunId };
    const requestId = ++workspaceInspectRequestId;
    set({ workspaceActionBusy: true, workspaceOperationTarget: target, workspaceNotice: null });
    try {
      const result = await stemApi.reconcileRunWorkspace(currentConnection(), allocationRunId);
      set({
        workspaceActionBusy: false,
        ...(requestId === workspaceInspectRequestId
          ? {
              workspaceOperationTarget: null,
              workspaceInspection: result.workspaceRemoved
                ? null
                : { kind: "run-workspace" as const, allocationRunId, report: result.report },
              workspaceInspectionObservedAt: result.workspaceRemoved ? null : new Date().toISOString(),
            }
          : {}),
        workspaceNotice: {
          kind: result.workspaceRemoved ? "success" : "error",
          message: summarizeRunWorkspaceResult("Reconcile", result),
          target,
        },
      });
    } catch (err) {
      set({
        workspaceActionBusy: false,
        ...(requestId === workspaceInspectRequestId ? { workspaceOperationTarget: null } : {}),
        workspaceNotice: {
          kind: "error",
          message: `Reconciliation could not be completed: ${workspaceErrorMessage(err)}`,
          target,
        },
      });
    } finally {
      await loadLifecycleInventory();
    }
  }

  async function abandonRunWorkspace(
    allocationRunId: string,
    expected: LifecycleRunWorkspace,
  ) {
    if (get().workspaceActionBusy) return;
    const target: WorkspaceTarget = { kind: "run-workspace", allocationRunId };
    set({ workspaceActionBusy: true, workspaceOperationTarget: target, workspaceNotice: null });
    try {
      const result = await stemApi.abandonRunWorkspace(
        currentConnection(),
        allocationRunId,
        expected,
      );
      set({
        workspaceActionBusy: false,
        workspaceOperationTarget: null,
        workspaceInspection: null,
        workspaceInspectionObservedAt: null,
        workspaceNotice: {
          kind: "success",
          message: summarizeRunWorkspaceResult("Delete", result),
          target,
        },
      });
    } catch (err) {
      set({
        workspaceActionBusy: false,
        workspaceOperationTarget: null,
        workspaceNotice: {
          kind: "error",
          message: `Delete could not be completed: ${workspaceErrorMessage(err)}`,
          target,
        },
      });
    } finally {
      await loadLifecycleInventory();
    }
  }

  async function inspectDelegatedWorkspace(pollen: string, substrate: string) {
    const target: WorkspaceTarget = { kind: "delegated-workspace", pollen, substrate };
    const requestId = ++workspaceInspectRequestId;
    set({
      workspaceInspection: null,
      workspaceInspectionObservedAt: null,
      workspaceInspecting: true,
      workspaceOperationTarget: target,
      workspaceNotice: null,
    });
    try {
      const report = await stemApi.inspectDelegatedWorkspace(
        currentConnection(),
        pollen,
        substrate,
      );
      if (requestId !== workspaceInspectRequestId) return;
      if (report.pollen !== pollen || report.substrate !== substrate) {
        throw new Error("The Stem returned evidence for a different delegated workspace.");
      }
      set({
        workspaceInspection: { kind: "delegated-workspace", pollen, substrate, report },
        workspaceInspectionObservedAt: new Date().toISOString(),
        workspaceInspecting: false,
        workspaceOperationTarget: null,
      });
    } catch (err) {
      if (requestId !== workspaceInspectRequestId) return;
      set({
        workspaceInspection: null,
        workspaceInspectionObservedAt: null,
        workspaceInspecting: false,
        workspaceOperationTarget: null,
        workspaceNotice: {
          kind: "error",
          message: `Evidence could not be read for this Plot: ${workspaceErrorMessage(err)}`,
          target,
        },
      });
    }
  }

  async function abandonDelegatedWorkspace(
    pollen: string,
    substrate: string,
    expected: LifecycleDelegatedWorkspace,
  ) {
    if (get().workspaceActionBusy) return;
    const target: WorkspaceTarget = { kind: "delegated-workspace", pollen, substrate };
    set({ workspaceActionBusy: true, workspaceOperationTarget: target, workspaceNotice: null });
    try {
      const result = await stemApi.abandonDelegatedWorkspace(
        currentConnection(),
        pollen,
        substrate,
        expected,
      );
      set({
        workspaceActionBusy: false,
        workspaceOperationTarget: null,
        workspaceInspection: null,
        workspaceInspectionObservedAt: null,
        workspaceNotice: {
          kind: "success",
          message: summarizeDelegatedResult(result),
          target,
        },
      });
    } catch (err) {
      set({
        workspaceActionBusy: false,
        workspaceOperationTarget: null,
        workspaceNotice: {
          kind: "error",
          message: `Delete could not be completed: ${workspaceErrorMessage(err)}`,
          target,
        },
      });
    } finally {
      await loadLifecycleInventory();
    }
  }

  function clearWorkspaceInspection() {
    workspaceInspectRequestId += 1;
    set({
      workspaceInspection: null,
      workspaceInspectionObservedAt: null,
      workspaceInspecting: false,
      workspaceOperationTarget: null,
    });
  }

  async function recordFruitDisposition(
    fruitId: string,
    input: FruitDispositionInput,
  ): Promise<boolean> {
    const currentOperation = get().fruitDispositionOperation;
    if (currentOperation?.phase === "pending" || currentOperation?.phase === "indeterminate") {
      return false;
    }

    const operation: FruitDispositionOperation = {
      phase: "pending",
      fruitId,
      disposition: input.disposition,
      expected: input.expected,
      message:
        "Recording " +
        (input.disposition === "archive" ? "Archive" : "Keep") +
        " disposition...",
    };
    if (!persistUnresolvedFruitDisposition(operation)) {
      set({
        fruitDispositionOperation: {
          ...operation,
          phase: "rejected",
          message: "Fruit disposition was not sent because its reload guard could not be saved in this browser tab.",
        },
        fruitDispositionReconciling: false,
      });
      return false;
    }
    set({ fruitDispositionOperation: operation, fruitDispositionReconciling: false });

    try {
      const result = await stemApi.recordFruitDisposition(
        currentConnection(),
        fruitId,
        input,
      );
      const item = itemFromDispositionResult(result);
      lifecycleRequestId += 1;
      fruitRequestId += 1;
      set((state) => ({
        lifecycleInventory: applyFruitItemToLifecycle(state.lifecycleInventory, item),
        lifecycleStatus: state.lifecycleInventory ? "ready" : state.lifecycleStatus,
        lifecycleError: state.lifecycleInventory ? null : state.lifecycleError,
        fruitInventory: applyFruitItemToInventory(state.fruitInventory, item),
        fruitDispositionOperation: {
          ...operation,
          phase: "successful",
          message: dispositionSuccessMessage(result),
        },
      }));
      clearUnresolvedFruitDisposition();
      return true;
    } catch (err) {
      const detail = workspaceErrorMessage(err);
      const rejected = definiteDispositionRejection(err);
      const nextOperation: FruitDispositionOperation = {
        ...operation,
        phase: rejected ? "rejected" : "indeterminate",
        message: rejected
          ? "Fruit disposition rejected: " + detail
          : "Fruit disposition outcome is indeterminate. The Stem may have persisted this request. Reconcile against fresh lifecycle evidence before retrying. " +
            detail,
      };
      set({ fruitDispositionOperation: nextOperation });
      if (rejected) clearUnresolvedFruitDisposition();
      else persistUnresolvedFruitDisposition(nextOperation);
      return false;
    }
  }

  async function reconcileFruitDisposition(): Promise<boolean> {
    const operation = get().fruitDispositionOperation;
    if (operation?.phase !== "indeterminate" || get().fruitDispositionReconciling) {
      return false;
    }

    const requestId = ++lifecycleRequestId;
    set({ fruitDispositionReconciling: true, lifecycleStatus: "loading", lifecycleError: null });
    try {
      const inventory = normalizedLifecycleInventory(
        await stemApi.lifecycleInventory(currentConnection()),
      );
      if (requestId !== lifecycleRequestId) return false;
      let stateConfirmed = false;
      set((state) => {
        const current = state.fruitDispositionOperation;
        stateConfirmed =
          current?.phase === "indeterminate" &&
          dispositionEvidenceMatches(inventory, current);
        const observedItem = current
          ? inventory.fruit?.find((item) => item.fruitId === current.fruitId)
          : undefined;
        const evidenceEvent = observedItem?.dispositionEvent;
        return {
          lifecycleInventory: inventory,
          lifecycleStatus: "ready",
          lifecycleError: null,
          fruitInventory: observedItem
            ? applyFruitItemToInventory(state.fruitInventory, observedItem)
            : state.fruitInventory,
          ...(stateConfirmed && current && evidenceEvent
            ? {
                fruitDispositionOperation: {
                  ...current,
                  phase: "indeterminate" as const,
                  persistedStateConfirmed: true,
                  persistedEventId: evidenceEvent.eventId,
                  message: persistedDispositionMessage(current.disposition, evidenceEvent.eventId),
                },
              }
            : !stateConfirmed && current?.phase === "indeterminate"
              ? {
                  fruitDispositionOperation: {
                    ...current,
                    persistedStateConfirmed: false,
                    persistedEventId: undefined,
                    message:
                      "A fresh lifecycle observation did not confirm the requested persisted state. The submitted request may still commit, so this Fruit action remains blocked. Reconcile again after the request settles.",
                  },
                }
              : {}),
        };
      });
      const currentOperation = get().fruitDispositionOperation;
      if (currentOperation?.phase === "indeterminate") {
        persistUnresolvedFruitDisposition(currentOperation);
      }
      return stateConfirmed;
    } catch (err) {
      const detail = workspaceErrorMessage(err);
      if (requestId === lifecycleRequestId) {
        set((state) => ({
          lifecycleStatus: "error",
          lifecycleError: detail,
          ...(state.fruitDispositionOperation?.phase === "indeterminate"
            ? {
                fruitDispositionOperation: {
                  ...state.fruitDispositionOperation,
                  message:
                    "Disposition outcome remains indeterminate. Reconciliation failed: " +
                    detail +
                    " The action remains blocked; do not retry.",
                },
              }
            : {}),
        }));
        const currentOperation = get().fruitDispositionOperation;
        if (currentOperation?.phase === "indeterminate") {
          persistUnresolvedFruitDisposition(currentOperation);
        }
      }
      return false;
    } finally {
      set({ fruitDispositionReconciling: false });
    }
  }
  async function loadFruitInventory() {
    const requestId = ++fruitRequestId;
    set({ fruitStatus: "loading", fruitError: null });
    try {
      const inventory = await stemApi.fruitInventory(currentConnection());
      if (requestId !== fruitRequestId) return;
      set({
        fruitInventory: {
          items: inventory.items ?? [],
          counts: inventory.counts ?? emptyFruitCounts(),
        },
        fruitStatus: "ready",
        fruitError: null,
      });
    } catch (err) {
      if (requestId !== fruitRequestId) return;
      set({
        fruitStatus: "error",
        fruitError:
          err instanceof StemApiError ? `${err.status}: ${err.message}` : String(err),
      });
    }
  }

  function applyObservation(phytomerId: string, observation: PhytomerObservation) {
    set((state) => ({
      observationByPhytomer: {
        ...state.observationByPhytomer,
        [phytomerId]: observation,
      },
      watchByPhytomer: {
        ...state.watchByPhytomer,
        [phytomerId]: {
          phase: seedStatusIsTerminal(observation.status) ? "terminal" : "open",
        },
      },
    }));
    if (observation.handle) void collectSeedIntoStore(observation.handle, phytomerId);
    if (seedStatusIsTerminal(observation.status)) void loadFruitInventory();
  }

  async function runWatch(phytomerId: string, controller: AbortController) {
    watchInFlight = true;
    let terminal = false;
    try {
      await stemApi.watchPhytomer(
        currentConnection(),
        phytomerId,
        controller.signal,
        (observation) => {
          if (!stillWatching(phytomerId, controller)) return;
          applyObservation(phytomerId, observation);
          if (seedStatusIsTerminal(observation.status)) {
            terminal = true;
            controller.abort();
          }
        },
      );
      if (!stillWatching(phytomerId, controller) || controller.signal.aborted) return;
      if (terminal || seedStatusIsTerminal(get().observationByPhytomer[phytomerId]?.status)) {
        set((state) => ({
          watchByPhytomer: {
            ...state.watchByPhytomer,
            [phytomerId]: { phase: "terminal" },
          },
        }));
      }
    } catch (err) {
      if (!stillWatching(phytomerId, controller) || controller.signal.aborted || isAbortError(err)) {
        return;
      }
      if (err instanceof NotSeedWatchError || (err instanceof StemApiError && err.status === 404)) {
        set((state) => ({
          watchByPhytomer: {
            ...state.watchByPhytomer,
            [phytomerId]: { phase: "not-seed" },
          },
        }));
        return;
      }
      const message = err instanceof StemApiError
        ? `Phytomer watch failed (${err.status}): ${err.message}`
        : err instanceof Error
          ? err.message
          : String(err);
      set((state) => ({
        watchByPhytomer: {
          ...state.watchByPhytomer,
          [phytomerId]: { phase: "error", error: message },
        },
      }));
    } finally {
      if (watchAbort === controller) watchInFlight = false;
    }
  }

  function ensureWatch(phytomerId: string) {
    if (!phytomerId) {
      stopWatch();
      return;
    }
    if (
      watchPhytomerId === phytomerId &&
      watchInFlight &&
      watchAbort &&
      !watchAbort.signal.aborted
    ) {
      return;
    }
    stopWatch();
    const controller = new AbortController();
    watchAbort = controller;
    watchPhytomerId = phytomerId;
    watchInFlight = true;
    set((state) => ({
      watchByPhytomer: {
        ...state.watchByPhytomer,
        [phytomerId]: { phase: "connecting" },
      },
    }));
    void runWatch(phytomerId, controller);
  }

  function seedStatusFor(phytomerId: string): string {
    return (
      get().observationByPhytomer[phytomerId]?.status ||
      get().seedRunByPhytomer[phytomerId]?.status ||
      ""
    );
  }

  function sameAmbiguousRequest(request: SeedGrowRequest): boolean {
    const current = get().seedDispatch;
    return (
      current.phase === "ambiguous" &&
      current.request?.idempotencyKey === request.idempotencyKey
    );
  }

  function dispatchStillOpen(request: SeedGrowRequest): boolean {
    const current = get().seedDispatch;
    return (
      (current.phase === "pending" || current.phase === "ambiguous") &&
      current.request?.idempotencyKey === request.idempotencyKey
    );
  }

  function holdUnresolvedDispatch(request: SeedGrowRequest, message: string) {
    persistUnresolvedSeedRetry(request, message);
    set({ seedDispatch: { phase: "ambiguous", request, message } });
  }

  function acceptedSeedDispatch(
    result: { handle?: string; phytomerId?: string; status?: string } | null | undefined,
  ): result is { handle: string; phytomerId: string; status: string } {
    return Boolean(result?.handle && result.phytomerId && result.status);
  }

  // Refreshes the rail only. Goal and Substrate are not identities, so a newly
  // listed Phytomer is never selected as the outcome of this write.
  async function refreshListedPhytomers(request: SeedGrowRequest) {
    try {
      const listed = await stemApi.listSessions(currentConnection());
      if (!sameAmbiguousRequest(request)) return;
      set({ sessions: listed.sessions ?? [] });
    } catch {
      // The rail can stay stale. The unresolved request stays in place.
    }
  }

  async function dispatchPrepared(request: SeedGrowRequest) {
    persistUnresolvedSeedRetry(request, UNCERTAIN_TRANSPORT_MESSAGE);
    try {
      const result = await stemApi.growSeed(currentConnection(), request);
      if (!dispatchStillOpen(request)) return;
      if (!acceptedSeedDispatch(result)) {
        holdUnresolvedDispatch(request, UNCERTAIN_RESPONSE_MESSAGE);
        await refreshListedPhytomers(request);
        return;
      }
      clearUnresolvedSeedRetry();
      set((state) => ({
        seedDispatch: IDLE_DISPATCH,
        knownSeedHandleByPhytomer: {
          ...state.knownSeedHandleByPhytomer,
          [result.phytomerId]: result.handle,
        },
      }));
      try {
        const listed = await stemApi.listSessions(currentConnection());
        if (get().seedDispatch.phase === "idle") {
          set({ sessions: listed.sessions ?? [] });
        }
      } catch {
        // The dispatch identity is already known. A later hydration can refresh the rail.
      }
      void collectSeedIntoStore(result.handle, result.phytomerId);
      get().selectSession(result.phytomerId);
    } catch (err) {
      if (!dispatchStillOpen(request)) return;
      if (err instanceof StemApiError) {
        clearUnresolvedSeedRetry();
        set({
          seedDispatch: {
            phase: "rejected",
            message: `Seed dispatch rejected (${err.status}): ${err.message}`,
          },
        });
        return;
      }
      holdUnresolvedDispatch(request, UNCERTAIN_TRANSPORT_MESSAGE);
      await refreshListedPhytomers(request);
    }
  }

  async function submitContinuation(intent: string, existingKey: string | null) {
    const phytomerId = get().activeSessionId;
    if (!phytomerId || seedStatusFor(phytomerId) !== "running") return;
    const trimmed = intent.trim();
    if (!trimmed || get().continuation.phase === "pending") return;
    const idempotencyKey = existingKey ?? newIdempotencyKey();
    const request: ContinuationRequest = {
      intent: trimmed,
      idempotencyKey,
      sessionId: phytomerId,
    };
    set({
      continuation: {
        phase: "pending",
        phytomerId,
        intent: trimmed,
        idempotencyKey,
      },
    });
    try {
      await stemApi.continuePhytomer(currentConnection(), phytomerId, request);
      if (get().continuation.idempotencyKey !== idempotencyKey) return;
      set({ continuation: IDLE_CONTINUATION });
    } catch (err) {
      if (isAbortError(err)) return;
      if (get().continuation.idempotencyKey !== idempotencyKey) return;
      if (err instanceof StemApiError) {
        set({
          continuation: {
            phase: "rejected",
            phytomerId,
            message: `Continuation rejected (${err.status}): ${err.message}`,
          },
        });
        return;
      }
      set({
        continuation: {
          phase: "ambiguous",
          phytomerId,
          intent: trimmed,
          idempotencyKey,
          message:
            "The continuation outcome is uncertain. Retry uses this same request.",
        },
      });
    }
  }

  function pendingReadError(err: unknown): string {
    if (err instanceof StemApiError) {
      return `Pending confirmations could not be refreshed (${err.status}).`;
    }
    return "Pending confirmations could not be refreshed.";
  }

  function isPendingConfirmation(value: unknown): value is PendingConfirmation {
    if (!value || typeof value !== "object") return false;
    const item = value as PendingConfirmation;
    return (
      typeof item.id === "string" &&
      typeof item.pollen === "string" &&
      typeof item.operationClass === "string" &&
      typeof item.substrate === "string" &&
      typeof item.impact === "string" &&
      typeof item.createdAt === "string" &&
      typeof item.expiresAt === "string"
    );
  }

  async function readPendingConfirmations(): Promise<boolean> {
    set({ pendingStatus: "loading" });
    try {
      const body = await stemApi.pendingConfirmations(currentConnection());
      if (!Array.isArray(body) || !body.every(isPendingConfirmation)) {
        set({
          pendingStatus: "error",
          pendingError: "Pending confirmations could not be refreshed.",
        });
        return false;
      }
      set({
        pendingConfirmations: body,
        pendingStatus: "ready",
        pendingError: null,
      });
      return true;
    } catch (err) {
      set({
        pendingStatus: "error",
        pendingError: pendingReadError(err),
      });
      return false;
    }
  }

  function beginPendingRead(): Promise<boolean> {
    if (pendingInFlight) return pendingInFlight;
    const run = readPendingConfirmations().finally(() => {
      if (pendingInFlight === run) pendingInFlight = null;
    });
    pendingInFlight = run;
    return run;
  }

  // afterCurrent waits out a read that started earlier, then starts a new one.
  // A poll joins the read already in flight so two list GETs never overlap.
  function refreshPendingConfirmations(options: { afterCurrent: boolean }): Promise<boolean> {
    if (!pendingInFlight) return beginPendingRead();
    if (!options.afterCurrent) return pendingInFlight;
    const current = pendingInFlight;
    return current.then(() => beginPendingRead());
  }

  function schedulePendingObservation(delayMs: number) {
    if (!pendingLoopStarted || pendingTimer !== null) return;
    pendingTimer = window.setTimeout(() => {
      pendingTimer = null;
      void runPendingObservationTick();
    }, delayMs);
  }

  async function runPendingObservationTick() {
    if (!pendingLoopStarted) return;
    await refreshPendingConfirmations({ afterCurrent: false });
    if (!pendingLoopStarted) return;
    schedulePendingObservation(PENDING_CONFIRMATION_REFRESH_MS);
  }

  function startPendingObservation() {
    if (pendingLoopStarted) return;
    pendingLoopStarted = true;
    schedulePendingObservation(PENDING_CONFIRMATION_REFRESH_MS);
  }

  function stopPendingObservation() {
    pendingLoopStarted = false;
    if (pendingTimer !== null) {
      window.clearTimeout(pendingTimer);
      pendingTimer = null;
    }
  }

  type PendingPostFailure =
    | { kind: "missing" }
    | { kind: "expired" }
    | { kind: "closed" }
    | { kind: "rejected"; detail: string }
    | { kind: "uncertain" };

  function classifyPendingPostFailure(err: unknown): PendingPostFailure {
    if (!(err instanceof StemApiError)) return { kind: "uncertain" };
    const text = err.message.toLowerCase();
    if (err.status === 404 || text.includes("not found")) return { kind: "missing" };
    if (err.status === 409 && text.includes("expired")) return { kind: "expired" };
    if (err.status === 409 && text.includes("not open")) return { kind: "closed" };
    if (err.status === 409) return { kind: "closed" };
    return { kind: "rejected", detail: err.message.trim() };
  }

  function pendingActionNoun(kind: PendingActionKind): string {
    return kind === "approve" ? "Approval" : "Denial";
  }

  function pendingNoticeFor(
    kind: PendingActionKind,
    posted: boolean,
    reconciled: boolean,
    failure: PendingPostFailure,
  ): PendingNotice {
    const noun = pendingActionNoun(kind);
    if (posted && reconciled) {
      return { phase: "recorded", message: `${noun} recorded` };
    }
    if (posted) {
      return {
        phase: "unreconciled",
        message: `${noun} response was received, but the pending list could not be reconciled.`,
      };
    }
    if (failure.kind === "missing") {
      return {
        phase: "stale",
        message: `${noun} was not recorded. The Stem has no matching pending confirmation.`,
      };
    }
    if (failure.kind === "expired") {
      return {
        phase: "stale",
        message: `${noun} was not recorded. The pending confirmation has expired.`,
      };
    }
    if (failure.kind === "closed") {
      return {
        phase: "stale",
        message: `${noun} was not recorded. The pending confirmation is no longer open.`,
      };
    }
    if (failure.kind === "uncertain") {
      return {
        phase: "failed",
        message: `${noun} was not recorded. The request did not receive a Stem response, so the outcome is uncertain.`,
      };
    }
    const detail = failure.detail || "The Stem rejected the request.";
    return { phase: "failed", message: `${noun} was not recorded. ${detail}` };
  }

  async function hydrate() {
    set({ hydration: "hydrating", hydrationError: null });
    liveBuffer = [];
    const pendingRefresh = refreshPendingConfirmations({ afterCurrent: true });
    try {
      const conn = currentConnection();
      const [{ sessions }, substrates] = await Promise.all([
        stemApi.listSessions(conn),
        stemApi.substrates(conn).catch(() => ({ substrates: [] as string[] })),
      ]);
      set({ configuredSubstrates: substrates.substrates ?? [] });

      const stored = window.localStorage.getItem(ACTIVE_SESSION_KEY);
      const storedActive =
        stored && sessions.some((session) => session.sessionId === stored) ? stored : null;
      const dispatchPhase = get().seedDispatch.phase;
      const holdOpenDispatch =
        dispatchPhase === "ambiguous" ||
        dispatchPhase === "pending" ||
        ambiguousFromStorage() !== null;
      // An unresolved Seed write is not resolved by whichever Phytomer is first.
      const active = holdOpenDispatch
        ? storedActive
        : storedActive || sessions[0]?.sessionId || null;

      set({ sessions, activeSessionId: active });

      const recent = recentSessions(sessions);
      const recentIds = new Set(recent.map((session) => session.sessionId));
      let persistedEvents: EventRecord[] = [];
      const activeTask = active
        ? hydrateSessionData(active, !recentIds.has(active)).then((events) => {
            persistedEvents = events;
          })
        : Promise.resolve();
      await Promise.all([activeTask, hydrateRecentRuns(recent)]);

      // Re-grow the garden from persisted telemetry, oldest first, then splice
      // in everything the socket buffered while we were reading history.
      let garden = get().garden;
      if (Object.keys(garden.plants).length === 0) {
        garden = persistedEvents.reduce(
          (acc, record) => applyGardenEvent(acc, recordToStemEvent(record)),
          emptyGarden,
        );
      }
      const buffered = liveBuffer ?? [];
      liveBuffer = null;
      set({ garden, hydration: "ready" });
      buffered.forEach(foldEvent);
      if (active) ensureWatch(active);
      else stopWatch();
    } catch (err) {
      liveBuffer = null;
      set({
        hydration: "error",
        hydrationError:
          err instanceof StemApiError
            ? `${err.status}: ${err.message}`
            : String(err),
      });
    }
    await pendingRefresh;
  }

  return {
    wsStatus: "closed",
    hydration: "idle",
    hydrationError: null,
    sessions: [],
    activeSessionId: null,
    messagesBySession: {},
    runsBySession: {},
    eventsBySession: {},
    eventsStatusBySession: {},
    garden: emptyGarden,
    ticker: [],
    drilldown: null,
    seedReviewPhytomerId: null,
    seedReviewStatusByPhytomer: {},
    configuredSubstrates: [],
    dispatchReady: false,
    seedDispatch: ambiguousFromStorage() ?? IDLE_DISPATCH,
    seedRunByPhytomer: {},
    seedCollectErrorByPhytomer: {},
    knownSeedHandleByPhytomer: {},
    observationByPhytomer: {},
    watchByPhytomer: {},
    continuation: IDLE_CONTINUATION,
    fruitInventory: null,
    fruitStatus: "idle",
    fruitError: null,
    lifecycleInventory: null,
    lifecycleStatus: "idle",
    lifecycleError: null,
    lifecycleObservedAt: null,
    workspaceInspection: null,
    workspaceInspectionObservedAt: null,
    workspaceInspecting: false,
    workspaceOperationTarget: null,
    workspaceActionBusy: false,
    workspaceNotice: null,
    fruitDispositionOperation: readUnresolvedFruitDisposition(),
    fruitDispositionReconciling: false,
    pendingConfirmations: [],
    pendingStatus: "idle",
    pendingError: null,
    pendingAction: null,
    pendingNotice: null,

    loadLifecycleInventory,
    inspectRunWorkspace,
    reconcileRunWorkspace,
    abandonRunWorkspace,
    inspectDelegatedWorkspace,
    abandonDelegatedWorkspace,
    recordFruitDisposition,
    reconcileFruitDisposition,
    clearWorkspaceInspection,
    boot: () => {
      const unresolved = get().seedDispatch.phase === "pending" ? null : ambiguousFromStorage();
      const unresolvedFruitDisposition =
        get().fruitDispositionOperation?.phase === "pending"
          ? null
          : readUnresolvedFruitDisposition();
      set({
        dispatchReady: true,
        ...(unresolved ? { seedDispatch: unresolved } : {}),
        ...(unresolvedFruitDisposition
          ? { fruitDispositionOperation: unresolvedFruitDisposition }
          : {}),
      });
      startPendingObservation();
      void loadLifecycleInventory();
      socket?.close();
      socket = new StemSocket(websocketUrl(currentConnection()), {
        onEvent: onLiveEvent,
        onStatus: (status) => {
          const previous = get().wsStatus;
          set({ wsStatus: status });
          // Fresh connection (initial or after a drop): re-hydrate so nothing
          // that happened while we were away is missing, then go live.
          if (status === "open" && previous !== "open") {
            void hydrate();
          }
        },
      });
      socket.connect();
      // If the socket cannot open (Stem down), still try REST once so the
      // operator sees history rather than a blank shell.
      window.setTimeout(() => {
        if (get().hydration === "idle") void hydrate();
      }, 2500);
    },

    shutdown: () => {
      cancelSeedReviewWatches();
      stopPendingObservation();
      stopWatch();
      socket?.close();
      socket = null;
      liveBuffer = null;
      if (sessionRefreshTimer !== null) {
        window.clearTimeout(sessionRefreshTimer);
        sessionRefreshTimer = null;
      }
      pendingSessionRefreshIds.clear();
      for (const timer of runRefreshTimers.values()) window.clearTimeout(timer);
      runRefreshTimers.clear();
    },

    selectSession: (sessionId) => {
      window.localStorage.setItem(ACTIVE_SESSION_KEY, sessionId);
      drilldownRequestId += 1;
      cancelSeedReviewWatches();
      set({ activeSessionId: sessionId, drilldown: null, seedReviewPhytomerId: null });
      void hydrateSessionData(sessionId);
      ensureWatch(sessionId);
    },

    updatePreferences: async (preferences) => {
      const sessionId = get().activeSessionId;
      if (!sessionId) return;
      const session = await stemApi.updatePreferences(
        currentConnection(),
        sessionId,
        preferences,
      );
      set((state) => ({
        sessions: state.sessions.map((existing) =>
          existing.sessionId === sessionId ? session : existing,
        ),
      }));
    },

    startSeed: async (input) => {
      if (!get().dispatchReady) return;
      if (get().seedDispatch.phase === "pending") return;
      const unresolved = ambiguousFromStorage();
      if (unresolved) {
        set({ seedDispatch: unresolved });
        return;
      }
      if (get().seedDispatch.phase === "ambiguous") return;
      const request: SeedGrowRequest = {
        substrate: input.substrate,
        goal: input.goal,
        origin: "rest",
        detached: true,
        idempotencyKey: newIdempotencyKey(),
      };
      if (input.maxIterations !== undefined) request.maxIterations = input.maxIterations;
      if (input.timeoutSeconds !== undefined) request.timeoutSeconds = input.timeoutSeconds;
      set({ seedDispatch: { phase: "pending", request } });
      await dispatchPrepared(request);
    },

    retrySeedDispatch: async () => {
      if (!get().dispatchReady) return;
      const current = get().seedDispatch;
      if (current.phase === "pending") return;
      const stored = ambiguousFromStorage();
      const request = current.phase === "ambiguous" && current.request ? current.request : stored?.request;
      if (!request) return;
      set({ seedDispatch: { phase: "pending", request } });
      await dispatchPrepared(request);
    },

    continueSeed: async (intent) => {
      await submitContinuation(intent, null);
    },

    retryContinuation: async () => {
      const current = get().continuation;
      if (
        current.phase !== "ambiguous" ||
        !current.intent ||
        !current.idempotencyKey ||
        !current.phytomerId
      ) {
        return;
      }
      if (get().activeSessionId !== current.phytomerId) return;
      await submitContinuation(current.intent, current.idempotencyKey);
    },

    openSeedReview: (phytomerId, expectedHandle) => {
      const id = phytomerId.trim();
      if (!id) return;
      const exactHandle = expectedHandle?.trim();
      if (exactHandle) {
        cancelSeedReviewWatches();
        const requestId = ++drilldownRequestId;
        const seedRunByPhytomer = { ...get().seedRunByPhytomer };
        const cached = seedRunByPhytomer[id];
        if (cached?.handle !== exactHandle) delete seedRunByPhytomer[id];
        set({
          drilldown: null,
          seedReviewPhytomerId: id,
          seedRunByPhytomer,
          seedReviewStatusByPhytomer: {
            ...get().seedReviewStatusByPhytomer,
            [id]: cached?.handle === exactHandle ? { phase: "ready" } : { phase: "loading" },
          },
        });
        void hydrateSeedReviewEvents(id);
        if (cached?.handle === exactHandle) return;
        void stemApi.collectSeed(currentConnection(), exactHandle).then((run) => {
          if (requestId !== drilldownRequestId || get().seedReviewPhytomerId !== id) return;
          if (run.handle !== exactHandle || (run.phytomerId && run.phytomerId !== id)) {
            set((state) => ({
              seedReviewStatusByPhytomer: {
                ...state.seedReviewStatusByPhytomer,
                [id]: { phase: "error", message: "The Stem did not provide the exact captured Seed result." },
              },
            }));
            return;
          }
          set((state) => ({
            seedRunByPhytomer: { ...state.seedRunByPhytomer, [id]: run },
            seedCollectErrorByPhytomer: { ...state.seedCollectErrorByPhytomer, [id]: "" },
            seedReviewStatusByPhytomer: {
              ...state.seedReviewStatusByPhytomer,
              [id]: { phase: "ready" },
            },
          }));
          if (seedStatusIsTerminal(run.status)) void loadFruitInventory();
        }).catch((err) => {
          if (requestId !== drilldownRequestId || get().seedReviewPhytomerId !== id) return;
          set((state) => ({
            seedReviewStatusByPhytomer: {
              ...state.seedReviewStatusByPhytomer,
              [id]: {
                phase: "error",
                message: `The exact captured Seed result could not be read: ${workspaceErrorMessage(err)}`,
              },
            },
          }));
        });
        return;
      }
      if (get().seedReviewStatusByPhytomer[id]?.phase === "loading") {
        set({ drilldown: null, seedReviewPhytomerId: id });
        return;
      }
      cancelSeedReviewWatches();
      drilldownRequestId += 1;
      set({ drilldown: null, seedReviewPhytomerId: id });
      void hydrateSeedReviewEvents(id);

      const cached = get().seedRunByPhytomer[id];
      if (cached) {
        set((state) => ({
          seedReviewStatusByPhytomer: {
            ...state.seedReviewStatusByPhytomer,
            [id]: { phase: "ready" },
          },
        }));
        return;
      }

      set((state) => ({
        seedReviewStatusByPhytomer: {
          ...state.seedReviewStatusByPhytomer,
          [id]: { phase: "loading" },
        },
      }));
      const observation = get().observationByPhytomer[id];
      if (observation?.handle) {
        void collectSeedIntoStore(observation.handle, id).then((run) => {
          set((state) => ({
            seedReviewStatusByPhytomer: {
              ...state.seedReviewStatusByPhytomer,
              [id]: run
                ? { phase: "ready" }
                : {
                    phase: "error",
                    message: "The Stem did not provide the captured Seed result.",
                  },
            },
          }));
        });
        return;
      }

      const controller = new AbortController();
      let receivedObservation = false;
      let timeoutId = 0;
      const finish = (status: SeedReviewStatus) => {
        if (!seedReviewWatches.has(id)) return;
        window.clearTimeout(timeoutId);
        seedReviewWatches.delete(id);
        set((state) => ({
          seedReviewStatusByPhytomer: {
            ...state.seedReviewStatusByPhytomer,
            [id]: status,
          },
        }));
      };
      timeoutId = window.setTimeout(() => {
        if (receivedObservation) return;
        controller.abort();
        finish({
          phase: "error",
          message: "The bounded Seed evidence read did not return an observation.",
        });
      }, 10_000);
      seedReviewWatches.set(id, { controller, timeoutId });
      void stemApi
        .watchPhytomer(currentConnection(), id, controller.signal, (observed) => {
          if (receivedObservation) return;
          receivedObservation = true;
          set((state) => ({
            observationByPhytomer: {
              ...state.observationByPhytomer,
              [id]: observed,
            },
          }));
          controller.abort();
          if (!observed.handle) {
            finish({
              phase: "unavailable",
              message: "The Stem did not report a Seed handle for this Phytomer.",
            });
            return;
          }
          void collectSeedIntoStore(observed.handle, id).then((run) => {
            finish(
              run
                ? { phase: "ready" }
                : {
                    phase: "error",
                    message: "The Stem did not provide the captured Seed result.",
                  },
            );
          });
        })
        .then(() => {
          if (!receivedObservation) {
            finish({
              phase: "unavailable",
              message: "No Seed observation was reported for this Phytomer.",
            });
          }
        })
        .catch((err) => {
          if (receivedObservation || isAbortError(err)) return;
          if (
            err instanceof NotSeedWatchError ||
            (err instanceof StemApiError && err.status === 404)
          ) {
            finish({
              phase: "unavailable",
              message: "This Phytomer is not Seed-owned; no Seed review evidence is available.",
            });
            return;
          }
          finish({
            phase: "error",
            message: err instanceof Error ? err.message : String(err),
          });
        });
    },

    openDrilldown: (run) => {
      cancelSeedReviewWatches();
      const requestId = ++drilldownRequestId;
      const sessionId = run.sessionId;
      if (!sessionId) {
        set({ drilldown: { run, events: [], evidenceState: "ready" }, seedReviewPhytomerId: null });
        return;
      }

      set((current) => ({
        eventsBySession:
          sessionId in current.eventsBySession
            ? current.eventsBySession
            : { ...current.eventsBySession, [sessionId]: [] },
        eventsStatusBySession: {
          ...current.eventsStatusBySession,
          [sessionId]: "loading",
        },
        drilldown: { run, events: [], evidenceState: "loading" },
        seedReviewPhytomerId: null,
      }));

      void (async () => {
        try {
          const response = await stemApi.events(currentConnection(), sessionId);
          const persistedEvents = response.events ?? [];
          set((current) => {
            const events = mergeEventRecords(
              persistedEvents,
              current.eventsBySession[sessionId] ?? [],
            );
            return {
              eventsBySession: { ...current.eventsBySession, [sessionId]: events },
              eventsStatusBySession: {
                ...current.eventsStatusBySession,
                [sessionId]: "ready",
              },
              drilldown:
                drilldownRequestId === requestId && current.drilldown
                  ? {
                      ...current.drilldown,
                      events: correlatedEvents(run, persistedEvents),
                      evidenceState: "ready",
                      evidenceError: undefined,
                    }
                  : current.drilldown,
            };
          });
        } catch {
          set((current) => ({
            eventsStatusBySession: {
              ...current.eventsStatusBySession,
              [sessionId]: "error",
            },
            drilldown:
              drilldownRequestId === requestId && current.drilldown
                ? {
                    ...current.drilldown,
                    evidenceState: "error",
                    evidenceError: "The Stem could not provide persisted events.",
                  }
                : current.drilldown,
          }));
        }
      })();
    },

    closeDrilldown: () => {
      cancelSeedReviewWatches();
      drilldownRequestId += 1;
      set({ drilldown: null, seedReviewPhytomerId: null });
    },

    resolvePendingConfirmation: async (id, kind) => {
      const trimmed = id.trim();
      if (!trimmed || get().pendingAction) return;
      set({ pendingAction: { id: trimmed, kind }, pendingNotice: null });
      let posted = false;
      let failure: PendingPostFailure = { kind: "uncertain" };
      try {
        if (kind === "approve") {
          await stemApi.approvePendingConfirmation(currentConnection(), trimmed);
        } else {
          await stemApi.denyPendingConfirmation(currentConnection(), trimmed);
        }
        posted = true;
      } catch (err) {
        failure = classifyPendingPostFailure(err);
      }
      const reconciled = await refreshPendingConfirmations({ afterCurrent: true });
      set({
        pendingAction: null,
        pendingNotice: pendingNoticeFor(kind, posted, reconciled, failure),
      });
    },
  };
});
