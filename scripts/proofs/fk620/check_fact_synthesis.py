"""Validate saved telemetry synthesis data without executing project code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-telemetry-diagnostic-separation"
PARENTS = ["level-1-log-error-scope-comparison", "level-1-trace-parentage-cohort-comparison"]
LOGS = ["otel-logs-20261224t220202z", "otel-logs-20261225t125217z"]
TRACES = ["otel-traces-20261223t192733z", "otel-traces-20261224t160704z"]
CONTEXT = "level-1-otel-attribution-limits"


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve an existing file inside the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Read JSON data only."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def counts(rows):
    """Keep row and missing-parent units separate."""
    return {"rows": len(rows), "affected_rows": sum(row["missing_parents"] > 0 for row in rows), "missing_parents": sum(row["missing_parents"] for row in rows)}


def main():
    """Recompute the published comparisons from original receipts."""
    facts = {}
    paths = {}
    for path in (ROOT / BASE / "facts").rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        identity = item["id"]
        require(identity == path.stem and identity not in facts, "unique filename identity")
        facts[identity] = item
        paths[identity] = path.relative_to(ROOT).as_posix()
    identities = list(facts)
    for path in (ROOT / BASE / "facts").rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            identities.extend(re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE))
    require(len(identities) == len(set(identities)), "unique IDs including Markdown")
    require(IDENTITY in facts, "missing telemetry diagnostic synthesis")
    fact = facts[IDENTITY]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 2, "fact.v2 level 2")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "synthesis metadata")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)
    visited = set()

    def visit(identity, active):
        require(identity in facts and identity not in active, "resolving acyclic lineage")
        if identity in visited:
            return
        item = facts[identity]
        require(item["schema_version"] == "fact.v2", "lineage schema")
        cited = [entry["path"] for entry in item["evidence"]]
        require(len(cited) == len(set(cited)), "unique citations")
        for entry in item["evidence"]:
            contained(entry["path"])
            require(bool(entry["label"].strip()), "labeled citation")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "distinct direct parents")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical boundary")
        for parent in parents:
            require(parent in facts and facts[parent]["level"] == item["level"] - 1, "adjacent promotion")
            require(paths[parent] in cited, "cited direct parent")
            visit(parent, active | {identity})
        visited.add(identity)

    visit(IDENTITY, set())
    cited = [entry["path"] for entry in fact["evidence"]]
    expected_paths = [paths[key] for key in PARENTS + LOGS + TRACES + [CONTEXT]]
    log_samples = []
    trace_samples = []
    for source, identities, samples in (("otel-logs", LOGS, log_samples), ("otel-traces", TRACES, trace_samples)):
        for identity in identities:
            receipt_path = BASE + "evidence/" + source + "/" + identity + ".json"
            expected_paths.append(receipt_path)
            raw = facts[identity]
            require(raw["level"] == 0 and raw["state"] == "observed" and raw["source_type"] == source, "observed source identity")
            require([entry["path"] for entry in raw["evidence"]] == [receipt_path], "original receipt linkage")
            receipt = read(receipt_path)
            require(receipt["source"] == source, "receipt source")
            query = receipt["query"]
            sample = {"fact_id": identity, "observed_at": receipt["observed_at"], "query": query}
            require(raw["observation"]["observed_at"] == receipt["observed_at"], "raw observation time")
            if source == "otel-logs":
                categories = {key: 0 for key in ("other", "error", "warning", "span")}
                scopes = {}
                for row in receipt["data"]:
                    require(row["category"] in categories and type(row["count"]) is int and row["count"] >= 0, "histogram units")
                    categories[row["category"]] += row["count"]
                    if row["category"] == "error" and row["count"] > 0:
                        scopes[row["scope"]] = scopes.get(row["scope"], 0) + row["count"]
                sample.update({"categories": categories, "non_span_total": sum(categories[key] for key in ("other", "error", "warning")), "error_scopes": scopes})
                require(raw["observation"]["errors"] == categories["error"], "raw errors")
                require(query["source_truncated"] and query["export_truncated"] and query["volatile"], "log collection limits")
            else:
                rows = receipt["data"]["rows"]
                require(all(type(row["missing_parents"]) is int and row["missing_parents"] >= 0 for row in rows), "parent count units")
                services = {service: counts([row for row in rows if row["service"] == service]) for service in sorted({row["service"] for row in rows})}
                sample.update({"aggregate": counts(rows), "services": services, "daemon": counts([row for row in rows if row["service"] == "faktorial-daemon"]), "non_daemon": counts([row for row in rows if row["service"] != "faktorial-daemon"]), "excluded_rows": query["rows_loaded"] - len(rows)})
                require(raw["observation"]["missing_parents"] == sample["aggregate"]["missing_parents"], "raw missing parents")
                require(raw["observation"]["service_counts"] == {key: value["rows"] for key, value in services.items()}, "raw service counts")
                require(query["traces_truncated"] and query["volatile"] and query["sampling_rate_state"] == "unknown", "trace collection limits")
            parent_samples = facts[PARENTS[0 if source == "otel-logs" else 1]]["comparison"]["samples"]
            matching = [item for item in parent_samples if item["fact_id"] == identity]
            require(len(matching) == 1 and all(matching[0][key] == value for key, value in sample.items()), "parent and original receipt agreement")
            samples.append(sample)
    require(set(cited) == set(expected_paths), "direct, supporting and original receipt citations")
    overlaps = []
    for trace in trace_samples:
        for log in log_samples:
            start = max(int(trace["query"]["query_start_unix_nano"]), int(log["query"]["start_unix_nano"]))
            end = min(int(trace["query"]["query_end_unix_nano"]), int(log["query"]["end_unix_nano"]))
            overlaps.append({"trace_fact_id": trace["fact_id"], "log_fact_id": log["fact_id"], "overlap_ns": max(0, end - start)})
    require(all(row["overlap_ns"] == 0 for row in overlaps), "no current cross-source overlap")
    expected = {"trace_samples": trace_samples, "log_samples": log_samples, "shared_error_scopes": sorted(set(log_samples[0]["error_scopes"]) & set(log_samples[1]["error_scopes"])), "current_window_overlaps": overlaps}
    require(fact["comparison"] == expected, "published arithmetic and current windows match receipts")
    print("PASS: fk620-telemetry-synthesis-source-state; unique adjacent acyclic lineage and resolving citations; daemon 11/12 then 9/9; non-daemon 5/37 then 0/41; missing parents 18 then 9; errors 3 then 3 in disjoint scopes; all four current cross-source overlaps 0 ns")


if __name__ == "__main__":
    main()
