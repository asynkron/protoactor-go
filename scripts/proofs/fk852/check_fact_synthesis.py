"""Validate the saved checkpoint comparison against original facts and receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
INPUTS = ["quality-20270101t234542z", "quality-20270102t061623z"]
SUBJECT = "level-1-main-checkpoint-task-evidence-separation"


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def counts(rows, key):
    return {value: sum(row[key] == value for row in rows) for value in sorted({row[key] for row in rows})}


def main():
    fact = read(CENTER / "facts/synthesized" / (SUBJECT + ".json"))
    assert fact["id"] == SUBJECT and fact["level"] == 1
    assert fact["derived_from"] == INPUTS, "Unexpected direct parents"
    citations = set()
    for citation in fact["evidence"]:
        path = (ROOT / citation["path"]).resolve()
        assert path.is_relative_to(CENTER.resolve()) and path.is_file(), "Uncontained or missing citation"
        cited = read(path)
        if cited.get("schema_version") == "fact.v2":
            assert cited["id"] == path.stem, "Citation filename and fact ID differ"
        citations.add(citation["path"])

    receipts = []
    collections = []
    rows_by_id = {}
    for identity in INPUTS:
        raw_path = "docs/control-center/facts/raw/quality/" + identity + ".json"
        receipt_path = "docs/control-center/evidence/quality/" + identity + ".json"
        assert raw_path in citations and receipt_path in citations
        raw = read(ROOT / raw_path)
        receipt = read(ROOT / receipt_path)
        assert raw["id"] == identity and raw["schema_version"] == "fact.v2"
        assert raw["level"] == fact["level"] - 1 and raw["state"] == "observed"
        assert receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality"
        assert receipt_path in [item["path"] for item in raw["evidence"]]
        rows = receipt["data"]["runs"]
        assert len({row["record_id"] for row in rows}) == len(rows)
        observation = raw["observation"]
        assert observation["observed_at"] == receipt["observed_at"]
        assert observation["run_count"] == len(rows)
        assert observation["outcomes"] == counts(rows, "quality_outcome")
        assert observation["parsed_runs"] == 0 and observation["failed_cases"] is None
        assert receipt["data"]["failure_signatures"] == []
        for row in rows:
            identity_key = row["record_id"]
            if identity_key in rows_by_id:
                assert rows_by_id[identity_key] == row, "Conflicting execution identity"
            rows_by_id[identity_key] = row
        collections.append({
            "fact_id": identity,
            "observed_at": receipt["observed_at"],
            "record_ids": sorted(row["record_id"] for row in rows),
            "query": receipt["query"],
            "retained_main_boundary": receipt["data"]["retained_main_boundary"],
        })
        receipts.append(receipt)

    comparison = fact["comparison"]
    assert comparison["collections"] == collections, "Collection projection differs from receipt"
    earlier, later = receipts
    recovery = earlier["query"]["checkpoint_recovery"]
    assert recovery == {"missing_record_id": 14004, "overlap_record_id": 14003}
    assert "checkpoint_recovery" not in later["query"], "Source premise changed"
    assert recovery["missing_record_id"] not in rows_by_id
    first_boundary = earlier["data"]["retained_main_boundary"]
    boundary = later["data"]["retained_main_boundary"]
    repeated = [row for row in earlier["data"]["runs"] if row["record_id"] == boundary["record_id"]]
    assert len(repeated) == 1
    assert {key: repeated[0][key] for key in boundary} == boundary
    assert first_boundary["record_id"] == recovery["overlap_record_id"]
    assert first_boundary["record_id"] not in rows_by_id
    assert comparison["boundary_accounting"] == {
        "repeated_execution_id": boundary["record_id"],
        "additional_executions": 0,
        "excluded_earlier_boundary_id": first_boundary["record_id"],
    }
    rows = list(rows_by_id.values())
    assert comparison["union"] == {
        "record_ids": sorted(rows_by_id),
        "run_count": len(rows),
        "quality_outcomes": counts(rows, "quality_outcome"),
        "execution_states": counts(rows, "state"),
        "parser_statuses": counts(rows, "parser_status"),
        "populations": counts(rows, "population"),
        "profiles": counts(rows, "profile"),
    }, "Incremental execution accounting differs from receipts"
    assert len(rows) == 10 and counts(rows, "quality_outcome") == {"passed": 9, "quality_evidence_unavailable": 1}
    unavailable = [row for row in rows if row["quality_outcome"] == "quality_evidence_unavailable"]
    assert len(unavailable) == 1 and unavailable[0]["record_id"] == 14061
    same_source = sorted([row for row in rows if row["revision"] == unavailable[0]["revision"]], key=lambda row: row["finished_at"])
    assert [row["record_id"] for row in same_source] == [14061, 14062]
    assert comparison["same_revision_runs_by_finish"] == same_source
    print("fk852: adjacent lineage, contained citations, boundary deduplication and receipt projections pass")


if __name__ == "__main__":
    main()
