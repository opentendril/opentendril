import { expect, test, type Request } from "@playwright/test";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";

type RequestEvidence = {
  method: string;
  path: string;
  status: number | null;
  durationMs: number | null;
  failed: boolean;
};

test("qualifies the packaged Greenhouse against a disposable Stem", async ({ page }) => {
  const startedAtMs = Date.now();
  const startedAt = new Date(startedAtMs);
  const baseUrl = process.env.GREENHOUSE_QUALIFICATION_BASE_URL;
  const apiKey = process.env.GREENHOUSE_QUALIFICATION_API_KEY;
  const evidenceDir = path.resolve(
    process.env.GREENHOUSE_QUALIFICATION_EVIDENCE_DIR || "test-results/greenhouse-qualification",
  );
  test.skip(!baseUrl || !apiKey, "requires the disposable packaged Greenhouse fixture");
  await mkdir(evidenceDir, { recursive: true });
  const requests: RequestEvidence[] = [];
  const requestTasks: Promise<void>[] = [];
  const websocketPaths: string[] = [];
  const checks: string[] = [];
  const delayedLifecycleResponseMs = 2500;
  const delayedConcurrentLifecycleResponseMs = 10000;
  let nextLifecycleResponseMs = delayedLifecycleResponseMs;
  let failNextLifecycleRead = false;
  let includeRepresentativeWorkspaceInventory = true;
  let deletedQualificationPlot = false;
  let successfulPlotDeleteCount = 0;
  let attemptedBlockedPlotDeleteCount = 0;
  let showQualificationApproval = false;
  const comparisonViewports = [
    { name: "1440x900", width: 1440, height: 900 },
    { name: "2560x1200", width: 2560, height: 1200 },
    { name: "390x844", width: 390, height: 844 },
  ];
  let outcome = "running";
  let failureScreenshotCaptured = false;
  let failureState: { currentNavigation: string | null; headings: string[] } | null = null;
  const pageHeading = (name: string) =>
    page.getByRole("region", { name, exact: true }).locator("h1");
  const contextualHelp = (topicId: string) =>
    page.locator(`[data-testid="context-help-${topicId}"]:visible`);
  const assertNoHorizontalOverflow = async (viewportName: string) => {
    const width = await page.evaluate(() => ({
      viewport: window.innerWidth,
      document: document.documentElement.scrollWidth,
      body: document.body.scrollWidth,
    }));
    expect(Math.max(width.document, width.body), `${viewportName} horizontal overflow`).toBeLessThanOrEqual(width.viewport + 1);
  };

  const observeRequest = (request: Request, failed: boolean) => {
    const requestTask = (async () => {
      const response = failed ? null : await request.response();
      const timing = request.timing();
      const durationMs = timing.responseEnd >= 0 ? Math.round(timing.responseEnd) : null;
      const requestPath = new URL(request.url()).pathname;
      if (requestPath === "/health" || requestPath.startsWith("/v1/")) {
        requests.push({
          method: request.method(),
          path: requestPath,
          status: response?.status() ?? null,
          durationMs,
          failed,
        });
      }
    })();
    requestTasks.push(requestTask);
  };

  page.on("requestfinished", (request) => observeRequest(request, false));
  page.on("requestfailed", (request) => observeRequest(request, true));
  page.on("websocket", (socket) => {
    const socketPath = new URL(socket.url()).pathname;
    if (socketPath === "/ws") websocketPaths.push(socketPath);
  });

  await page.route("**/v1/delegation/pending", async (route) => {
    if (route.request().method() !== "GET" || !showQualificationApproval) {
      await route.continue();
      return;
    }
    await route.fulfill({
      status: 200,
      json: [
        {
          id: "qualification-approval",
          pollen: "qualification-pollen",
          operationClass: "git.push",
          substrate: "opentendril",
          impact: "publish one staged branch",
          createdAt: "2027-01-01T00:00:00Z",
          expiresAt: "2027-01-02T00:00:00Z",
        },
      ],
    });
  });

  await page.route("**/v1/lifecycle", async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    if (failNextLifecycleRead) {
      failNextLifecycleRead = false;
      const responseDelayMs = nextLifecycleResponseMs;
      nextLifecycleResponseMs = delayedLifecycleResponseMs;
      await new Promise((resolve) => setTimeout(resolve, responseDelayMs));
      await route.fulfill({ status: 503, body: "temporary qualification observation failure" });
      return;
    }
    if (includeRepresentativeWorkspaceInventory) {
      const response = await route.fetch();
      const payload = await response.json();
      payload.sources = [
        { source: "fruit", state: "available", itemCount: 3 },
        { source: "run-workspace", state: "available", itemCount: deletedQualificationPlot ? 2 : 3 },
        { source: "delegated-workspace", state: "available", itemCount: 2 },
      ];
      payload.runWorkspaces = [
        {
          allocationRunId: "qualification-run-active",
          repository: "/repo/qualification-active",
          path: "/tmp/run-workspaces/qualification-run-active",
          branch: "sprout/qualification-active",
          createdAt: "2026-12-18T09:30:00Z",
          ownershipState: "matched",
          clean: false,
          cleanKnown: true,
          autoReconcileable: false,
          reason: "retained active workspace",
        },
        {
          allocationRunId: "qualification-run-review",
          repository: "/repo/qualification-review",
          path: "/tmp/run-workspaces/qualification-run-review",
          branch: "sprout/qualification-review",
          createdAt: "2026-12-19T10:45:00Z",
          ownershipState: "matched",
          clean: false,
          cleanKnown: true,
          autoReconcileable: false,
          reason: "retained workspace with unresolved evidence",
        },
        {
          allocationRunId: "qualification-run-clean",
          repository: "/repo/qualification-clean",
          path: "/tmp/run-workspaces/qualification-run-clean",
          branch: "sprout/qualification-clean",
          createdAt: "2026-12-20T11:15:00Z",
          ownershipState: "matched",
          clean: true,
          cleanKnown: true,
          autoReconcileable: false,
          reason: "clean disposable workspace available for explicit Delete qualification",
        },
      ];
      if (deletedQualificationPlot) {
        payload.runWorkspaces = payload.runWorkspaces.filter(
          (item: { allocationRunId?: string }) => item.allocationRunId !== "qualification-run-clean",
        );
      }
      payload.delegatedWorkspaces = [
        {
          pollen: "qualification-pollen",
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
        {
          pollen: "archived-pollen",
          substrate: "opentendril",
          repository: "/repo/opentendril",
          path: "/tmp/delegated/opentendril",
          currentBranch: "sprout/opentendril",
          clean: false,
          cleanKnown: true,
          fruitState: "unknown",
          fruitEvidence: "retained",
          workspaceVerified: true,
          branchOwned: true,
          autoReclaimable: false,
          reason: "second retained delegated workspace",
        },
      ];
      await route.fulfill({ response, json: payload });
      return;
    }
    await route.continue();
  });

  await page.route("**/v1/lifecycle/run-workspaces/qualification-run-active", async (route) => {
    await route.fulfill({
      status: 200,
      json: {
        allocationRunId: "qualification-run-active",
        repository: "/repo/qualification-active",
        path: "/tmp/run-workspaces/qualification-run-active",
        branch: "sprout/qualification-active",
        createdAt: "2026-12-18T09:30:00Z",
        head: "1111111111111111111111111111111111111111",
        headKnown: true,
        ownershipState: "matched",
        historyState: "matched",
        clean: false,
        cleanKnown: true,
        uniqueCommits: 1,
        uniqueCommitsKnown: true,
        autoReconcileable: false,
        reason: "uncommitted files must be reviewed before Delete is available",
      },
    });
  });

  await page.route("**/v1/lifecycle/run-workspaces/qualification-run-clean", async (route) => {
    await route.fulfill({
      status: 200,
      json: {
        allocationRunId: "qualification-run-clean",
        repository: "/repo/qualification-clean",
        path: "/tmp/run-workspaces/qualification-run-clean",
        branch: "sprout/qualification-clean",
        createdAt: "2026-12-20T11:15:00Z",
        head: "2222222222222222222222222222222222222222",
        headKnown: true,
        ownershipState: "matched",
        historyState: "matched",
        clean: true,
        cleanKnown: true,
        uniqueCommits: 0,
        uniqueCommitsKnown: true,
        autoReconcileable: false,
        reason: "clean disposable workspace eligible for explicit deletion",
      },
    });
  });

  await page.route("**/v1/lifecycle/run-workspaces/qualification-run-clean/abandon", async (route) => {
    if (route.request().method() !== "POST") {
      await route.continue();
      return;
    }
    successfulPlotDeleteCount += 1;
    deletedQualificationPlot = true;
    await route.fulfill({
      status: 200,
      json: {
        report: {
          allocationRunId: "qualification-run-clean",
          repository: "/repo/qualification-clean",
          path: "/tmp/run-workspaces/qualification-run-clean",
          branch: "sprout/qualification-clean",
          createdAt: "2026-12-20T11:15:00Z",
          clean: true,
          cleanKnown: true,
          ownershipState: "matched",
          historyState: "matched",
          uniqueCommits: 0,
          uniqueCommitsKnown: true,
          autoReconcileable: false,
          reason: "clean disposable workspace eligible for explicit deletion",
        },
        workspaceRemoved: true,
        branchDeleted: false,
        branchPreserved: true,
        branchReason: "qualification keeps all Git branches unchanged",
      },
    });
  });


  const flushRequests = async () => {
    await Promise.all(requestTasks);
  };
  const requestCount = (requestPath: string, method = "GET") =>
    requests.filter((request) => request.path === requestPath && request.method === method).length;
  const evidenceRequestCount = () =>
    requests.filter((request) =>
      request.path === "/v1/fruit" ||
      request.path.endsWith("/events") ||
      request.path.endsWith("/watch") ||
      request.path.includes("/seeds/runs/") ||
      request.path.endsWith("/sprout-runs"),
    ).length;

  try {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: /OpenTendril.*Command Center/ })).toBeVisible();
    await page.getByRole("button", { name: "Open Help" }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    await expect(page.getByTestId("documentation-build-identity")).toBeVisible();
    await page.screenshot({ path: path.join(evidenceDir, "onboarding-help-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Return to previous view" }).click();
    await expect(page.getByLabel("Botanist key")).toBeVisible();
    await flushRequests();
    expect(requests).toHaveLength(0);
    checks.push("release-matched bundled Help is available before Stem connection without authentication or lifecycle requests");

    await page.getByLabel("Botanist key").fill(apiKey || "");
    await page.getByRole("button", { name: "Take root" }).click();
    await expect(pageHeading("Canopy")).toHaveText("Canopy");
    await expect(page.getByText("Qualification Fruit alpha", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Live feed ready", { exact: true })).toBeVisible();
    await page.screenshot({
      path: path.join(evidenceDir, "canopy-desktop.png"),
      fullPage: true,
    });
    checks.push("onboarding opens Canopy by default with observed work and a live Stem feed");
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.screenshot({
        path: path.join(evidenceDir, `canopy-${viewport.name}.png`),
        animations: "disabled",
      });
      await assertNoHorizontalOverflow(`Canopy ${viewport.name}`);
    }
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.getByRole("button", { name: "Help with Canopy" }).click();
    await expect(contextualHelp("canopy")).toBeVisible();
    await expect(contextualHelp("canopy")).toContainText("Learn more: What is Canopy?");
    await page.screenshot({ path: path.join(evidenceDir, "contextual-help-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Learn more: What is Canopy?" }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    await expect(page.getByRole("heading", { name: /Greenhouse.*Command Center UI/ })).toBeVisible();
    await page.screenshot({ path: path.join(evidenceDir, "documentation-library-desktop.png"), fullPage: true });
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.screenshot({
        path: path.join(evidenceDir, "help-" + viewport.name + ".png"),
        animations: "disabled",
      });
      await assertNoHorizontalOverflow(`Help ${viewport.name}`);
      const centredReader = await page.evaluate(() => {
        const reader = document.querySelector(".documentation-reader");
        const content = document.querySelector(".documentation-content");
        if (!reader || !content) return false;
        const readerBounds = reader.getBoundingClientRect();
        const contentBounds = content.getBoundingClientRect();
        const readerStyle = window.getComputedStyle(reader);
        const contentLeft = readerBounds.left + reader.clientLeft + Number.parseFloat(readerStyle.paddingLeft);
        const contentRight = readerBounds.left + reader.clientLeft + reader.clientWidth - Number.parseFloat(readerStyle.paddingRight);
        return Math.abs((contentLeft + contentRight) / 2 - (contentBounds.left + contentBounds.right) / 2) < 3;
      });
      expect(centredReader, `Help readable column centred at ${viewport.name}`).toBe(true);
    }
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.getByRole("button", { name: "Return to previous view" }).click();
    await expect(pageHeading("Canopy")).toHaveText("Canopy");
    await expect(contextualHelp("canopy")).toBeVisible();
    await page.getByRole("button", { name: "Close contextual help" }).click();
    checks.push("Canopy inline help opens its canonical section and returns to the unchanged Canopy view");

    const primaryNavigation = page.getByRole("navigation", { name: "Primary navigation" });
    await primaryNavigation.getByRole("button", { name: "Cultivation", exact: true }).click();
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    const activeWorkbenchContext = await page.locator(".chat-head .mono").textContent();
    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    const dashboardHistory = page.locator('.dashboard-work-list li[data-session-id] button[aria-label^="Review captured work in Phytomer"]');
    await expect(dashboardHistory.first()).toBeVisible();
    const exactDashboardRecord = await dashboardHistory.first().locator(".dashboard-work-label").innerText();
    await dashboardHistory.first().click();
    const dashboardReview = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(dashboardReview).toBeVisible();
    await expect(dashboardReview).toContainText(exactDashboardRecord);
    await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");
    await page.getByRole("button", { name: "Close review" }).click();
    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    checks.push("Canopy opens the exact captured historical work record while preserving the active Workbench context");

    const dashboardFruit = page.getByTestId("dashboard-fruit-record").first();
    const dashboardFruitId = await dashboardFruit.getAttribute("data-fruit-id");
    expect(dashboardFruitId).toBeTruthy();
    await dashboardFruit.click();
    await expect(page.getByTestId("fruit-page")).toBeVisible();
    await expect(
      page.locator(`[data-testid="lifecycle-fruit-row"][data-fruit-id="${dashboardFruitId}"]`),
    ).toHaveAttribute("data-focused", "true");
    checks.push("Canopy Fruit navigation selects the exact reported Fruit record");

    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    const dashboardWorkspace = page.locator(
      '[data-testid="dashboard-workspace-record"][data-allocation-run-id]',
    ).first();
    const dashboardAllocationId = await dashboardWorkspace.getAttribute("data-allocation-run-id");
    expect(dashboardAllocationId).toBeTruthy();
    await dashboardWorkspace.getByRole("button").click();
    await expect(page.getByTestId("workspace-inspection-panel")).toBeVisible();
    await expect(page.getByTestId("workspace-inspection-panel")).toContainText(dashboardAllocationId ?? "");
    checks.push("Canopy Plot navigation inspects the exact reported allocation record");

    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    await primaryNavigation.getByRole("button", { name: "Cultivation", exact: true }).click();
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    await expect(page.getByTestId("phytomer-label")).toHaveCount(2);
    const alphaPhytomerCard = page.locator(
      '.session-group[aria-label="Phytomer greenhouse-qualification-alpha"] .session-card',
    );
    const betaPhytomerCard = page.locator(
      '.session-group[aria-label="Phytomer greenhouse-qualification-beta"] .session-card',
    );
    await expect(alphaPhytomerCard).toHaveClass(/session-card active/);
    await expect(alphaPhytomerCard.locator(".substrate-chip")).toHaveText(
      "greenhouse-qualification-alpha",
    );
    await expect(betaPhytomerCard.locator(".substrate-chip")).toHaveText(
      "greenhouse-qualification-beta",
    );
    await expect(page.getByTestId("seed-workbench")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Event pulse", exact: true })).toBeVisible();
    const gardenSecondary = page.getByTestId("garden-secondary");
    await expect(gardenSecondary).not.toHaveAttribute("open", "");
    await gardenSecondary.locator("summary").click();
    await expect(page.getByRole("region", { name: "Living orchestration garden" })).toBeVisible();
    await page.screenshot({
      path: path.join(evidenceDir, "cultivation-garden-open-1440x900.png"),
      fullPage: true,
      animations: "disabled",
    });
    await gardenSecondary.locator("summary").click();
    await page.screenshot({
      path: path.join(evidenceDir, "cultivation-desktop.png"),
      fullPage: true,
    });
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.screenshot({
        path: path.join(evidenceDir, "cultivation-" + viewport.name + ".png"),
        animations: "disabled",
      });
      await assertNoHorizontalOverflow(`Cultivation ${viewport.name}`);
      if (viewport.width <= 560) {
        const workbenchBounds = await page.getByTestId("seed-workbench").boundingBox();
        const eventBounds = await page.getByRole("heading", { name: "Event pulse", exact: true }).boundingBox();
        const gardenSummaryBounds = await gardenSecondary.locator("summary").boundingBox();
        expect(workbenchBounds).not.toBeNull();
        expect(eventBounds).not.toBeNull();
        expect(gardenSummaryBounds).not.toBeNull();
        expect(gardenSummaryBounds!.y).toBeGreaterThan(workbenchBounds!.y);
        expect(gardenSummaryBounds!.y).toBeGreaterThan(eventBounds!.y);
      }
    }
    await page.setViewportSize({ width: 1440, height: 900 });
    checks.push("Cultivation retains both observed Phytomers and both non-empty disposable Substrates");

    await page.setViewportSize({ width: 390, height: 844 });
    await page.evaluate(() => window.scrollTo(0, 0));
    await expect(page.getByTestId("review-completed-seed")).toBeVisible();
    await page.getByTestId("review-completed-seed").click();
    const review = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(review).toBeVisible();
    await expect(page.getByTestId("review-active-context")).toContainText("greenhouse-qualification-alpha");
    await expect(page.getByTestId("review-active-context")).toContainText("Qualification Fruit alpha");
    await expect(page.getByTestId("engineering-panel-summary")).toBeVisible();
    await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");
    await page.evaluate(() => window.scrollTo(0, 0));
    await flushRequests();
    const evidenceRequestsBeforeViewportChanges = evidenceRequestCount();

    await page.screenshot({ path: path.join(evidenceDir, "engineering-summary-desktop.png"), fullPage: true });
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.evaluate(() => window.scrollTo(0, 0));
      if (viewport.width <= 560) {
        const reviewBounds = await review.boundingBox();
        expect(reviewBounds).not.toBeNull();
        expect(
          reviewBounds!.y,
          "narrow Engineering review should open in the first viewport without a blank grid track",
        ).toBeGreaterThanOrEqual(0);
        expect(
          reviewBounds!.y,
          "narrow Engineering review should open in the first viewport without a blank grid track",
        ).toBeLessThan(320);
      }
      await page.screenshot({
        path: path.join(evidenceDir, `engineering-review-${viewport.name}.png`),
        animations: "disabled",
      });
      await assertNoHorizontalOverflow(`Cultivation evidence review ${viewport.name}`);
      if (viewport.width <= 560) {
        await page.screenshot({
          path: path.join(evidenceDir, "engineering-review-narrow.png"),
          fullPage: true,
          animations: "disabled",
        });
      }
    }
    await flushRequests();
    expect(evidenceRequestCount()).toBe(evidenceRequestsBeforeViewportChanges);

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.evaluate(() => window.scrollTo(0, 0));
    checks.push("historical alpha review presents captured Seed facts while active Workbench context remains unchanged");

    await flushRequests();
    const evidenceRequestsBeforeTabs = evidenceRequestCount();
    await page.getByTestId("engineering-tab-changes").click();
    await expect(page.getByTestId("engineering-panel-changes")).toContainText("README.md");
    await expect(page.getByTestId("engineering-panel-changes")).toContainText("diff --git");
    await page.screenshot({ path: path.join(evidenceDir, "engineering-changes-desktop.png"), fullPage: true });
    await page.getByTestId("engineering-tab-logs").click();
    await expect(page.getByTestId("captured-logs")).toContainText("git show --check");
    await page.screenshot({ path: path.join(evidenceDir, "engineering-logs-desktop.png"), fullPage: true });
    await page.getByTestId("engineering-tab-events").click();
    await expect(page.getByTestId("captured-events")).toContainText("README.md");
    await page.screenshot({ path: path.join(evidenceDir, "engineering-events-desktop.png"), fullPage: true });
    await page.getByTestId("engineering-tab-verification").click();
    await expect(page.getByTestId("engineering-panel-verification")).toContainText("passed");
    await expect(page.getByTestId("review-active-context")).toContainText("greenhouse-qualification-alpha");
    await page.screenshot({ path: path.join(evidenceDir, "engineering-verification-desktop.png"), fullPage: true });
    await flushRequests();
    expect(evidenceRequestCount()).toBe(evidenceRequestsBeforeTabs);
    checks.push("Summary, Changes, Logs, Events, and Verification use captured evidence with no requests from tab changes");



    await page.getByTestId("engineering-tab-summary").click();
    await page.getByTestId("open-associated-fruit").click();
    await expect(pageHeading("Fruit")).toHaveText("Fruit");
    const exactAlphaSeedFruit = page
      .getByTestId("lifecycle-fruit-row")
      .filter({ hasText: "seed-greenhouse-qualification-alpha" });
    await expect(exactAlphaSeedFruit).toHaveAttribute("data-focused", "true");
    await page.screenshot({ path: path.join(evidenceDir, "seed-fruit-navigation-desktop.png"), fullPage: true });
    checks.push("completed Seed opens its exact captured Fruit inventory entry");

    await primaryNavigation.getByRole("button", { name: "Cultivation", exact: true }).click();
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    await page
      .getByRole("button", { name: "Review output for Phytomer tendril-greenhouse-qualification-beta" })
      .click();
    const historicalReview = page.getByRole("dialog", { name: "Engineering output review" });
    await expect(historicalReview).toBeVisible();
    await expect(page.getByTestId("seed-review-goal")).toHaveText("Qualification Fruit beta");
    await expect(page.getByTestId("review-active-context")).toContainText("greenhouse-qualification-alpha");
    await expect(alphaPhytomerCard).toHaveClass(/session-card active/);
    await page.screenshot({
      path: path.join(evidenceDir, "engineering-historical-beta-desktop.png"),
      fullPage: true,
    });
    await page.getByTestId("engineering-tab-changes").click();
    await expect(page.getByTestId("engineering-panel-changes")).toContainText("README.md");
    await expect(page.getByTestId("seed-diff-unavailable")).toBeVisible();
    await page.getByTestId("engineering-tab-logs").click();
    await expect(page.getByTestId("seed-logs-unavailable")).toBeVisible();
    await flushRequests();
    const historicalEvidenceRequestsBeforeTabs = evidenceRequestCount();
    for (const tab of ["summary", "changes", "logs", "events", "verification"]) {
      await page.getByTestId(`engineering-tab-${tab}`).click();
    }
    await flushRequests();
    expect(evidenceRequestCount()).toBe(historicalEvidenceRequestsBeforeTabs);
    await expect(page.getByTestId("review-active-context")).toContainText("greenhouse-qualification-alpha");
    checks.push("historical beta Seed review is hydrated across Phytomers without retargeting the active Workbench; missing diff and logs stay explicit");
    checks.push("switching any engineering evidence tab issues zero additional evidence requests");

    await page.setViewportSize({ width: 390, height: 844 });
    await page.evaluate(() => window.scrollTo(0, 0));
    const evidenceRequestsBeforeNarrowClose = evidenceRequestCount();
    await page.getByRole("button", { name: "Close review" }).click();
    await expect(page.getByTestId("seed-workbench")).toBeVisible();
    await expect(page.locator(".chat-head .mono")).toHaveText(activeWorkbenchContext ?? "");
    await page.evaluate(() => window.scrollTo(0, 0));
    const workbenchBoundsAfterNarrowClose = await page.getByTestId("seed-workbench").boundingBox();
    const gardenSummaryAfterNarrowClose = await page.getByTestId("garden-secondary").locator("summary").boundingBox();
    expect(workbenchBoundsAfterNarrowClose).not.toBeNull();
    expect(gardenSummaryAfterNarrowClose).not.toBeNull();
    expect(workbenchBoundsAfterNarrowClose!.y).toBeLessThan(844);
    expect(gardenSummaryAfterNarrowClose!.y).toBeGreaterThan(workbenchBoundsAfterNarrowClose!.y);
    await expect(page.getByTestId("garden-secondary")).not.toHaveAttribute("open", "");
    await assertNoHorizontalOverflow("Cultivation after closing narrow Engineering review");
    await flushRequests();
    expect(evidenceRequestCount()).toBe(evidenceRequestsBeforeNarrowClose);

    await page.setViewportSize({ width: 1440, height: 900 });
    await page.evaluate(() => window.scrollTo(0, 0));

    await page.setViewportSize({ width: 390, height: 844 });
    await expect(page.getByTestId("review-active-context")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: path.join(evidenceDir, "engineering-review-narrow.png"), fullPage: true });
    await page.getByRole("button", { name: "Return to Workbench and Garden" }).click();
    await expect(page.getByTestId("garden-secondary")).toBeVisible();
    checks.push("narrow review preserves active context and returns to the supporting Garden without changing the Phytomer");

    await flushRequests();
    const lifecycleReadsBeforeContextHelp = requestCount("/v1/lifecycle");
    const fruitReadsBeforeContextHelp = requestCount("/v1/fruit");
    await primaryNavigation.getByRole("button", { name: "Fruit", exact: true }).click();
    await expect(pageHeading("Fruit")).toHaveText("Fruit");
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(4);
    await page.getByRole("button", { name: "Help with Fruit" }).click();
    await expect(contextualHelp("fruit-review")).toBeVisible();
    await expect(contextualHelp("fruit-review")).toContainText("Learn more: What does Fruit review show?");
    await page.screenshot({ path: path.join(evidenceDir, "fruit-contextual-help-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Learn more: What does Fruit review show?" }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Fruit review state", exact: true })).toBeVisible();
    await page.screenshot({ path: path.join(evidenceDir, "fruit-documentation-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Return to previous view" }).click();
    await expect(pageHeading("Fruit")).toHaveText("Fruit");
    await expect(contextualHelp("fruit-review")).toBeVisible();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(4);
    await page.getByRole("button", { name: "Close contextual help" }).click();
    await page.screenshot({
      path: path.join(evidenceDir, "fruit-desktop.png"),
      fullPage: true,
    });
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.screenshot({
        path: path.join(evidenceDir, `fruit-${viewport.name}.png`),
        animations: "disabled",
      });
      if (viewport.width === 390) {
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      }
    }
    await page.setViewportSize({ width: 1280, height: 720 });
    checks.push("Fruit contextual help opens its canonical review section and returns with inventory unchanged");

    await primaryNavigation.getByRole("button", { name: "Plots", exact: true }).click();
    await expect(pageHeading("Plots")).toHaveText("Plots");
    await page.getByRole("button", { name: "Help with Plots" }).click();
    await expect(contextualHelp("plots")).toBeVisible();
    await expect(contextualHelp("plots")).toContainText("Learn more: What are Plots?");
    await page.screenshot({ path: path.join(evidenceDir, "plots-contextual-help-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Learn more: What are Plots?" }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Retained workspaces", exact: true })).toBeVisible();
    await page.screenshot({ path: path.join(evidenceDir, "plots-documentation-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Return to previous view" }).click();
    await expect(pageHeading("Plots")).toHaveText("Plots");
    await expect(contextualHelp("plots")).toBeVisible();
    await page.getByRole("button", { name: "Close contextual help" }).click();
    await flushRequests();
    expect(requestCount("/v1/lifecycle")).toBe(lifecycleReadsBeforeContextHelp);
    expect(requestCount("/v1/fruit")).toBe(fruitReadsBeforeContextHelp);
    expect(websocketPaths).toHaveLength(1);
    await page.screenshot({
      path: path.join(evidenceDir, "plots-desktop.png"),
      fullPage: true,
    });
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await page.screenshot({
        path: path.join(evidenceDir, `plots-${viewport.name}.png`),
        animations: "disabled",
      });
      if (viewport.width === 390) {
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      }
    }
    await page.setViewportSize({ width: 1280, height: 720 });
    checks.push("Plots contextual help opens its canonical retained-workspace section and returns to the same view");
    await flushRequests();
    const lifecycleReadsBeforeNavigation = requestCount("/v1/lifecycle");
    const fruitReadsBeforeNavigation = requestCount("/v1/fruit");
    expect(lifecycleReadsBeforeNavigation).toBe(1);

    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    await expect(pageHeading("Canopy")).toHaveText("Canopy");
    await primaryNavigation.getByRole("button", { name: "Cultivation", exact: true }).click();
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    await primaryNavigation.getByRole("button", { name: "Fruit", exact: true }).click();
    await expect(pageHeading("Fruit")).toHaveText("Fruit");
    await primaryNavigation.getByRole("button", { name: "Plots", exact: true }).click();
    await expect(pageHeading("Plots")).toHaveText("Plots");
    await flushRequests();
    expect(requestCount("/v1/lifecycle")).toBe(lifecycleReadsBeforeNavigation);
    expect(requestCount("/v1/fruit")).toBe(fruitReadsBeforeNavigation);
    expect(websocketPaths).toHaveLength(1);
    await expect(alphaPhytomerCard).toHaveClass(/session-card active/);
    checks.push("page transitions add no lifecycle or Fruit reads, reconnects, or active-Phytomer changes");

    await primaryNavigation.getByRole("button", { name: "Fruit", exact: true }).click();
    await expect(page.getByTestId("lifecycle-fruit-row")).toHaveCount(4);
    const alphaRow = page
      .getByTestId("lifecycle-fruit-row")
      .filter({ hasText: "sprout-greenhouse-qualification-alpha" });
    const alphaFruitId = await alphaRow.getAttribute("data-fruit-id");
    expect(alphaFruitId).toMatch(/^fruit-[0-9a-f]{64}$/);
    await alphaRow.getByTestId("archive-fruit-" + alphaFruitId).click();
    await expect(page.getByTestId("fruit-disposition-panel")).toBeVisible();
    await expect(page.getByTestId("fruit-disposition-panel")).toContainText(alphaFruitId || "");
    await page.screenshot({
      path: path.join(evidenceDir, "lifecycle-confirmation.png"),
      fullPage: true,
    });
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toContainText("visibility: archived");
    await expect(page.getByTestId("fruit-view-active")).toContainText("Active (3)");
    await expect(page.getByTestId("fruit-view-archived")).toContainText("Archived (1)");
    await expect(page.getByTestId("fruit-view-all")).toContainText("All (4)");
    expect(requestCount("/v1/lifecycle/fruit/" + alphaFruitId + "/disposition", "POST")).toBe(1);
    checks.push("exact-target Fruit confirmation records a real disposition and preserves all visibility views");

    failNextLifecycleRead = true;
    await page.getByTestId("fruit-view-archived").click();
    await expect(
      page.getByTestId("lifecycle-fruit-row").filter({ hasText: "sprout-greenhouse-qualification-alpha" }),
    ).toHaveAttribute("data-visibility", "archived");
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.getByRole("button", { name: "Refresh evidence", exact: true }).click();
    await expect(
      page.getByText("Refreshing lifecycle evidence. Previously observed information remains visible."),
    ).toBeVisible();
    await page.getByTestId("activity-toggle").click();
    await expect(page.getByTestId("activity-panel")).toContainText("Refreshing lifecycle evidence");
    await page.waitForTimeout(1300);
    await expect(page.getByTestId("activity-panel")).toContainText("Elapsed 1s");
    await page.screenshot({
      path: path.join(evidenceDir, "lifecycle-refresh-waiting-1440.png"),
      animations: "disabled",
    });
    checks.push("a delayed lifecycle refresh shows elapsed waiting feedback while retaining prior information");
    await expect(page.getByTestId("lifecycle-stale-inventory")).toBeVisible();
    await expect(
      page.getByTestId("lifecycle-fruit-row").filter({ hasText: "sprout-greenhouse-qualification-alpha" }),
    ).toHaveAttribute("data-visibility", "archived");
    await page.getByTestId("activity-toggle").click();
    await page.screenshot({
      path: path.join(evidenceDir, "stale-evidence.png"),
      fullPage: true,
    });
    checks.push("a later failed observation retains the successful disposition and labels prior evidence stale");
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.getByTestId("fruit-view-all").click();

    const betaRow = page
      .getByTestId("lifecycle-fruit-row")
      .filter({ hasText: "sprout-greenhouse-qualification-beta" });
    const betaFruitId = await betaRow.getAttribute("data-fruit-id");
    expect(betaFruitId).toMatch(/^fruit-[0-9a-f]{64}$/);
    let abortedDispositionRequests = 0;
    await page.route("**/v1/lifecycle/fruit/*/disposition", async (route) => {
      if (route.request().url().endsWith("/" + betaFruitId + "/disposition")) {
        abortedDispositionRequests += 1;
        await route.abort("failed");
        return;
      }
      await route.continue();
    });
    await betaRow.getByTestId("archive-fruit-" + betaFruitId).click();
    await expect(page.getByTestId("fruit-disposition-panel")).toBeVisible();
    await page.screenshot({
      path: path.join(evidenceDir, "indeterminate-confirmation.png"),
      fullPage: true,
    });
    await page.getByTestId("fruit-confirm-checkbox").check();
    await page.getByTestId("confirm-fruit-disposition").click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    expect(abortedDispositionRequests).toBe(1);

    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    await page.getByTestId("activity-toggle").click();
    await expect(page.getByTestId("fruit-navigation-feedback")).toBeVisible();
    await page.screenshot({
      path: path.join(evidenceDir, "indeterminate-navigation-feedback.png"),
      fullPage: true,
    });
    showQualificationApproval = true;
    includeRepresentativeWorkspaceInventory = true;
    await page.reload();
    await expect(pageHeading("Canopy")).toHaveText("Canopy");
    await expect(page.getByTestId("activity-status-attention")).toContainText("1 pending approval");
    await page.locator('[aria-controls="activity-panel"]').click();
    await expect(page.getByTestId("fruit-navigation-feedback")).toBeVisible();
    await page.getByRole("button", { name: "Open Fruit to reconcile", exact: true }).click();
    await expect(page.getByTestId("fruit-action-notice")).toHaveAttribute("data-phase", "indeterminate");
    await expect(page.getByTestId("reconcile-fruit-disposition")).toBeVisible();
    await expect(page.getByTestId("archive-fruit-" + betaFruitId)).toBeDisabled();
    await page.screenshot({
      path: path.join(evidenceDir, "indeterminate-after-reload.png"),
      fullPage: true,
    });
    expect(requestCount("/v1/lifecycle/fruit/" + betaFruitId + "/disposition", "POST")).toBe(1);
    checks.push("an indeterminate disposition remains discoverable and blocks retry across navigation and reload");

    await primaryNavigation.getByRole("button", { name: "Canopy", exact: true }).click();
    await primaryNavigation.getByRole("button", { name: "Plots", exact: true }).click();
    await expect(pageHeading("Plots")).toHaveText("Plots");
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.getByTestId("inspect-run-workspace-qualification-run-active").click();
    const blockedPlotPanel = page.getByTestId("workspace-inspection-panel");
    await expect(blockedPlotPanel).toContainText("qualification-run-active");
    await expect(blockedPlotPanel).toContainText("Delete is unavailable because the workspace has uncommitted changes");
    const blockedDelete = page.getByTestId("begin-delete-workspace");
    await expect(blockedDelete).toBeDisabled();
    attemptedBlockedPlotDeleteCount += 1;
    await page.screenshot({
      path: path.join(evidenceDir, "plots-delete-blocked-1440x900.png"),
      animations: "disabled",
    });
    expect(requestCount("/v1/lifecycle/run-workspaces/qualification-run-active/abandon", "POST")).toBe(0);
    await blockedPlotPanel.getByRole("button", { name: "Close Plot details" }).click();
    await expect(blockedPlotPanel).toHaveCount(0);
    await expect(page.getByTestId("inspect-run-workspace-qualification-run-active")).toHaveAttribute(
      "aria-pressed",
      "false",
    );

    await page.getByTestId("inspect-run-workspace-qualification-run-clean").click();
    const cleanPlotPanel = page.getByTestId("workspace-inspection-panel");
    await expect(cleanPlotPanel).toContainText("qualification-run-clean");
    await expect(cleanPlotPanel.getByTestId("begin-delete-workspace")).toBeEnabled();
    await cleanPlotPanel.getByTestId("begin-delete-workspace").click();
    await expect(page.getByTestId("workspace-confirm-checkbox")).toBeVisible();
    await page.getByTestId("workspace-confirm-checkbox").check();
    await page.screenshot({
      path: path.join(evidenceDir, "plots-delete-confirmation-1440x900.png"),
      animations: "disabled",
    });
    await page.getByTestId("confirm-abandon-workspace").click();
    await expect(page.getByTestId("workspace-action-notice")).toContainText("worktree removed");
    await expect(page.getByTestId("workspace-action-notice")).toContainText("branch preserved");
    await expect(page.getByTestId("inspect-run-workspace-qualification-run-clean")).toHaveCount(0);
    await page.screenshot({
      path: path.join(evidenceDir, "plots-delete-complete-1440x900.png"),
      animations: "disabled",
    });
    expect(successfulPlotDeleteCount).toBe(1);
    expect(requestCount("/v1/lifecycle/run-workspaces/qualification-run-clean/abandon", "POST")).toBe(1);
    checks.push("the clean disposable Plot can be deleted only after exact-target confirmation while Fruit and branch retention are reported");
    checks.push("the dirty Plot Delete remains disabled and sends no mutation request");

    nextLifecycleResponseMs = delayedConcurrentLifecycleResponseMs;
    failNextLifecycleRead = true;
    await page.getByTestId("refresh-lifecycle-inventory").click();
    const activityToggle = page.locator('[aria-controls="activity-panel"]');
    await expect(
      page.getByText("Refreshing lifecycle evidence. Previously observed information remains visible."),
    ).toBeVisible();
    await expect(page.getByTestId("activity-status-working")).toContainText("waiting");
    await expect(page.getByTestId("activity-status-attention")).toContainText("pending approval");
    await expect(page.getByTestId("activity-status-unresolved")).toContainText("unresolved");
    await expect(activityToggle).toHaveAttribute("aria-expanded", "false");
    for (const viewport of comparisonViewports) {
      await page.setViewportSize({ width: viewport.width, height: viewport.height });
      await expect(page.getByTestId("activity-status-working")).toBeVisible();
      await expect(page.getByTestId("activity-status-attention")).toBeVisible();
      await expect(page.getByTestId("activity-status-unresolved")).toBeVisible();
      await expect(activityToggle).toHaveAttribute("aria-expanded", "false");
      await page.screenshot({
        path: path.join(evidenceDir, `activity-concurrent-${viewport.name}-closed.png`),
        animations: "disabled",
      });
      await activityToggle.click();
      const activityPanel = page.getByTestId("activity-panel");
      await expect(activityPanel).toContainText("Refreshing lifecycle evidence");
      await expect(activityPanel.getByTestId("fruit-navigation-feedback")).toHaveAttribute(
        "data-phase",
        "unresolved",
      );
      await expect(activityPanel.getByRole("heading", { name: "Pending approvals" })).toBeVisible();
      const approveButton = activityPanel.getByRole("button", {
        name: "Approve pending confirmation qualification-approval",
      });
      const denyButton = activityPanel.getByRole("button", {
        name: "Deny pending confirmation qualification-approval",
      });
      await expect(approveButton).toBeVisible();
      await expect(denyButton).toBeVisible();
      if (viewport.width === 390) {
        expect(
          await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        ).toBe(true);
        const panelBounds = await activityPanel.boundingBox();
        expect(panelBounds).not.toBeNull();
        expect(panelBounds!.x).toBeGreaterThanOrEqual(0);
        expect(panelBounds!.x + panelBounds!.width).toBeLessThanOrEqual(viewport.width);
        await approveButton.scrollIntoViewIfNeeded();
        await expect(approveButton).toBeInViewport();
        await expect(denyButton).toBeInViewport();
      }
      await page.screenshot({
        path: path.join(evidenceDir, `activity-concurrent-${viewport.name}-open.png`),
        animations: "disabled",
      });
      await activityToggle.click();
    }
    checks.push(
      "closed/open Activity is qualified at desktop, widescreen, and 390px with simultaneous lifecycle waiting, pending approval, and unresolved Fruit",
    );
    checks.push("narrow Activity content has no horizontal overflow and both approval controls can be scrolled into view");

    await expect(page.getByTestId("activity-status-unavailable")).toBeVisible({
      timeout: delayedConcurrentLifecycleResponseMs + 2000,
    });
    await activityToggle.click();
    const unavailableLifecycleEntry = page
      .getByTestId("activity-panel")
      .locator('.activity-entry[data-phase="unavailable"]')
      .filter({ hasText: "Lifecycle evidence is unavailable" });
    await expect(unavailableLifecycleEntry).toContainText("temporary qualification observation failure");
    await expect(unavailableLifecycleEntry).toHaveAttribute("role", "alert");
    await activityToggle.click();
    checks.push("the concurrent delayed lifecycle observation is measured and reports an accessible unavailable outcome");

    await primaryNavigation.getByRole("button", { name: "Cultivation", exact: true }).click();
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    await page.screenshot({
      path: path.join(evidenceDir, "cultivation-narrow-viewport.png"),
      fullPage: true,
    });
    await page.getByRole("button", { name: "Help with Cultivation" }).click();
    await expect(contextualHelp("cultivation")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: path.join(evidenceDir, "contextual-help-narrow.png"), fullPage: true });
    await page.getByRole("button", { name: /Learn more: How does Cultivation work/ }).click();
    await expect(page.getByTestId("documentation-library")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: path.join(evidenceDir, "documentation-library-narrow.png"), fullPage: true });
    await page.getByRole("button", { name: "Return to previous view" }).click();
    await expect(pageHeading("Cultivation")).toHaveText("Cultivation");
    await expect(contextualHelp("cultivation")).toBeVisible();
    checks.push("Cultivation contextual and full Help remain usable at a narrow viewport and return to the same page");
    outcome = "passed";
  } catch (error) {
    outcome = "failed";
    try {
      failureState = await page.evaluate(() => ({
        currentNavigation:
          document
            .querySelector('nav[aria-label="Primary navigation"] [aria-current="page"]')
            ?.textContent?.trim() ?? null,
        headings: Array.from(document.querySelectorAll("h1")).map((heading) => {
          const text = heading.textContent?.trim() ?? "";
          return heading.closest("[hidden]") ? `${text} (hidden)` : text;
        }),
      }));
      const passwordInputs = page.locator('input[type="password"]');
      if (await passwordInputs.count() > 0) await passwordInputs.fill("");
      await page.screenshot({ path: path.join(evidenceDir, "failure-state.png"), fullPage: true });
      failureScreenshotCaptured = true;
    } catch {
      // Keep best-effort diagnostics from replacing the acceptance failure.
    }
    console.error("Qualification UI state: " + JSON.stringify(failureState));
    throw error;
  } finally {
    await flushRequests();
    const groups = new Map<string, number[]>();
    for (const request of requests) {
      const key = request.method + " " + request.path + " " + String(request.status);
      const timings = groups.get(key) || [];
      if (request.durationMs !== null) timings.push(request.durationMs);
      groups.set(key, timings);
    }
    const requestSummary = [...groups.entries()].map(([route, timings]) => ({
      route,
      count: requests.filter(
        (request) => request.method + " " + request.path + " " + String(request.status) === route,
      ).length,
      durationsMs: timings,
      averageDurationMs:
        timings.length === 0
          ? null
          : Math.round(timings.reduce((total, value) => total + value, 0) / timings.length),
      maxDurationMs: timings.length === 0 ? null : Math.max(...timings),
    }));
    await writeFile(
      path.join(evidenceDir, "qualification.json"),
      JSON.stringify(
        {
          outcome,
          startedAt: startedAt.toISOString(),
          durationMs: Date.now() - startedAtMs,
          requestCount: requests.length,
          requests: requestSummary,
          eventBusConnections: websocketPaths.length,
          delayedLifecycleResponseMs,
          delayedConcurrentLifecycleResponseMs,
          comparisonViewports,
          operationEvidence: {
            successful: [
              {
                operation: "Archive exact Fruit",
                requests: requests.filter(
                  (request) => request.method === "POST" && request.path.startsWith("/v1/lifecycle/fruit/") && request.status === 200,
                ),
              },
              {
                operation: "UI-level simulated Delete of a clean disposable Plot",
                evidenceLayer: "browser confirmation and request path; response is route-fulfilled",
                notProofOfStemRemoval: true,
                attemptedCount: successfulPlotDeleteCount,
                requests: requests.filter(
                  (request) => request.path === "/v1/lifecycle/run-workspaces/qualification-run-clean/abandon",
                ),
              },
            ],
            blocked: [
              {
                operation: "Delete dirty disposable Plot",
                evidenceLayer: "browser fail-closed control; no request reaches the Stem",
                attemptedCount: attemptedBlockedPlotDeleteCount,
                buttonDisabled: true,
                mutationRequestCount: requestCount(
                  "/v1/lifecycle/run-workspaces/qualification-run-active/abandon",
                  "POST",
                ),
              },
            ],
            delayed: requests.filter(
              (request) => request.path === "/v1/lifecycle" && request.status === 503,
            ),
            indeterminate: requests.filter(
              (request) => request.method === "POST" && request.path.startsWith("/v1/lifecycle/fruit/") && request.failed,
            ),
            indeterminateBoundary: "the browser request is aborted before the disposable Stem; the Greenhouse reports unknown outcome and blocks retry",
          },
          checks,
          failureState,
          screenshots: [
            "canopy-desktop.png",
            ...comparisonViewports.map((viewport) => `canopy-${viewport.name}.png`),
            "onboarding-help-desktop.png",
            "contextual-help-desktop.png",
            "documentation-library-desktop.png",
            "cultivation-desktop.png",
            "engineering-summary-desktop.png",
            "engineering-changes-desktop.png",
            "engineering-logs-desktop.png",
            "engineering-events-desktop.png",
            "engineering-verification-desktop.png",
            "seed-fruit-navigation-desktop.png",
            "engineering-historical-beta-desktop.png",
            "engineering-review-narrow.png",
            "fruit-contextual-help-desktop.png",
            "fruit-documentation-desktop.png",
            "fruit-desktop.png",
            ...comparisonViewports.map((viewport) => `fruit-${viewport.name}.png`),
            "plots-contextual-help-desktop.png",
            "plots-documentation-desktop.png",
            "plots-desktop.png",
            ...comparisonViewports.map((viewport) => `plots-${viewport.name}.png`),
            "plots-delete-blocked-1440x900.png",
            "plots-delete-confirmation-1440x900.png",
            "plots-delete-complete-1440x900.png",
            "lifecycle-confirmation.png",
            "stale-evidence.png",
            "lifecycle-refresh-waiting-1440.png",
            "indeterminate-confirmation.png",
            "indeterminate-navigation-feedback.png",
            "indeterminate-after-reload.png",
            ...comparisonViewports.flatMap((viewport) => [
              `activity-concurrent-${viewport.name}-closed.png`,
              `activity-concurrent-${viewport.name}-open.png`,
            ]),
            "cultivation-narrow-viewport.png",
            "contextual-help-narrow.png",
            "documentation-library-narrow.png",
            ...(failureScreenshotCaptured ? ["failure-state.png"] : []),
          ],
        },
        null,
        2,
      ) + "\n",
      "utf8",
    );
  }
});
