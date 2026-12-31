"""Validate the concurrency comparison's saved lineage and receipt fidelity."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-actor-concurrency-review-boundaries"
PARENTS = ["github-issue-1139", "github-issue-1145"]
HORIZON = "2026-12-24T13:58:42Z"
PUBLICATION = "1043cc246474d406e35fc1075ffc1c956abe373c"
REVISION = "07be202c12aa242a7df85e4d89183c4ae814323b"
ISSUE_RECEIPT = BASE + "evidence/github-issues/github-issues-2025-20261224t135842z.json"
PR_RECEIPT = BASE + "evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json"
BLOBS = {
    BASE + "facts/raw/github-issues/github-issue-1139.json": "ce8d527aab66c731c5a9cd59e436b80ef5ad8892",
    BASE + "facts/raw/github-issues/github-issue-1145.json": "057855d1169ab7ae1d788f58f603ab4da8dc8f72",
    ISSUE_RECEIPT: "891454c024d796054a657730445f316dc08b621d",
    BASE + "facts/raw/github-pull-requests/github-pr-1354.json": "9d2143393aef42b415c0e6f5a6391699cb1927ce",
    BASE + "facts/raw/github-pull-requests/github-pr-1389.json": "86121ac59440c6f7522e915ec2e40711ad3d9868",
    PR_RECEIPT: "8f49557a9273e4888fbec977f3cd434484548dc4",
}
CONTEXT = [
    BASE + "github-history.md",
    BASE + "facts/synthesized/level-1-github-history-snapshot-status.json",
    BASE + "facts/synthesized/level-1-github-history-issue-closure-lineage.json",
]


def require(condition, message):
    """Reject an unsupported serialized claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained evidence: " + path)
    return target


def read(path):
    """Read saved JSON as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Require unique labeled citations that resolve."""
    paths = []
    for entry in item["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def receipt(path, source):
    """Check receipt identity and original observation horizon."""
    item = read(path)
    require(item["source"] == source and item["schema_version"] == source + ".v1", "receipt kind")
    require(item["observed_at"] == HORIZON, "receipt horizon")
    require(item["query"]["repository"] == "asynkron/protoactor-go", "receipt repository")
    return item


def observation(identity, folder, number, original, receipt_path, index):
    """Compare a unique raw observation with the original selected receipt row."""
    path = BASE + "facts/raw/" + folder + "/" + identity + ".json"
    require(index.get(identity) == [path], "unique resolving identity: " + identity)
    raw = read(path)
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "raw schema/state")
    require(raw["kind"] == "observation" and raw["source_type"] == folder, "raw kind/source")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "direct level-0 observation")
    require(citations(raw) == [receipt_path], "original receipt citation")
    rows = [row for row in original["data"] if row["number"] == number]
    require(len(rows) == 1, "unique original row")
    row = rows[0]
    observed = raw["observation"]
    fields = ["number", "url", "state", "created_at", "updated_at", "closed_at"]
    if folder == "github-issues":
        fields += ["state_reason", "closure", "related_prs"]
        require(bool(observed["topic"].strip()) and observed["status"] == row["state"], "saved topic/status")
    else:
        fields += ["base_branch", "changed_files", "head_sha", "merge_commit_sha", "merged_at", "related_issues"]
        require(observed["merged"] == (row["merged_at"] is not None), "merge status")
        require(observed["status"] == ("merged" if row["merged_at"] else row["state"]), "PR status")
    require(all(observed[field] == row[field] for field in fields), "original status/relationship fidelity: " + identity)
    require(observed["observed_at"] == HORIZON and observed["repository"] == original["query"]["repository"], "observation scope")
    return {"fact_id": identity, "observation": observed}


def main():
    """Validate metadata, adjacent lineage, citations and saved projections."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "fact state/kind")
    require(type(fact["level"]) is int and fact["level"] == 1, "adjacent synthesis level")
    require(fact["derived_from"] == PARENTS and len(set(PARENTS)) == 2, "exact distinct direct parents")
    require("outcome" not in fact, "omit outcome")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    index = {}
    wanted = PARENTS + [IDENTITY, "github-pr-1354", "github-pr-1389"]
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        identity = json.loads(path.read_text(encoding="utf-8")).get("id")
        if identity in wanted:
            index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if identity in wanted:
                    index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    require(index.get(IDENTITY) == [BASE + "facts/synthesized/" + IDENTITY + ".json"], "unique synthesis identity")
    issues = receipt(ISSUE_RECEIPT, "github-issues")
    prs = receipt(PR_RECEIPT, "github-pull-requests")
    expected_issues = [observation("github-issue-" + str(n), "github-issues", n, issues, ISSUE_RECEIPT, index) for n in (1139, 1145)]
    expected_prs = [observation("github-pr-" + str(n), "github-pull-requests", n, prs, PR_RECEIPT, index) for n in (1354, 1389)]
    expected = {
        "observed_at": HORIZON,
        "issue_query": issues["query"],
        "issue_limitations": issues["limitations"],
        "pr_query": prs["query"],
        "pr_limitations": prs["limitations"],
        "issues": expected_issues,
        "supporting_prs": expected_prs,
    }
    require(fact["comparison"] == expected, "published projections equal saved sources and original receipts")
    require(set(citations(fact)) == set(BLOBS) | set(CONTEXT), "complete cited inputs and context")
    require(fact["input_provenance"] == {"publication_commit": PUBLICATION, "verified_at_revision": REVISION, "git_blobs": BLOBS}, "inspected immutable provenance")
    print("PASS: fk720-synthesis-lineage-evidence-fidelity; unique adjacent parents; resolving citations; original issue and supporting PR receipt fidelity")


if __name__ == "__main__":
    main()
