"""Validate the cluster-readiness synthesis using saved JSON evidence only."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-cluster-readiness-evidence"
PARENTS = ["level-1-etcd-recovery-membership", "level-1-pubsub-review-boundaries"]
ANCESTRY = {
    IDENTITY: PARENTS,
    PARENTS[0]: ["github-issue-1083", "github-issue-1133", "github-pr-1405"],
    PARENTS[1]: ["github-issue-1007", "github-issue-1011"],
}
ISSUES = [1083, 1133, 1007, 1011]
HORIZON = "2026-12-24T13:58:42Z"
REPOSITORY = "asynkron/protoactor-go"


def require(condition, message):
    """Reject inconsistent source data with a useful bounded failure."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve an existing local input without following external citations."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Parse saved JSON as data, never importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def fact_path(identity):
    """Map the bounded lineage IDs to their canonical saved locations."""
    if identity.startswith("level-"):
        return BASE + "facts/synthesized/" + identity + ".json"
    source = "github-issues" if identity.startswith("github-issue-") else "github-pull-requests"
    return BASE + "facts/raw/" + source + "/" + identity + ".json"


def citations(fact):
    """Check every labeled citation in the selected ancestry."""
    paths = []
    for entry in fact["evidence"]:
        path = entry["path"]
        contained(path)
        require(bool(entry["label"].strip()), "citation label")
        paths.append(path)
    require(len(paths) == len(set(paths)), "unique citations: " + fact["id"])
    return paths


def visit(identity, stack):
    """Resolve exact parents and require acyclic, adjacent-level ancestry."""
    require(identity not in stack, "acyclic lineage: " + identity)
    fact = read(fact_path(identity))
    require(fact["id"] == identity and fact["schema_version"] == "fact.v2", "fact identity: " + identity)
    parents = fact.get("derived_from", [])
    require(parents == ANCESTRY.get(identity, []), "exact direct parents: " + identity)
    cited = citations(fact)
    if not parents:
        require(fact["level"] == 0 and fact["state"] == "observed" and fact["kind"] == "observation", "level-0 leaf: " + identity)
    else:
        require(fact["state"] == "synthesized", "synthesized ancestor: " + identity)
        for parent in parents:
            require(fact_path(parent) in cited, "cited direct parent: " + parent)
            ancestor = visit(parent, stack + [identity])
            require(ancestor["level"] == fact["level"] - 1, "adjacent lineage: " + parent)
    return fact


def saved_record(identity):
    """Join a raw fact to exactly one original receipt row."""
    raw = read(fact_path(identity))
    paths = citations(raw)
    require(len(paths) == 1, "one original receipt: " + identity)
    receipt = read(paths[0])
    source = raw["source_type"]
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt identity")
    observation = raw["observation"]
    require(observation["observed_at"] == receipt["observed_at"] == HORIZON, "shared observation horizon")
    require(observation["repository"] == receipt["query"]["repository"] == REPOSITORY, "repository provenance")
    number = int(identity.split("-")[-1])
    require(observation["number"] == number, "source number: " + identity)
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique receipt record: " + identity)
    return observation, rows[0], paths[0]


def main():
    """Independently recompute published historical claims from saved records."""
    fact = visit(IDENTITY, [])
    require(fact["level"] == 2 and fact["kind"] == "synthesis", "level-2 synthesis")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    issues = []
    receipts = []
    for number in ISSUES:
        identity = "github-issue-" + str(number)
        observation, record, receipt_path = saved_record(identity)
        fields = ("number", "state", "state_reason", "closed_at", "related_prs")
        require(all(observation[field] == record[field] for field in fields), "issue receipt agreement: " + identity)
        require(observation["closure"] == record["closure"], "closure receipt agreement: " + identity)
        require(observation["status"] == record["state"] == "closed" and record["state_reason"] == "completed", "contrary completed status")
        issues.append({"fact_id": identity, **{field: record[field] for field in fields}, "closure_commit_sha": record["closure"]["commit_sha"]})
        receipts.append(receipt_path)
    observation, record, receipt_path = saved_record("github-pr-1405")
    fields = ("number", "state", "base_branch", "merged_at", "merge_commit_sha", "related_issues")
    require(all(observation[field] == record[field] for field in fields), "PR receipt agreement")
    require(observation["merged"] is True and observation["status"] == "merged" and record["state"] == "closed", "merged contrary evidence")
    require(record["base_branch"] == "dev" and record["merged_at"] == "2026-12-23T20:18:26Z", "retained merge target and time")
    require(record["related_issues"] == [1133], "PR 1405 relates to issue 1133")
    require([pr["number"] for pr in issues[1]["related_prs"]] == [1405], "issue 1133 references PR 1405")
    expected = {
        "observed_at": HORIZON,
        "repository": REPOSITORY,
        "issues": issues,
        "pull_request": {"fact_id": "github-pr-1405", **{field: record[field] for field in fields}},
    }
    require(fact["retained_history"] == expected, "published structured history agrees with original receipts")
    required = [fact_path(identity) for identity in PARENTS]
    required += [fact_path("github-issue-" + str(number)) for number in ISSUES]
    required += [fact_path("github-pr-1405"), BASE + "github-history.md", receipt_path] + receipts
    require(set(required) == set(citations(fact)), "parents, ancestry, receipts and collection scope citations")
    print("PASS: fk605-cluster-readiness-synthesis-source-state; two level-1 parents; five level-0 ancestors; acyclic adjacent lineage; resolving citations; historical receipt agreement")


if __name__ == "__main__":
    main()
