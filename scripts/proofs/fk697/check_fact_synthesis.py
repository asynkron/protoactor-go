"""Validate the saved compatibility synthesis without executing repository code."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-otel-compatibility-boundaries"
PARENTS = ["github-issue-851", "github-issue-1132"]
HORIZON = "2026-12-24T13:58:42Z"


def require(condition, message):
    """Reject a broken source-state contract with a bounded explanation."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence files inside this checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Parse saved JSON only."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Validate unique, labeled, resolving local evidence paths."""
    paths = []
    for entry in item["evidence"]:
        path = entry["path"]
        require(path.startswith(BASE) and entry["label"].strip(), "local labeled evidence")
        contained(path)
        paths.append(path)
    require(len(paths) == len(set(paths)), "unique evidence paths")
    return paths


def main():
    """Check hierarchy and compare retained statuses with original receipt rows."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "schema/identity")
    require(type(fact["level"]) is int and fact["level"] == 1, "level 1")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(PARENTS), "exact two distinct direct inputs")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)
    require("outcome" not in fact, "synthesis does not declare a runtime outcome")

    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})
    for identity in [IDENTITY] + PARENTS + ["github-pr-852"]:
        require(len(index.get(identity, [])) == 1, "unique resolving identity: " + identity)

    expected_paths = []
    expected_issues = []
    expected_pr = None
    selections = [("github-issues", "github-issue-851", 851, "2023"), ("github-issues", "github-issue-1132", 1132, "2024"), ("github-pull-requests", "github-pr-852", 852, "2023")]
    for source, identity, number, year in selections:
        raw_path = BASE + "facts/raw/" + source + "/" + identity + ".json"
        receipt_path = BASE + "evidence/" + source + "/" + source + "-" + year + "-20261224t135842z.json"
        raw, receipt = read(raw_path), read(receipt_path)
        require(raw == index[identity][0], "cited raw identity")
        require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed" and raw["kind"] == "observation", "raw observation")
        require(type(raw["level"]) is int and raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "adjacent terminal input")
        require(raw["source_type"] == receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt source/schema")
        require(citations(raw) == [receipt_path], "original receipt citation")
        require(raw["observation"]["observed_at"] == receipt["observed_at"] == HORIZON, "collection horizon")
        require(receipt["query"]["repository"] == raw["observation"]["repository"] == "asynkron/protoactor-go" and receipt["query"]["state"] == "all", "collection scope")
        rows = [row for row in receipt["data"] if row["number"] == number]
        require(len(rows) == 1, "unique selected receipt row")
        row, observation = rows[0], raw["observation"]
        fields = ["number", "state", "closed_at", "url"]
        fields += ["state_reason", "closure", "related_prs"] if source == "github-issues" else ["merged_at", "merge_commit_sha", "related_issues"]
        require(all(observation[field] == row[field] for field in fields), "raw status matches original row")
        if source == "github-issues":
            require(row["state"] == "closed" and row["state_reason"] == ("not_planned" if number == 851 else "completed") and row["closure"]["commit_sha"] is None, "retained issue status")
            expected_issues.append({"fact_id": identity, **{key: row[key] for key in ["number", "state", "state_reason", "closed_at", "closure"]}})
            if number == 851:
                require(row["related_prs"] == [{"basis": ["timeline_cross_reference"], "merged_at": None, "number": 852, "state": "closed"}], "contextual PR relationship")
        else:
            require(row["state"] == "closed" and row["merged_at"] is None and row["merge_commit_sha"] is None and observation["merged"] is False and observation["status"] == "closed_unmerged", "unmerged contextual PR")
            require(row["related_issues"] == [851], "related issue context")
            expected_pr = {"fact_id": identity, **{key: row[key] for key in ["number", "state", "closed_at", "merged_at", "merge_commit_sha", "related_issues"]}}
        expected_paths.extend([raw_path, receipt_path])
    require(fact["comparison"] == {"issues": expected_issues, "context_pr": expected_pr}, "published receipt-backed statuses")
    expected_paths += [BASE + "facts/synthesized/" + name for name in ["level-1-github-history-snapshot-status.json", "level-1-github-history-issue-closure-lineage.json", "level-2-telemetry-diagnostic-separation.json"]]
    require(set(citations(fact)) == set(expected_paths), "direct inputs, original receipts and bounded context cited")
    require(fact["input_provenance"] == {"publication_revision": "1043cc246474d406e35fc1075ffc1c956abe373c", "inspected_task_base": "60494bd86567c9d783b94e5ba14c8c81718c074d", "observed_at": HORIZON}, "saved provenance identities")
    print("PASS: fk697-fact-synthesis-source-state; unique identity; two distinct level-0 parents promoted once; resolving local citations; receipt-backed issue closures and unmerged contextual PR")


if __name__ == "__main__":
    main()
