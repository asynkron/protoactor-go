"""Validate the saved trace-parentage comparison without executing runtime code."""

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
CENTER = "docs/control-center/"
FACT_ID = "level-1-trace-parentage-cohort-comparison"
INPUTS = ["otel-traces-20261223t192733z", "otel-traces-20261224t160704z"]
PUBLICATIONS = [
    "1a891098d0baef8bd0db91b975f2f19394d451ed",
    "94facbe2ac0a29790fff51a181ee00232c2aaebb",
]
CONTEXT = [
    CENTER + "facts/synthesized/level-1-otel-attribution-limits.json",
    CENTER + "facts/raw/otel-traces/otel-traces-20261223-retained-parentage.json",
]


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    target = ROOT / path
    require(target.is_file(), "missing source: " + path)
    return json.loads(target.read_text(encoding="utf-8"))


def cohort(rows):
    return {
        "rows": len(rows),
        "affected_rows": sum(row["missing_parents"] > 0 for row in rows),
        "missing_parents": sum(row["missing_parents"] for row in rows),
    }


def main():
    fact = read(CENTER + "facts/synthesized/" + FACT_ID + ".json")
    require(fact["id"] == FACT_ID and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison" and fact["level"] == 1, "comparison metadata")
    require(fact["component"] == "OTel traces", "component")
    require(all(fact[field].strip() for field in ["title", "summary", "body"]), "analytical content")
    require(len(set(fact["derived_from"])) == 2 and fact["derived_from"] == INPUTS, "exact distinct direct lineage")
    citations = set()
    for entry in fact["evidence"]:
        target = (ROOT / entry["path"]).resolve()
        require(ROOT in target.parents and target.is_file() and entry["label"].strip(), "resolving contained citation")
        citations.add(entry["path"])
    require(set(CONTEXT) <= citations, "supporting novelty context")
    for path in CONTEXT:
        require(read(path)["id"] == Path(path).stem, "context identity")
    expected_samples = []
    for identity, publication in zip(INPUTS, PUBLICATIONS):
        raw_path = CENTER + "facts/raw/otel-traces/" + identity + ".json"
        receipt_path = CENTER + "evidence/otel-traces/" + identity + ".json"
        require({raw_path, receipt_path} <= citations, "direct and original receipt citations")
        raw = read(raw_path)
        require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "direct identity/schema")
        require(raw["state"] == "observed" and raw["kind"] == "observation", "direct observation")
        require(raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "one-level promotion")
        require(raw["source_type"] == "otel-traces" and receipt_path in {entry["path"] for entry in raw["evidence"]}, "original receipt linkage")
        receipt = read(receipt_path)
        require(receipt["schema_version"] == "otel-traces.v1" and receipt["source"] == "otel-traces", "receipt identity")
        rows = receipt["data"]["rows"]
        require(all(type(row["missing_parents"]) is int and row["missing_parents"] >= 0 and row["service"] for row in rows), "valid parentage rows")
        services = {service: cohort([row for row in rows if row["service"] == service]) for service in sorted({row["service"] for row in rows})}
        total = cohort(rows)
        observation = raw["observation"]
        query = receipt["query"]
        require(observation["observed_at"] == receipt["observed_at"], "observation time")
        require(observation["valid_traces"] == total["rows"] and observation["missing_parents"] == total["missing_parents"], "raw aggregate agreement")
        require(observation["service_counts"] == {service: counts["rows"] for service, counts in services.items()}, "raw service counts")
        excluded = query["rows_loaded"] - total["rows"]
        require(excluded == observation["excluded_traces"] and excluded >= 0, "usable versus loaded rows")
        require(query["limit"] == 50 and query["sampling_rate_state"] == "unknown", "cap and unknown sampling")
        require(query["volatile"] is True and query["retention_ttl"] == "1h0m0s", "volatile retention")
        require(query["traces_truncated"] is True and receipt["data"]["traces_truncated"] is True, "explicit truncation")
        require(int(query["query_end_unix_nano"]) - int(query["query_start_unix_nano"]) == 1800000000000, "30-minute query window")
        expected_samples.append({
            "fact_id": identity,
            "publication_revision": publication,
            "observed_at": receipt["observed_at"],
            "query": query,
            "excluded_rows": excluded,
            "aggregate": total,
            "services": services,
            "daemon": services["faktorial-daemon"],
            "non_daemon": cohort([row for row in rows if row["service"] != "faktorial-daemon"]),
        })
    require(fact["comparison"]["samples"] == expected_samples, "published cohort arithmetic and query provenance match receipts")
    require(fact["comparison"]["affected_row_definition"] == "missing_parents > 0", "affected-row numerator")
    print("PASS: fk571-trace-parentage-synthesis; two level-0 inputs promoted to level 1; citations, original queries and service-cohort arithmetic match receipts")
    for sample in expected_samples:
        print(sample["fact_id"] + ": " + json.dumps({key: sample[key] for key in ["aggregate", "daemon", "non_daemon"]}, sort_keys=True))


if __name__ == "__main__":
    main()
