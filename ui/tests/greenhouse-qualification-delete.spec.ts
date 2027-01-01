import { expect, test } from "@playwright/test";
import { access, mkdir, readFile, writeFile } from "node:fs/promises";
import { spawnSync } from "node:child_process";
import path from "node:path";

type QualificationPlotFixture = {
  allocationRunId: string;
  repository: string;
  path: string;
  branch: string;
  baseCommit: string;
  branchHead: string;
  uniqueCommits: number;
  workspaceExists: boolean;
  branchExists: boolean;
};

function gitText(repository: string, ...args: string[]): string {
  const result = spawnSync("git", ["-C", repository, ...args], { encoding: "utf8" });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    throw new Error(`git ${args.join(" ")} failed: ${result.stderr.trim()}`);
  }
  return result.stdout.trim();
}

function localBranchExists(repository: string, branch: string): boolean {
  const result = spawnSync(
    "git",
    ["-C", repository, "show-ref", "--verify", "--quiet", `refs/heads/${branch}`],
    { encoding: "utf8" },
  );
  if (result.error) throw result.error;
  if (result.status === 0) return true;
  if (result.status === 1) return false;
  throw new Error(`could not inspect local branch ${branch}: ${result.stderr.trim()}`);
}

async function pathExists(value: string): Promise<boolean> {
  try {
    await access(value);
    return true;
  } catch (error) {
    if ((error as { code?: string }).code === "ENOENT") return false;
    throw error;
  }
}

