"""Recompute the saved quality cohort comparison without executing project code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-quality-checkpoint-composition"
PARENTS = ["quality-20261228t231142z", "quality-20261229t054136z"]
PUBLICATIONS = [
    "5394dcf4bb1ecbd81764e3f732114ace3c1a9aff",
    "f0410aadb5688086f4ee59ff92357618060cf697",
]
CONTEXT = [
    BASE + "facts/synthesized/level-1-quality-duration-attribution.json",
    BASE + "facts/synthesized/level-1-main-quality-stability.json",
    BASE + "facts/synthesized/level-2-shared-quality-lineage.json",
]


def require(condition, message):
    """Reject claims not supported by the saved source documents."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve a regular input confined to this checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON as data, never import repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check labeled evidence paths without fetching external resources."""
    paths = []
    for entry in fact["evidence"]:
        contained(entry["path"])
        require(bool(entry["label"].strip()), "nonempty evidence label")
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique evidence paths")
    return paths


def counts(rows, field):
    """Count original row values without interpreting unknown outcomes."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def stats(rows):
    """Compute execution and population/profile strata directly from receipt rows."""
    ids = [row["record_id"] for row in rows]
    require(len(ids) == len(set(ids)) and bool(ids), "nonempty unique execution IDs")
    strata = []
    for population, profile in sorted({(row["population"], row["profile"]) for row in rows}):
        selected = [row for row in rows if (row["population"], row["profile"]) == (population, profile)]
        strata.append({
            "population": population,
            "profile": profile,
            "run_count": len(selected),
            "record_ids": sorted(row["record_id"] for row in selected),
            "max_duration_ms": max(row["duration_ms"] for row in selected),
        })
    maximum = max(row["duration_ms"] for row in rows)
    return {
        "run_count": len(rows),
        "record_ids": sorted(ids),
        "measured_revisions": sorted({row["revision"] for row in rows}),
        "max_duration_ms": maximum,
        "max_duration_record_ids": sorted(row["record_id"] for row in rows if row["duration_ms"] == maximum),
        "execution_states": counts(rows, "state"),
        "quality_outcomes": counts(rows, "quality_outcome"),
        "parser_statuses": counts(rows, "parser_status"),
        "strata": strata,
    }


def main():
    """Validate adjacent acyclic lineage, citations and independent arithmetic."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison" and fact["level"] == 1, "level-1 comparison")
    require("outcome" not in fact, "no invented outcome evaluation")
    require(fact["derived_from"] == PARENTS, "exactly two named distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    # Resolve IDs across the saved corpus; only direct lineage is traversed.
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
    # Legacy Markdown facts also participate in the ID namespace.
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            frontmatter = text.split("---", 2)[1]
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", frontmatter, re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})

    def visit(item, active):
        identity = item["id"]
        require(identity not in active, "acyclic lineage")
        require(len(index.get(identity, [])) == 1, "unique resolving ID: " + identity)
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct IDs")
        if item["level"] == 0:
            require(not parents, "level-0 leaf")
        else:
            require(len(parents) >= 2, "at least two same-level inputs")
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "unique resolving parent: " + parent_id)
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "exactly one promotion")
            visit(parent, active + [identity])

    visit(fact, [])
    expected_paths = list(CONTEXT)
    cohorts = []
    receipts = []
    provenance = []
    for identity, publication in zip(PARENTS, PUBLICATIONS):
        raw_path = BASE + "facts/raw/quality/" + identity + ".json"
        receipt_path = BASE + "evidence/quality/" + identity + ".json"
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "direct fact identity")
        require(raw["level"] == 0 and raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "quality", "observed quality parent")
        require(citations(raw) == [receipt_path], "original receipt linkage")
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "original quality receipt")
        rows = receipt["data"]["runs"]
        computed = stats(rows)
        observation = raw["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "observation time")
        require(observation["run_count"] == computed["run_count"], "raw run count")
        require(observation["outcomes"] == computed["quality_outcomes"], "raw quality outcomes")
        require(observation["longest_run_ms"] == computed["max_duration_ms"] and observation["longest_run_record_id"] in computed["max_duration_record_ids"], "raw maximum")
        require(observation["parsed_runs"] == sum(row["parser_status"] == "parsed" for row in rows), "raw parser count")
        require(observation["failed_cases"] is None, "unavailable parsed failures remain unknown")
        cohorts.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": receipt["query"], "statistics": computed})
        provenance.append({"fact_id": identity, "publication_commit": publication})
        expected_paths.extend([raw_path, receipt_path])
        receipts.append(receipt)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, original receipts and bounded novelty context")
    require(fact["input_provenance"] == provenance, "publication identities separate from measured revisions")
    earlier, later = receipts
    by_id = {}
    for receipt in receipts:
        for row in receipt["data"]["runs"]:
            identity = row["record_id"]
            require(identity not in by_id or by_id[identity] == row, "consistent shared execution identity")
            by_id[identity] = row
    recovery = later["query"]["checkpoint_recovery"]
    missing = recovery["missing_record_id"]
    overlap = recovery["overlap_record_id"]
    require(missing in {row["record_id"] for row in earlier["data"]["runs"]}, "missing checkpoint retained in earlier cohort")
    require(missing not in {row["record_id"] for row in later["data"]["runs"]}, "missing checkpoint not counted as later run")
    boundary = later["data"]["retained_main_boundary"]
    require(boundary["record_id"] == overlap, "recovery overlap identity")
    matches = [row for row in earlier["data"]["runs"] if row["record_id"] == overlap]
    require(len(matches) == 1 and all(matches[0][key] == value for key, value in boundary.items()), "boundary matches earlier execution, revision, time and duration")
    require(earlier["data"]["retained_main_boundary"]["record_id"] not in by_id, "earlier boundary outside incremental cohorts")
    expected = {
        "cohorts": cohorts,
        "union": stats(list(by_id.values())),
        "checkpoint_recovery": recovery,
        "missing_checkpoint_execution": by_id[missing],
        "repeated_boundary": boundary,
        "boundary_additional_executions": 0,
        "earlier_boundary": earlier["data"]["retained_main_boundary"],
        "unavailable_quality_executions": sorted([row for row in by_id.values() if row["quality_outcome"] == "quality_evidence_unavailable"], key=lambda row: row["record_id"]),
        "timing_sample": earlier["data"]["timing_sample"],
    }
    require(fact["comparison"] == expected, "published cohort, strata, maximum, recovery and deduplication claims")
    print("PASS: fk616-quality-cohort-lineage; adjacent acyclic unique lineage; resolving citations; cohorts 11/9; 20 distinct executions; recovered boundary adds zero; population/profile maxima and evidence availability match original receipts")


if __name__ == "__main__":
    main()
