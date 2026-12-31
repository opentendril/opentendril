import { matchingSeedFruit, seedGitEvidence } from "../lib/fruit";
import type { PhytomerObservation, SeedRun } from "../lib/types";
import { useStem } from "../state/store";

export function FruitResult({
  run,
  observation,
  showCapturedContent = true,
  onOpenFruit,
}: {
  run?: SeedRun;
  observation?: PhytomerObservation;
  showCapturedContent?: boolean;
  onOpenFruit?: (fruitId: string) => void;
}) {
  const inventory = useStem((s) => s.fruitInventory);
  const fruitStatus = useStem((s) => s.fruitStatus);
  const fruitError = useStem((s) => s.fruitError);

  const status = observation?.status || run?.status || "";
  const executionOutcome = observation?.executionOutcome ?? run?.executionOutcome ?? "";
  const verificationOutcome = observation?.verificationOutcome ?? run?.verificationOutcome ?? "";
  const candidateMatch = matchingSeedFruit(inventory, run);
  const gitEvidence = seedGitEvidence(run, observation, candidateMatch);
  const match = gitEvidence.conflicting ? null : candidateMatch;
  const branch = gitEvidence.branch;
  const commit = gitEvidence.commit;
  const repository = gitEvidence.repository;
  const hasProvenance = Boolean(repository || branch || commit || match?.pullRequest);
  const publication = observation?.publicationDiagnostic ?? run?.publicationDiagnostic;

  return (
    <section className="fruit-result" data-testid="fruit-result">
      <h3>Reported facts</h3>
      <div className="fact-grid">
        <div className="fact">
          <div className="k">Seed lifecycle status</div>
          <div className="v" data-testid="fruit-status">
            {status || "unknown"}
          </div>
        </div>
        <div className="fact">
          <div className="k">Execution outcome</div>
          <div className="v" data-testid="fruit-execution-outcome">
            {executionOutcome || "Unknown (historical or not reported)"}
          </div>
        </div>
        <div className="fact">
          <div className="k">Verification outcome</div>
          <div className="v" data-testid="verification-result">
            {verificationOutcome || "Unknown (historical or not reported)"}
          </div>
        </div>
      </div>

      {publication ? (
        <div className="publication-diagnostic" data-testid="publication-diagnostic">
          <h4>Publication diagnostic</h4>
          <div className="fact-grid">
            <div className="fact">
              <div className="k">Failure category</div>
              <div className="v">{publication.failureCategory}</div>
            </div>
            <div className="fact">
              <div className="k">Execution status</div>
              <div className="v">{publication.executionStatus}</div>
            </div>
            <div className="fact">
              <div className="k">Phase</div>
              <div className="v">{publication.phase}</div>
            </div>
            <div className="fact">
              <div className="k">Outcome</div>
              <div className="v">{publication.outcome}</div>
            </div>
            <div className="fact">
              <div className="k">Retry</div>
              <div className="v">{publication.retrySafe ? "retry safe" : "not retry safe"}</div>
            </div>
          </div>
          {publication.message ? <p>{publication.message}</p> : null}
          {publication.requestId ? (
            <p className="technical-id">Request {publication.requestId}</p>
          ) : null}
        </div>
      ) : null}

      {hasProvenance ? (
        <div data-testid="fruit-provenance">
          <div className="fact-grid">
            {repository ? (
              <div className="fact">
                <div className="k">Repository</div>
                <div className="v" data-testid="fruit-repository" title={repository}>
                  {repository}
                </div>
              </div>
            ) : null}
            <div className="fact">
              <div className="k">Branch</div>
              <div className="v" data-testid="fruit-branch" title={branch}>
                {branch}
              </div>
            </div>
            <div className="fact">
              <div className="k">Commit</div>
              <div className="v" data-testid="fruit-commit" title={commit}>
                {commit}
              </div>
            </div>
            <div className="fruit-git-links" data-testid="fruit-git-links">
              {gitEvidence.repositoryUrl ? (
                <a href={gitEvidence.repositoryUrl} target="_blank" rel="noopener noreferrer">
                  Repository ↗
                </a>
              ) : null}
              {gitEvidence.branchUrl ? (
                <a href={gitEvidence.branchUrl} target="_blank" rel="noopener noreferrer">
                  Branch ↗
                </a>
              ) : null}
              {gitEvidence.commitUrl ? (
                <a href={gitEvidence.commitUrl} target="_blank" rel="noopener noreferrer">
                  Exact commit ↗
                </a>
              ) : null}
              {gitEvidence.pullRequestUrl ? (
                <a href={gitEvidence.pullRequestUrl} target="_blank" rel="noopener noreferrer">
                  Open pull request #{match?.pullRequest} ↗
                </a>
              ) : null}
              {gitEvidence.note ? <p data-testid="fruit-git-links-note">{gitEvidence.note}</p> : null}
            </div>
            {run?.fruitPublicationState ? (
              <div className="fact">
                <div className="k">Publication state</div>
                <div className="v" data-testid="fruit-publication-state">
                  {run.fruitPublicationState}
                </div>
              </div>
            ) : null}
          </div>
          {fruitStatus === "ready" ? (
            <div className="review-state">
              <div className="k">Review state</div>
              <div data-testid="fruit-review-state">
                {match
                  ? match.reviewState
                  : "Fruit inventory did not return one matching Seed record."}
              </div>
              {match?.unknownReason ? (
                <div data-testid="fruit-unknown-reason">{match.unknownReason}</div>
              ) : null}
              {match?.pullRequest ? (
                <div data-testid="fruit-pull-request">Pull request {match.pullRequest}</div>
              ) : null}
              {match?.disposition ? (
                <div data-testid="fruit-disposition">Disposition: {match.disposition}</div>
              ) : null}
              {match?.visibility ? (
                <div data-testid="fruit-visibility">Visibility: {match.visibility}</div>
              ) : null}
              {match?.fruitId && onOpenFruit ? (
                <button
                  type="button"
                  className="btn-quiet"
                  data-testid="open-associated-fruit"
                  onClick={() => {
                    if (match?.fruitId) onOpenFruit?.(match.fruitId);
                  }}
                >
                  Open exact Fruit inventory entry
                </button>
              ) : null}
            </div>
          ) : fruitStatus === "error" ? (
            <p className="chat-error" data-testid="fruit-review-state">
              Fruit inventory could not be read{fruitError ? `: ${fruitError}` : "."}
            </p>
          ) : (
            <p data-testid="fruit-review-state">Reading Fruit inventory.</p>
          )}
        </div>
      ) : (
        <p data-testid="fruit-absent">
          Stem did not report Fruit provenance.
        </p>
      )}

      {showCapturedContent ? (
        <div className="fruit-captured-content">
          {run?.diff !== undefined ? (
            <details data-testid="seed-diff">
              <summary>Unified diff</summary>
              <pre className="log-block">{run.diff || "Captured diff is empty."}</pre>
            </details>
          ) : (
            <p data-testid="seed-diff-unavailable">Unified diff evidence was not captured.</p>
          )}
          {run?.logs !== undefined ? (
            <details data-testid="seed-logs">
              <summary>Seed logs</summary>
              <pre className="log-block">{run.logs || "Captured Seed logs are empty."}</pre>
            </details>
          ) : (
            <p data-testid="seed-logs-unavailable">Seed log evidence was not captured.</p>
          )}
        </div>
      ) : null}
    </section>
  );
}
