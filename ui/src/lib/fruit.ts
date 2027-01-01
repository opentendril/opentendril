import type { FruitInventory, FruitInventoryItem, PhytomerObservation, SeedRun } from "./types";

// Fruit exists for review only when the Stem reported both branch and commit.
export function seedReportsFruitProvenance(run?: SeedRun | null): boolean {
  return Boolean(run?.branch?.trim() && run?.commit?.trim());
}

// Match Seed Fruit by Stem identity. Phytomer id is a consistency check when
// both sides recorded one. Review state is copied from the inventory item.
export function matchingSeedFruit(
  inventory: FruitInventory | null | undefined,
  run?: SeedRun | null,
): FruitInventoryItem | null {
  const handle = run?.handle?.trim() ?? "";
  if (!inventory || !handle) return null;
  const phytomerId = run?.phytomerId?.trim() ?? "";
  const matches = (inventory.items ?? []).filter((item) => {
    if (item.producerKind !== "seed") return false;
    if (item.producerIdentity !== handle) return false;
    if (phytomerId && item.phytomerId && item.phytomerId !== phytomerId) return false;
    return true;
  });
  return matches.length === 1 ? matches[0] : null;
}

export interface SeedGitEvidence {
  repository: string;
  branch: string;
  commit: string;
  repositoryUrl: string | null;
  branchUrl: string | null;
  commitUrl: string | null;
  pullRequestUrl: string | null;
  conflicting: boolean;
  note: string;
}

function githubRepository(value: string): { identity: string; url: string } | null {
  const raw = value.trim();
  if (!raw) return null;
  let owner = "";
  let repository = "";

  if (raw.startsWith("https://")) {
    let parsed: URL;
    try {
      parsed = new URL(raw);
    } catch {
      return null;
    }
    if (
      parsed.protocol !== "https:" ||
      parsed.hostname.toLowerCase() !== "github.com" ||
      parsed.username ||
      parsed.password ||
      parsed.port ||
      parsed.search ||
      parsed.hash ||
      parsed.pathname.includes("%")
    ) {
      return null;
    }
    const parts = parsed.pathname.split("/").filter(Boolean);
    if (parts.length !== 2) return null;
    [owner, repository] = parts;
  } else {
    const parts = raw.replace(/\.git$/i, "").split("/");
    if (parts.length !== 2) return null;
    [owner, repository] = parts;
  }

  const segmentIsSafe = (segment: string) =>
    /^[A-Za-z0-9_.-]+$/.test(segment) && segment !== "." && segment !== "..";
  if (!segmentIsSafe(owner) || !segmentIsSafe(repository)) return null;
  return {
    identity: `${owner.toLowerCase()}/${repository.toLowerCase()}`,
    url: `https://github.com/${owner}/${repository}`,
  };
}

function safeBranch(value: string): string | null {
  const branch = value.trim();
  if (
    !branch ||
    branch.length > 255 ||
    !/^[A-Za-z0-9._/-]+$/.test(branch) ||
    branch.startsWith("/") ||
    branch.endsWith("/") ||
    branch.includes("//") ||
    branch.includes("..") ||
    branch.includes("@{") ||
    branch.endsWith(".") ||
    branch.endsWith(".lock")
  ) {
    return null;
  }
  return branch;
}

function safeCommit(value: string): string | null {
  const commit = value.trim();
  return /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/i.test(commit) ? commit : null;
}

export function seedGitEvidence(
  run?: Pick<SeedRun, "fruitRepository" | "branch" | "commit"> | null,
  observation?: Pick<PhytomerObservation, "branch" | "commit"> | null,
  fruit?: FruitInventoryItem | null,
): SeedGitEvidence {
  const repositoryValues = [run?.fruitRepository, fruit?.repository]
    .map((value) => value?.trim() ?? "")
    .filter(Boolean);
  const repositories = repositoryValues.map(githubRepository);
  const validRepositoryIds = new Set(
    repositories.flatMap((repository) => (repository ? [repository.identity] : [])),
  );
  const hasInvalidRepository = repositories.some((repository) => repository === null);

  const branchValues = [observation?.branch, run?.branch, fruit?.branch]
    .map((value) => value?.trim() ?? "")
    .filter(Boolean);
  const commitValues = [observation?.commit, run?.commit, fruit?.commit]
    .map((value) => value?.trim() ?? "")
    .filter(Boolean);
  const branchConflict = new Set(branchValues).size > 1;
  const commitConflict = new Set(commitValues.map((value) => value.toLowerCase())).size > 1;
  const repositoryConflict =
    validRepositoryIds.size > 1 || (hasInvalidRepository && validRepositoryIds.size > 0);
  const conflicting = repositoryConflict || branchConflict || commitConflict;

  const repository = repositoryValues[0] ?? "";
  const branch = branchValues[0] ?? "";
  const commit = commitValues[0] ?? "";
  const repositoryUrl =
    !conflicting && repositories.length > 0 && !hasInvalidRepository
      ? repositories[0]?.url ?? null
      : null;
  const branchName = safeBranch(branch);
  const exactCommit = safeCommit(commit);
  const branchUrl =
    repositoryUrl && branchName
      ? `${repositoryUrl}/tree/${branchName.split("/").map(encodeURIComponent).join("/")}`
      : null;
  const commitUrl = repositoryUrl && exactCommit ? `${repositoryUrl}/commit/${exactCommit}` : null;
  const pullRequest =
    typeof fruit?.pullRequest === "number" &&
    Number.isSafeInteger(fruit.pullRequest) &&
    fruit.pullRequest > 0
      ? fruit.pullRequest
      : null;
  const pullRequestUrl =
    !conflicting && repositoryUrl && pullRequest
      ? `${repositoryUrl}/pull/${pullRequest}`
      : null;

  let note = "";
  if (conflicting) {
    note = "Captured Git provenance conflicts; direct links are withheld.";
  } else if (repositoryValues.length > 0 && !repositoryUrl) {
    note = "The captured repository is not a safe GitHub identity; direct links are withheld.";
  } else if ((branch && !branchUrl) || (commit && !commitUrl)) {
    note = "A branch or exact commit link could not be resolved from the captured evidence.";
  }

  return {
    repository,
    branch,
    commit,
    repositoryUrl,
    branchUrl,
    commitUrl,
    pullRequestUrl,
    conflicting,
    note,
  };
}
