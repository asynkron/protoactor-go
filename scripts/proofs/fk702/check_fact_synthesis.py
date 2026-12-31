"""Validate the remote-delivery synthesis using saved JSON and Markdown only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-remote-delivery-size-envelope-boundaries"
PARENTS = ["github-issue-1114", "github-issue-1327"]
HORIZON = "2026-12-24T13:58:42Z"
SOURCE_REVISION = "1abe3223ebd3065024939e54ef5f6f89ca2b0265"
ISSUE_KEYS = ("number", "url", "created_at", "updated_at", "closed_at", "state", "state_reason", "closure", "related_prs")
PR_KEYS = ("number", "url", "created_at", "updated_at", "closed_at", "state", "base_branch", "head_sha", "merge_commit_sha", "merged_at", "changed_files", "related_issues")
METADATA_AT_REVISION = BASE + "facts/synthesized/github-history-message-metadata-boundaries.md"
METADATA = BASE + "facts/synthesized/level-1-github-history-message-metadata-boundaries.json"
CONTEXT = [BASE + "facts/synthesized/level-1-rootcontext-envelope-issue-contrast.json", BASE + "github-history.md"]


def require(condition, message):
    """Reject an unsupported source-state claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular data files confined to the checkout."""
    require(isinstance(path, str) and path.startswith(BASE), "control-center input path")
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing file: " + path)
    return target


def read(path):
    """Parse data without importing or executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Require unique, labeled, resolving local evidence paths."""
    paths = []
    for entry in item["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "distinct evidence paths")
    return paths


def original(identity, source, year, number, keys):
    """Join one uniquely selected original receipt row to its raw observation."""
    raw_path = BASE + "facts/raw/" + source + "/" + identity + ".json"
    receipt_path = BASE + "evidence/" + source + "/" + source + "-" + year + "-20261224t135842z.json"
    raw = read(raw_path)
    receipt = read(receipt_path)
    require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "raw identity/schema")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "level-0 leaf")
    require(raw["kind"] == "observation" and raw["state"] == "observed" and raw["source_type"] == source, "raw source/state")
    require(citations(raw) == [receipt_path], "original receipt citation")
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt source/schema")
    require(receipt["observed_at"] == raw["observation"]["observed_at"] == HORIZON, "saved observation horizon")
    require(receipt["query"]["repository"] == raw["observation"]["repository"] == "asynkron/protoactor-go", "repository identity")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique selected receipt row")
    row = rows[0]
    selected = {key: row[key] for key in keys}
    require(all(raw["observation"][key] == value for key, value in selected.items()), "raw agrees with receipt fields")
    selected.update({"fact_id": identity, "receipt": receipt_path})
    return raw_path, receipt_path, raw, selected


def main():
    """Check adjacent lineage and recompute the published historical fields."""
    fact_path = BASE + "facts/synthesized/" + IDENTITY + ".json"
    fact = read(fact_path)
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] in ("synthesis", "comparison"), "fact state/kind")
    require(type(fact["level"]) is int and fact["level"] == 1, "one-level promotion")
    require(fact["derived_from"] == PARENTS and len(set(PARENTS)) == 2, "exact distinct direct parents")
    require("outcome" not in fact, "no execution outcome claim")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    # Only the three selected identities must resolve uniquely; this is not a corpus audit.
    identities = []
    for path in (ROOT / BASE / "facts").rglob("*.json"):
        identities.append(read(path.relative_to(ROOT).as_posix()).get("id"))
    for path in (ROOT / BASE / "facts").rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            identities.extend(re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE))
    for identity in [IDENTITY] + PARENTS:
        require(identities.count(identity) == 1, "unique resolving identity: " + identity)

    expected_paths = list(CONTEXT)
    issues = []
    for identity, year, number in ((PARENTS[0], "2024", 1114), (PARENTS[1], "2026", 1327)):
        raw_path, receipt_path, raw, selected = original(identity, "github-issues", year, number, ISSUE_KEYS)
        expected_paths.extend([raw_path, receipt_path])
        require(raw["level"] == fact["level"] - 1, "adjacent parent level")
        require(selected["state"] == "closed" and selected["state_reason"] == "completed", "positive issue completion evidence")
        require(selected["closure"]["commit_sha"] is None, "no closing commit recorded")
        require(raw["observation"]["status"] == "closed", "raw issue status")
        # Topic text is retained raw-fact interpretation, not original issue-body evidence.
        selected["saved_topic"] = raw["observation"]["topic"]
        issues.append(selected)
    require(issues[0]["related_prs"] == [], "no saved PR association for size report")
    require(issues[1]["related_prs"] == [{"basis": ["timeline_cross_reference", "pr_title"], "merged_at": "2026-12-23T00:37:46Z", "number": 1356, "state": "closed"}], "envelope PR relationship and basis")

    raw_path, receipt_path, raw, supporting_pr = original("github-pr-1356", "github-pull-requests", "2026", 1356, PR_KEYS)
    expected_paths.extend([raw_path, receipt_path])
    require(raw["observation"]["merged"] is True and raw["observation"]["status"] == "merged", "positive raw merge evidence")
    require(supporting_pr["state"] == "closed" and supporting_pr["base_branch"] == "dev", "closed PR targeting dev")
    require(supporting_pr["merged_at"] == "2026-12-23T00:37:46Z" and supporting_pr["merge_commit_sha"] == "d965557ede89e2ca2a5cb2453335406b95bf086f", "retained merge identity")
    require(supporting_pr["related_issues"] == [1327], "supporting PR relates to envelope issue")
    require(set(citations(fact)) == set(expected_paths) | {METADATA}, "direct parents and supporting citations")
    require(fact["comparison"] == {"observed_at": HORIZON, "issues": issues, "supporting_pr": supporting_pr}, "published receipt-field fidelity")
    require(fact["source_provenance"] == {"verified_at_revision": SOURCE_REVISION, "paths": sorted(expected_paths + [METADATA_AT_REVISION])}, "task-base source provenance")
    print("PASS: fk702-synthesis-lineage-receipt-fidelity; exact adjacent level-0 parents; contained citations; original issue completion, null closing commits, PR relationship basis and dev merge fields agree")


if __name__ == "__main__":
    main()
