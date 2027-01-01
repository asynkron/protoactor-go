"""Inspect fk799's saved lineage and historical claims without executing code."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-1-provider-registration-watch-continuity"
RECEIPT = "docs/control-center/evidence/github-issues/github-issues-2022-20261224t135842z.json"


def read(relative):
    path = (ROOT / relative).resolve()
    assert path.is_relative_to(ROOT), f"Source outside checkout: {relative}"
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    fact = read(f"docs/control-center/facts/synthesized/{FACT_ID}.json")
    assert fact["id"] == FACT_ID and fact["level"] == 1
    expected_ids = ["github-issue-654", "github-issue-703"]
    assert fact["derived_from"] == expected_ids
    assert "outcome" not in fact, "Historical inference must not declare acceptance"

    # Resolve IDs from saved JSON, not from copied summaries or receipt counts.
    by_id = {}
    for path in (CENTER / "facts").rglob("*.json"):
        source = json.loads(path.read_text(encoding="utf-8"))
        by_id.setdefault(source.get("id"), []).append(source)
    for parent_id in fact["derived_from"]:
        assert len(by_id[parent_id]) == 1, f"Ambiguous parent: {parent_id}"
        parent = by_id[parent_id][0]
        assert parent["level"] == fact["level"] - 1
        assert parent["state"] == "observed"

    citations = {item["path"] for item in fact["evidence"]}
    for relative in citations:
        path = (ROOT / relative).resolve()
        assert path.is_relative_to(ROOT) and path.is_file(), relative
    required = {RECEIPT, "docs/control-center/github-history.md"}
    required.update(f"docs/control-center/facts/raw/github-issues/{item}.json" for item in expected_ids)
    assert required <= citations

    receipt = read(RECEIPT)
    history = fact["retained_history"]
    assert history["observed_at"] == receipt["observed_at"] == "2026-12-24T13:58:42Z"
    assert history["repository"] == receipt["query"]["repository"] == "asynkron/protoactor-go"
    assert [item["fact_id"] for item in history["issues"]] == expected_ids
    fields = ("number", "url", "state", "state_reason", "closed_at", "closure", "related_prs")
    for saved in history["issues"]:
        parent = by_id[saved["fact_id"]][0]
        observed = parent["observation"]
        rows = [row for row in receipt["data"] if row["number"] == saved["number"]]
        assert len(rows) == 1
        row = rows[0]
        assert saved["receipt"] == RECEIPT
        assert saved["saved_topic"] == observed["topic"]
        assert observed["repository"] == history["repository"]
        assert observed["observed_at"] == history["observed_at"]
        for key in fields:
            assert saved[key] == observed[key] == row[key], f"{saved['fact_id']}: {key}"
        assert row["state"] == "closed" and row["state_reason"] == "completed"
        assert all(pr["state"] == "closed" and pr["merged_at"] for pr in row["related_prs"])

    # Check the asymmetric closure evidence used in the contrary-evidence prose.
    kubernetes, consul = history["issues"]
    assert kubernetes["closure"]["commit_sha"] == "a5fc4a99ed82d79247e68e6b2551934bcf38a449"
    assert [pr["number"] for pr in kubernetes["related_prs"]] == [671]
    assert "closing_commit" in kubernetes["related_prs"][0]["basis"]
    assert consul["closure"]["commit_sha"] is None
    assert [pr["number"] for pr in consul["related_prs"]] == [704]
    assert consul["related_prs"][0]["basis"] == ["timeline_cross_reference", "pr_description"]
    assert kubernetes["closed_at"] == "2022-05-26T12:16:26Z"
    assert consul["closed_at"] == "2022-10-02T14:20:35Z"
    assert consul["closure"]["at"] == "2022-10-02T14:20:36Z"
    print("PASS fk799: adjacent direct inputs, citations, saved topics and original closure evidence agree")


if __name__ == "__main__":
    main()
