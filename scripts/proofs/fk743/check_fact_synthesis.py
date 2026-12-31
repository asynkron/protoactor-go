"""Validate the saved fk743 fact's lineage and receipt-backed projections.

This reads data only; editorial novelty and runtime acceptance need review.
"""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACTS = CENTER / "facts/synthesized"
FACT_ID = "level-2-otel-compatibility-attribution-boundaries"
PARENTS = {"level-1-otel-compatibility-boundaries", "level-1-otel-attribution-limits"}


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def check_citations(fact):
    citations = fact["evidence"]
    assert isinstance(citations, list) and citations, "missing evidence"
    paths = set()
    for citation in citations:
        assert isinstance(citation["label"], str) and citation["label"].strip(), "empty citation label"
        relative = citation["path"]
        assert isinstance(relative, str) and relative.startswith("docs/control-center/"), "nonlocal citation"
        path = (ROOT / relative).resolve()
        assert path.is_relative_to(CENTER.resolve()) and path.is_file(), "missing or escaping citation"
        paths.add(relative)
    return paths


def main():
    fact = read(FACTS / (FACT_ID + ".json"))
    assert fact["schema_version"] == "fact.v2" and fact["id"] == FACT_ID, "fact identity/schema"
    assert fact["state"] == "synthesized" and fact["kind"] in {"synthesis", "comparison"}, "fact state/kind"
    assert type(fact["level"]) is int and fact["level"] == 2, "child must be level 2"
    for field in ("title", "summary", "why", "how", "component", "body"):
        assert isinstance(fact[field], str) and fact[field].strip(), "empty content field: " + field
    assert len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == PARENTS, "exactly two named parents"
    citations = check_citations(fact)
    for parent_id in sorted(PARENTS):
        parent_path = FACTS / (parent_id + ".json")
        parent = read(parent_path)
        assert parent["id"] == parent_id and parent["schema_version"] == "fact.v2", "parent identity/schema"
        assert parent["state"] == "synthesized", "parent state"
        assert type(parent["level"]) is int and parent["level"] == fact["level"] - 1, "adjacent lineage"
        assert parent_path.relative_to(ROOT).as_posix() in citations, "uncited direct parent"

    # Verify the structured observations against raw records AND their receipts.
    for item in fact["supporting_observations"]["history"]:
        raw_path = "docs/control-center/facts/raw/" + item["source"] + "/" + item["fact_id"] + ".json"
        assert raw_path in citations and item["receipt"] in citations, "uncited history lineage"
        raw = read(ROOT / raw_path)
        receipt = read(ROOT / item["receipt"])
        assert raw["id"] == item["fact_id"] and raw["level"] == 0, "raw identity/level"
        assert receipt["source"] == item["source"], "receipt source"
        assert receipt["query"]["repository"] == "asynkron/protoactor-go", "receipt repository"
        rows = [row for row in receipt["data"] if row["number"] == item["number"]]
        assert len(rows) == 1, "ambiguous or missing receipt row"
        for key, value in item["retained"].items():
            assert raw["observation"][key] == value == rows[0][key], "history projection mismatch: " + key
        assert raw["observation"]["observed_at"] == receipt["observed_at"], "history observation time"

    telemetry = fact["supporting_observations"]["telemetry"]
    for source in ("otel-traces", "otel-logs"):
        item = telemetry[source]
        raw_path = "docs/control-center/facts/raw/" + source + "/" + item["fact_id"] + ".json"
        receipt_path = "docs/control-center/evidence/" + source + "/" + item["fact_id"] + ".json"
        assert raw_path in citations and receipt_path in citations, "uncited telemetry lineage"
        raw = read(ROOT / raw_path)
        receipt = read(ROOT / receipt_path)
        assert raw["id"] == item["fact_id"] and raw["level"] == 0, "telemetry identity/level"
        assert receipt["source"] == source, "telemetry receipt source"
        assert raw["observation"]["observed_at"] == receipt["observed_at"], "telemetry observation time"
        for key, value in item["query"].items():
            assert receipt["query"][key] == value, "telemetry query projection mismatch: " + key
        if source == "otel-traces":
            counts = {}
            for row in receipt["data"]["rows"]:
                counts[row["service"]] = counts.get(row["service"], 0) + 1
            assert counts == item["service_counts"] == raw["observation"]["service_counts"], "trace services"
        else:
            errors = {}
            for row in receipt["data"]:
                if row["category"] == "error":
                    errors[row["scope"]] = errors.get(row["scope"], 0) + row["count"]
            assert errors == item["error_scopes"], "error scopes"
            assert sum(errors.values()) == raw["observation"]["errors"], "raw error count"
    print("PASS fk743-fact-lineage: level 2, exactly two level-1 parents, contained citations and receipt-backed observations")


if __name__ == "__main__":
    main()
