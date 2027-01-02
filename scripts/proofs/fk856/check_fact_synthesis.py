"""Check the two saved same-revision episodes against their original receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
SUBJECT = "level-2-later-pass-earlier-evidence-questions"
PARENTS = [
    "level-1-classified-failure-later-same-source-pass",
    "level-1-main-checkpoint-task-evidence-separation",
]
COLLECTIONS = ["quality-20261231t204200z", "quality-20270101t030251z", "quality-20270102t061623z"]


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    fact = read(CENTER / "facts/synthesized" / (SUBJECT + ".json"))
    assert fact["id"] == SUBJECT and fact["level"] == 2 and fact["kind"] == "comparison"
    assert fact["derived_from"] == PARENTS, "Unexpected direct lineage"
    citations = set()
    for citation in fact["evidence"]:
        path = (ROOT / citation["path"]).resolve()
        assert path.is_relative_to(CENTER.resolve()) and path.is_file(), "Uncontained or missing citation"
        cited = read(path)
        if cited.get("schema_version") == "fact.v2":
            assert cited["id"] == path.stem
        citations.add(citation["path"])

    parents = []
    for identity in PARENTS:
        path = "docs/control-center/facts/synthesized/" + identity + ".json"
        assert path in citations
        parent = read(ROOT / path)
        assert parent["level"] == fact["level"] - 1 and parent["state"] == "synthesized"
        parents.append(parent)
    for identity in ["level-2-quality-diagnostic-selection", "level-3-quality-population-diagnostic-selection"]:
        assert "docs/control-center/facts/synthesized/" + identity + ".json" in citations

    rows_by_id = {}
    collections = []
    for identity in COLLECTIONS:
        raw_path = "docs/control-center/facts/raw/quality/" + identity + ".json"
        receipt_path = "docs/control-center/evidence/quality/" + identity + ".json"
        assert raw_path in citations and receipt_path in citations
        raw = read(ROOT / raw_path)
        receipt = read(ROOT / receipt_path)
        assert raw["id"] == identity and raw["level"] == 0 and raw["state"] == "observed"
        assert receipt_path in [item["path"] for item in raw["evidence"]]
        assert receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality"
        assert raw["observation"]["observed_at"] == receipt["observed_at"]
        assert raw["observation"]["parsed_runs"] == 0 and raw["observation"]["failed_cases"] is None
        assert receipt["data"]["failure_signatures"] == []
        rows = receipt["data"]["runs"]
        assert len({row["record_id"] for row in rows}) == len(rows)
        for row in rows:
            if row["record_id"] in rows_by_id:
                assert rows_by_id[row["record_id"]] == row
            rows_by_id[row["record_id"]] = row
        collections.append({"fact_id": identity, "observed_at": receipt["observed_at"]})

    comparison = fact["comparison"]
    assert comparison["collections"] == collections, "Collection identity/time mismatch"
    episodes = comparison["episodes"]
    assert len(episodes) == 2
    cases = [
        (13896, 13898, "acc014d4a2fb9378794d5e6862da48f71656a29b", "real_verification_failure", "explain_classified_failure"),
        (14061, 14062, "eadaf82ff94785abfe501fe2af3ad284cf08c9ad", "quality_evidence_unavailable", "recover_outcome_evidence"),
    ]
    parent_keys = ["runs_by_finish", "same_revision_runs_by_finish"]
    for index, (first_id, later_id, revision, outcome, next_check) in enumerate(cases):
        episode = episodes[index]
        first, later = rows_by_id[first_id], rows_by_id[later_id]
        assert episode["direct_input_id"] == PARENTS[index]
        assert episode["runs_by_finish"] == [first, later], "Execution projection differs from receipt"
        assert parents[index]["comparison"][parent_keys[index]] == [first, later]
        assert first["revision"] == later["revision"] == revision
        assert first["finished_at"] < later["finished_at"], "Finish chronology changed"
        assert first["quality_outcome"] == outcome and first["state"] == "fail"
        assert later["quality_outcome"] == "passed" and later["state"] == "pass"
        assert episode["next_check"] == next_check
        for row in [first, later]:
            assert row["population"] == "main" and row["profile"] == "main-evidence"
            assert row["parser_status"] == "unknown"
        selected_collections = [collections[0], collections[1]] if index == 0 else [collections[2], collections[2]]
        for row, collection in zip([first, later], selected_collections):
            assert row["finished_at"] < collection["observed_at"]
    print("fk856: adjacent lineage, citations, four original rows, same-revision pairs and chronology pass")


if __name__ == "__main__":
    main()