test("deletes a real clean Plot on the disposable Stem and captures local Git state", async ({ page }) => {
  const baseUrl = process.env.GREENHOUSE_QUALIFICATION_BASE_URL;
  const apiKey = process.env.GREENHOUSE_QUALIFICATION_API_KEY;
  const evidenceDir = path.resolve(
    process.env.GREENHOUSE_QUALIFICATION_EVIDENCE_DIR || "test-results/greenhouse-qualification",
  );
  test.skip(!baseUrl || !apiKey, "requires the disposable packaged Greenhouse fixture");

  await mkdir(evidenceDir, { recursive: true });
  const fixture = JSON.parse(
    await readFile(path.join(evidenceDir, "plot-delete-fixture.json"), "utf8"),
  ) as QualificationPlotFixture;
  expect(fixture.allocationRunId).toBeTruthy();
  expect(fixture.uniqueCommits).toBe(0);
  expect(fixture.workspaceExists).toBe(true);
  expect(fixture.branchExists).toBe(true);

  const workspaceExistsBefore = await pathExists(fixture.path);
  const branchExistsBefore = localBranchExists(fixture.repository, fixture.branch);
  const branchHeadBefore = gitText(fixture.repository, "rev-parse", "--verify", `refs/heads/${fixture.branch}^{commit}`);
  const remoteRefsBefore = gitText(fixture.repository, "for-each-ref", "--format=%(refname)", "refs/remotes")
    .split(/\r?\n/)
    .filter(Boolean);
  expect(workspaceExistsBefore).toBe(true);
  expect(branchExistsBefore).toBe(true);
  expect(branchHeadBefore).toBe(fixture.branchHead);

  await page.goto("/");
  await expect(page.getByRole("heading", { name: /OpenTendril.*Command Center/ })).toBeVisible();
  await page.getByLabel("Botanist key").fill(apiKey);
  await page.getByRole("button", { name: "Take root" }).click();
  await expect(page.getByRole("button", { name: "Uproot" })).toBeVisible();
  await page.getByRole("button", { name: "Plots", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Plots", exact: true, level: 1 })).toBeVisible();

  const plotRow = page.getByTestId(`inspect-run-workspace-${fixture.allocationRunId}`);
  await expect(plotRow).toBeVisible();
  await plotRow.click();
  const details = page.getByTestId("workspace-inspection-panel");
  await expect(details).toContainText(fixture.allocationRunId);
  await expect(details).toContainText(fixture.branch);
  await expect(details.getByTestId("begin-delete-workspace")).toBeEnabled();
  await details.getByTestId("begin-delete-workspace").click();
  await expect(page.getByTestId("workspace-confirm-checkbox")).toBeVisible();
  await expect(details).toContainText("owned local branch");
  await expect(details).toContainText("Fruit claims and remote branch references are not deleted");
  await page.getByTestId("workspace-confirm-checkbox").check();

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.screenshot({
    path: path.join(evidenceDir, "plots-actual-delete-confirmation-1440x900.png"),
    animations: "disabled",
  });

  let deleteRequestCount = 0;
  const deletePath = `/v1/lifecycle/run-workspaces/${fixture.allocationRunId}/abandon`;
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === deletePath) {
      deleteRequestCount += 1;
    }
  });
  const deleteResponsePromise = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === deletePath,
  );
  const deleteStartedAt = Date.now();
  await page.getByTestId("confirm-abandon-workspace").click();
  const deleteResponse = await deleteResponsePromise;
  const requestDuration = deleteResponse.request().timing().responseEnd;
  const duration = requestDuration >= 0 ? Math.round(requestDuration) : Date.now() - deleteStartedAt;
  const result = (await deleteResponse.json()) as {
    workspaceRemoved?: boolean;
    branchDeleted?: boolean;
    branchPreserved?: boolean;
    branchReason?: string;
  };
  expect(deleteResponse.status()).toBe(200);
  expect(result.workspaceRemoved).toBe(true);
  expect(result.branchDeleted).toBe(true);
  expect(result.branchPreserved).not.toBe(true);
  expect(deleteRequestCount).toBe(1);
  await expect(page.getByTestId("workspace-action-notice")).toBeVisible();
  await expect(plotRow).toHaveCount(0);

  const workspaceExistsAfter = await pathExists(fixture.path);
  const branchExistsAfter = localBranchExists(fixture.repository, fixture.branch);
  const remoteRefsAfter = gitText(fixture.repository, "for-each-ref", "--format=%(refname)", "refs/remotes")
    .split(/\r?\n/)
    .filter(Boolean);
  expect(workspaceExistsAfter).toBe(false);
  expect(branchExistsAfter).toBe(false);
  expect(remoteRefsAfter).toEqual(remoteRefsBefore);

  for (const viewport of [
    { name: "1440x900", width: 1440, height: 900 },
    { name: "2560x1200", width: 2560, height: 1200 },
    { name: "390x844", width: 390, height: 844 },
  ]) {
    await page.setViewportSize({ width: viewport.width, height: viewport.height });
    await page.screenshot({
      path: path.join(evidenceDir, `plots-actual-delete-complete-${viewport.name}.png`),
      animations: "disabled",
      fullPage: true,
    });
  }

  await writeFile(
    path.join(evidenceDir, "actual-plot-delete.json"),
    JSON.stringify(
      {
        operation: "Delete exact clean Plot against packaged disposable Stem",
        evidenceLayer: "live inspection and abandonment routes plus direct disposable Git state",
        allocationRunId: fixture.allocationRunId,
        repository: fixture.repository,
        branch: fixture.branch,
        baseCommit: fixture.baseCommit,
        branchHeadBefore,
        uniqueCommitsBefore: fixture.uniqueCommits,
        requestCount: deleteRequestCount,
        httpStatus: deleteResponse.status(),
        durationMs: duration >= 0 ? Math.round(duration) : null,
        workspaceRemoved: result.workspaceRemoved,
        branchDeleted: result.branchDeleted,
        branchPreserved: result.branchPreserved,
        branchReason: result.branchReason,
        workspaceExistsBefore,
        workspaceExistsAfter,
        localBranchExistsBefore: branchExistsBefore,
        localBranchExistsAfter: branchExistsAfter,
        remoteRefsBefore,
        remoteRefsAfter,
        remoteRefsUnchanged: JSON.stringify(remoteRefsBefore) === JSON.stringify(remoteRefsAfter),
      },
      null,
      2,
    ) + "\n",
    "utf8",
  );
});
