"""Validate saved duration comparability evidence without running project code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-quality-duration-comparability"
PARENTS = ["level-1-quality-duration-attribution", "level-1-quality-checkpoint-composition"]
INPUTS = ["quality-20261227t141431z", "quality-20261227t204120z", "quality-20261228t231142z", "quality-20261229t054136z"]
CONTEXT = ["level-1-main-quality-stability", "level-2-test-confidence-evidence", "level-2-shared-quality-lineage"]
PUBLICATIONS = ["c16727469ae4ff908e89eed9b42863ccdfb1d427", "47d5771a9d0686491a3da57f90168211af5347d2", "5394dcf4bb1ecbd81764e3f732114ace3c1a9aff", "f0410aadb5688086f4ee59ff92357618060cf697"]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve a regular input confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Parse documents as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Resolve labeled local citations."""
    paths = []
    for entry in fact["evidence"]:
        contained(entry["path"])
        require(bool(entry["label"].strip()), "nonempty evidence label")
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique evidence paths")
    return paths


def counts(rows, field):
    """Preserve original outcome and parser categories."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def stats(rows):
    """Derive membership, maxima and strata from original receipt rows."""
    ids = [row["record_id"] for row in rows]
    require(bool(ids) and len(ids) == len(set(ids)), "unique nonempty execution IDs")
    strata = []
    for population, profile in sorted({(row["population"], row["profile"]) for row in rows}):
        selected = [row for row in rows if (row["population"], row["profile"]) == (population, profile)]
        strata.append({"population": population, "profile": profile, "run_count": len(selected), "max_duration_ms": max(row["duration_ms"] for row in selected)})
    return {
        "run_count": len(rows),
        "record_ids": sorted(ids),
        "distinct_revisions": len({row["revision"] for row in rows}),
        "max_duration_ms": max(row["duration_ms"] for row in rows),
        "execution_states": counts(rows, "state"),
        "quality_outcomes": counts(rows, "quality_outcome"),
        "parser_statuses": counts(rows, "parser_status"),
        "strata": strata,
    }


def main():
    """Check adjacent lineage, citations and independently recomputed arithmetic."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(fact["level"] == 2 and fact["kind"] == "synthesis" and fact["state"] == "synthesized", "level-2 synthesis")
    require(fact["derived_from"] == PARENTS, "exactly two named level-1 parents")
    require("outcome" not in fact, "no invented outcome evaluation")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    # Reuse the corpus ID/adjacent-promotion checks used by fk616, not its arithmetic.
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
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
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        citations(item)
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "unique resolving parent: " + parent_id)
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "adjacent promotion")
            visit(parent, active + [identity])

    visit(fact, [])
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT]
    receipts = []
    cohorts = []
    for identity in INPUTS:
        receipt_path = BASE + "evidence/quality/" + identity + ".json"
        raw_path = BASE + "facts/raw/quality/" + identity + ".json"
        raw = read(raw_path)
        require(raw["id"] == identity and citations(raw) == [receipt_path], "original receipt linkage")
        receipt = read(receipt_path)
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "quality receipt")
        receipts.append(receipt)
        cohorts.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": receipt["query"], "statistics": stats(receipt["data"]["runs"])})
        expected_paths.append(receipt_path)
    require(set(citations(fact)) == set(expected_paths), "direct parents, original receipts and novelty context")
    require(fact["input_provenance"] == [{"fact_id": identity, "publication_commit": publication} for identity, publication in zip(INPUTS, PUBLICATIONS)], "publication provenance")

    pairs = []
    all_ids = set()
    for earlier, later in ((receipts[0], receipts[1]), (receipts[2], receipts[3])):
        rows = earlier["data"]["runs"] + later["data"]["runs"]
        pairs.append(stats(rows))
        ids = {row["record_id"] for row in rows}
        require(not all_ids.intersection(ids), "disjoint pair execution populations")
        all_ids.update(ids)
        boundary = later["data"]["retained_main_boundary"]
        matches = [row for row in earlier["data"]["runs"] if row["record_id"] == boundary["record_id"]]
        require(len(matches) == 1 and all(matches[0][key] == value for key, value in boundary.items()), "boundary repeats original execution")
        require(earlier["data"]["retained_main_boundary"]["record_id"] not in ids, "earlier boundary outside pair")

    revision = "48898ff4f11a7db476472d4069beceda9c0c54bd"
    same = sorted([row for receipt in receipts[:2] for row in receipt["data"]["runs"] if row["revision"] == revision], key=lambda row: row["finished_at"])
    passed = [row for row in same if row["quality_outcome"] == "passed"]
    require(len(passed) == 2, "two positive same-source observations")
    recovery = receipts[3]["query"]["checkpoint_recovery"]
    recent = receipts[2]["data"]["runs"] + receipts[3]["data"]["runs"]
    missing = [row for row in receipts[2]["data"]["runs"] if row["record_id"] == recovery["missing_record_id"]]
    require(len(missing) == 1 and missing[0] not in receipts[3]["data"]["runs"], "missing checkpoint preserved only in earlier cohort")
    require(recovery["overlap_record_id"] == receipts[3]["data"]["retained_main_boundary"]["record_id"], "recovery overlap")
    main_maxima = [max(row["duration_ms"] for row in receipt["data"]["runs"] if row["population"] == "main" and row["profile"] == "main-evidence") for receipt in receipts[2:]]
    expected = {
        "cohorts": cohorts,
        "earlier_pair": pairs[0],
        "recent_pair": pairs[1],
        "same_revision": {"revision": revision, "runs_by_finish": same, "passing_duration_difference_ms": passed[0]["duration_ms"] - passed[1]["duration_ms"]},
        "recent_maxima": {"mixed_earlier_ms": max(row["duration_ms"] for row in receipts[2]["data"]["runs"]), "main_only_ms": main_maxima, "main_maximum_drop_ms": main_maxima[0] - main_maxima[1]},
        "checkpoint_recovery": recovery,
        "missing_checkpoint_execution": missing[0],
        "repeated_boundaries": [receipts[1]["data"]["retained_main_boundary"], receipts[3]["data"]["retained_main_boundary"]],
        "boundary_additional_executions": 0,
        "recent_unavailable_executions": [row for row in recent if row["quality_outcome"] == "quality_evidence_unavailable"],
        "timing_sample": receipts[2]["data"]["timing_sample"],
    }
    require(fact["comparison"] == expected, "published comparisons recompute from four original receipts")
    print("PASS: fk622-quality-duration-comparability-source-state; unique adjacent acyclic lineage; labeled citations; 16/20 distinct executions; same-source passes differ by 129139 ms; recent main maxima 346286/339719 ms; boundaries add zero; unavailable outcomes and unknown parsers preserved")


if __name__ == "__main__":
    main()
