"""Validate the same-source comparison against saved quality receipts only."""

import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-classified-failure-later-same-source-pass"
PARENTS = ["quality-20261231t204200z", "quality-20270101t030251z"]
CONTEXT = ["level-1-quality-outcome-parser-separation", "level-2-quality-diagnostic-selection", "level-1-main-quality-stability"]


def require(condition, message):
    """Reject a missing or unsupported source-state claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing source citations within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Read saved JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check labeled, unique, contained evidence citations."""
    paths = []
    for entry in fact["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "distinct citations")
    return paths


def main():
    """Reconstruct lineage, chronology and accounting from original receipts."""
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        node = read(relative)
        if "id" in node:
            index.setdefault(node["id"], []).append((relative, node))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((path.relative_to(ROOT).as_posix(), {}))

    def resolve(identity):
        require(len(index.get(identity, [])) == 1, "unique identity: " + identity)
        return index[identity][0]

    path, fact = resolve(IDENTITY)
    require(path == BASE + "facts/synthesized/" + IDENTITY + ".json", "filename/identity")
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "schema/state")
    require(type(fact["level"]) is int and fact["level"] == 1 and fact["kind"] == "comparison", "level/kind")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(PARENTS), "exact distinct direct inputs")
    required_paths = set()
    collections = []
    receipts = []
    runs = {}
    for identity in PARENTS:
        raw_path, raw = resolve(identity)
        required_paths.add(raw_path)
        require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed" and raw["source_type"] == "quality", "quality input")
        require(type(raw["level"]) is int and raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "adjacent leaf level")
        receipt_path = BASE + "evidence/quality/" + identity + ".json"
        require(citations(raw) == [receipt_path], "original linked receipt")
        required_paths.add(receipt_path)
        receipt = read(receipt_path)
        receipts.append(receipt)
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "receipt kind")
        rows = receipt["data"]["runs"]
        ids = [row["record_id"] for row in rows]
        require(len(ids) == len(set(ids)) and not set(ids).intersection(runs), "distinct cohort executions")
        outcomes = {}
        for row in rows:
            runs[row["record_id"]] = row
            outcomes[row["quality_outcome"]] = outcomes.get(row["quality_outcome"], 0) + 1
        observation = raw["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "collection time")
        require(observation["run_count"] == len(rows) and observation["outcomes"] == outcomes, "raw cohort accounting")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "absent parsed results")
        require(all(row["parser_status"] == "unknown" for row in rows) and receipt["data"]["failure_signatures"] == [], "unknown detail availability")
        require(receipt["query"]["days"] == 3 and receipt["query"]["limit"] == 50 and receipt["query"]["has_more"] is False, "retained query bounds")
        collections.append({"fact_id": identity, "observed_at": receipt["observed_at"], "record_ids": sorted(ids)})

    revision = "acc014d4a2fb9378794d5e6862da48f71656a29b"
    selected = sorted([row for row in runs.values() if row["revision"] == revision], key=lambda row: row["finished_at"])
    require([row["record_id"] for row in selected] == [13896, 13898], "same-source chronology")
    require([row["quality_outcome"] for row in selected] == ["real_verification_failure", "passed"], "failure then pass")
    require([row["state"] for row in selected] == ["fail", "pass"], "separate execution states")
    require(all(row["population"] == "main" and row["profile"] == "main-evidence" for row in selected), "main evidence population/profile")
    require(selected[0]["finished_at"] == "2026-12-31T20:37:46.776421Z" and selected[1]["finished_at"] == "2026-12-31T20:44:46.566538Z", "original execution finishes")
    require(selected[0]["finished_at"] < receipts[0]["observed_at"] < selected[1]["finished_at"] < receipts[1]["observed_at"], "finish versus collection chronology")
    boundary = receipts[1]["data"]["retained_main_boundary"]
    require(boundary == {key: selected[0][key] for key in ("record_id", "revision", "finished_at", "duration_ms")}, "repeated boundary identity")
    earlier_boundary = receipts[0]["data"]["retained_main_boundary"]["record_id"]
    require(earlier_boundary == 13854 and earlier_boundary not in runs, "earlier boundary excluded")
    outcomes = {}
    for row in runs.values():
        outcomes[row["quality_outcome"]] = outcomes.get(row["quality_outcome"], 0) + 1
    expected = {
        "collections": collections,
        "distinct_executions": len(runs),
        "quality_outcomes": outcomes,
        "runs_by_finish": selected,
        "boundary_accounting": {"repeated_execution_id": boundary["record_id"], "additional_executions": 0, "excluded_earlier_boundary_id": earlier_boundary},
    }
    require(fact["comparison"] == expected, "receipt-faithful chronology and deduplicated accounting")
    for identity in CONTEXT:
        context_path, node = resolve(identity)
        require(node["state"] == "synthesized", "supporting synthesis")
        required_paths.add(context_path)
    require(set(citations(fact)) == required_paths, "direct inputs, original receipts and supporting context cited separately")
    print("PASS: fk796; two adjacent inputs; original same-source failure/pass chronology; ten distinct executions; repeated boundary adds zero; contained citations")


if __name__ == "__main__":
    main()
