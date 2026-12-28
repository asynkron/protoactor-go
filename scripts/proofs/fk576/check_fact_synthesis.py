"""Validate the saved log-scope comparison without executing runtime code."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-1-log-error-scope-comparison"
INPUTS = ["otel-logs-20261224t220202z", "otel-logs-20261225t125217z"]


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    facts = {}
    paths = {}
    for path in FACTS.rglob("*.json"):
        item = read(path)
        require(item["id"] == path.stem, "fact filename identity")
        require(item["id"] not in facts, "unique JSON fact identity")
        facts[item["id"]] = item
        paths[item["id"]] = path
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                require(identity not in facts, "unique Markdown fact identity")
                facts[identity] = {"id": identity}
    require(FACT_ID in facts, "published comparison exists")
    fact = facts[FACT_ID]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 1, "schema and level")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "state and kind")
    require(fact["derived_from"] == INPUTS, "exact two distinct direct parents")
    citations = {entry["path"] for entry in fact["evidence"]}
    for item in [fact] + [facts[identity] for identity in INPUTS]:
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"], "resolving contained citation")
    samples = []
    for identity in INPUTS:
        raw = facts[identity]
        require(raw["schema_version"] == "fact.v2" and raw["level"] == 0, "one-level promotion")
        require(raw["state"] == "observed" and raw["kind"] == "observation", "observed direct parent")
        require(not raw.get("derived_from") and raw["source_type"] == "otel-logs", "terminal log observation")
        require(paths[identity].relative_to(ROOT).as_posix() in citations, "direct fact citation")
        receipt_path = "docs/control-center/evidence/otel-logs/" + identity + ".json"
        require(receipt_path in citations and receipt_path in {entry["path"] for entry in raw["evidence"]}, "original receipt linkage")
        receipt = read(ROOT / receipt_path)
        require(receipt["schema_version"] == "otel-logs.v1" and receipt["source"] == "otel-logs", "receipt identity")
        categories = {category: 0 for category in ["other", "error", "warning", "span"]}
        scopes = {}
        for row in receipt["data"]:
            require(row["category"] in categories and type(row["count"]) is int and row["count"] >= 0, "histogram category/count")
            categories[row["category"]] += row["count"]
            if row["category"] == "error":
                scopes[row["scope"]] = scopes.get(row["scope"], 0) + row["count"]
        non_span = sum(categories[category] for category in ["other", "error", "warning"])
        observation = raw["observation"]
        require(observation["errors"] == categories["error"] and observation["warnings"] == categories["warning"], "raw error/warning reconciliation")
        require(observation["timed_logs"] == non_span and observation["excluded_spans"] == categories["span"] and observation["untimed"] == 0, "raw total reconciliation")
        require(observation["observed_at"] == receipt["observed_at"], "observation timestamp")
        query = receipt["query"]
        require(query["duration"] == "30m" and int(query["end_unix_nano"]) - int(query["start_unix_nano"]) == 1800000000000, "30-minute query")
        require(query["retention"] == "1h0m0s" and query["volatile"] is True and query["source_truncated"] is True and query["export_truncated"] is True, "collection limits")
        samples.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": query, "categories": categories, "non_span_total": non_span, "error_scopes": scopes})
    earlier, later = samples
    require([sample["categories"] for sample in samples] == [{"other": 2048, "error": 3, "warning": 0, "span": 3097}, {"other": 2082, "error": 3, "warning": 0, "span": 2805}], "selected retained category totals")
    require(earlier["error_scopes"] == {"faktorial.webui": 2, "faktorial/chat": 1}, "earlier scope composition")
    require(later["error_scopes"] == {"github.com/asynkron/faktorial-go/backend/faktorialagent/cloudmcp": 1, "github.com/asynkron/faktorial-go/modules/otelsink/telemetry": 2}, "later scope composition")
    expected = {"samples": samples, "shared_error_scopes": sorted(set(earlier["error_scopes"]) & set(later["error_scopes"])), "error_total_delta": later["categories"]["error"] - earlier["categories"]["error"], "non_span_total_delta": later["non_span_total"] - earlier["non_span_total"], "excluded_span_delta": later["categories"]["span"] - earlier["categories"]["span"]}
    require(fact["comparison"] == expected, "published comparison matches receipt arithmetic and complete queries")
    require(fact["summary"].strip() and fact["body"].strip(), "analytical content")
    print("PASS: fk576-log-scope-synthesis; two level-0 parents promoted once; citations resolve; errors 3/3 in disjoint scopes; non-span 2051/2085; spans 3097/2805; complete query limits retained")


if __name__ == "__main__":
    main()
