"""Validate the later coverage/quality source join using saved JSON data only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-later-coverage-quality-source-match"
PARENTS = ["test-coverage-20261229t011601z", "quality-20261229t054136z"]
COMMITS = ["20c96577549dbca5e94983273ff40dcb3843f890", "f0410aadb5688086f4ee59ff92357618060cf697"]
CONTEXT = ["level-2-coverage-pass-nontransferability", "level-1-coverage-quality-source-alignment"]


def require(condition, message):
    """Reject an unsupported published claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular data files confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read data without importing repository code or starting processes."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Check local evidence paths and nonempty labels."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and entry["label"].strip(), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique evidence paths")
    return paths


def main():
    """Resolve direct identities and independently recompute structured claims."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 1, "level 1")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})
    for identity in [IDENTITY] + PARENTS + CONTEXT:
        require(len(index.get(identity, [])) == 1, "unique resolving identity: " + identity)

    snapshots = []
    receipts = []
    raws = []
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in CONTEXT]
    for identity, source, commit in zip(PARENTS, ("test-coverage", "quality"), COMMITS):
        raw_path = BASE + "facts/raw/" + source + "/" + identity + ".json"
        receipt_path = BASE + "evidence/" + source + "/" + identity + ".json"
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw == index[identity][0], "direct input resolves to cited raw")
        require(raw["schema_version"] == "fact.v2" and type(raw["level"]) is int and raw["level"] == fact["level"] - 1, "adjacent level")
        require(raw["state"] == "observed" and raw["kind"] == "observation" and not raw.get("derived_from"), "terminal raw observation")
        require(citations(raw) == [receipt_path], "original receipt link")
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt type")
        snapshots.append({"fact_id": identity, "raw_path": raw_path, "receipt_path": receipt_path, "publication_commit": commit, "raw_url": "https://github.com/asynkron/protoactor-go/blob/" + commit + "/" + raw_path, "receipt_url": "https://github.com/asynkron/protoactor-go/blob/" + commit + "/" + receipt_path})
        expected_paths.extend([raw_path, receipt_path])
        receipts.append(receipt)
        raws.append(raw)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, receipts and context citations")
    for item in index.values():
        for other in item:
            if other["id"] != IDENTITY and other.get("state") == "synthesized":
                require(set(other.get("derived_from", [])) != set(PARENTS), "no duplicate direct join")

    coverage, quality = receipts
    data = coverage["data"]
    metrics = data["metrics"]
    revision = data["source"]["revision"]
    require(revision == "2d436f491cc938b6a815a704ab8c61ca4271a288", "expected measured source")
    require(data["source"]["current_revision"] == data["map"]["revision"] == data["map"]["current_revision"] == revision, "aligned coverage source/map")
    require(data["source"]["state"] == data["map"]["state"] == "ok", "source/map state")
    percentages = {unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")}
    require(raws[0]["observation"] == {"functions_percent": round(percentages["functions"], 2), "lines_percent": round(percentages["lines"], 2), "measurement_revision": revision, "observed_at": coverage["observed_at"], "reported_files": metrics["reported_files"]}, "raw coverage agrees with receipt")
    ranked = data["ranked"]
    require(len({row["path"] for row in ranked}) == len(ranked) == coverage["query"]["limit"], "unique bounded returned paths")
    require(all(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0 and row["state"] == "ok" and row["partial"] is False and row["score"] == 0 for row in ranked), "zero-covered cohort states")
    totals = {key: sum(row["metrics"][key] for row in ranked) for key in metrics}
    require(totals["lines_total"] == 119 and totals["functions_total"] == 19, "cohort totals")
    runs = quality["data"]["runs"]
    require(len({row["record_id"] for row in runs}) == len(runs) == 9, "distinct saved executions")
    matching = [row for row in runs if row["revision"] == revision]
    require(len(matching) == 1, "unique exact source join")
    match = matching[0]
    require(match["record_id"] == 13535 and match["state"] == "pass" and match["quality_outcome"] == "passed" and match["population"] == "main" and match["profile"] == "main-evidence", "positive historical main execution")
    require(match["finished_at"] == "2026-12-29T00:56:30.699133Z" and data["source"]["generated_at"] == "2026-12-29T00:56:31Z", "distinct finish/generation timestamps")
    outcomes = {}
    for run in runs:
        outcomes[run["quality_outcome"]] = outcomes.get(run["quality_outcome"], 0) + 1
    parsed = sum(row["parser_status"] != "unknown" for row in runs)
    require(parsed == 0, "unknown parsers")
    longest = max(runs, key=lambda row: row["duration_ms"])
    require(raws[1]["observation"] == {"failed_cases": None, "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"], "observed_at": quality["observed_at"], "outcomes": outcomes, "parsed_runs": parsed, "run_count": len(runs)}, "raw quality agrees with receipt")
    expected = {
        "snapshots": snapshots,
        "coverage": {"observed_at": coverage["observed_at"], "query": coverage["query"], "limitations": coverage["limitations"], "source": data["source"], "map": data["map"], "metrics": metrics, "percentages": percentages, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"], "returned_cohort": ranked, "returned_cohort_totals": totals},
        "quality": {"observed_at": quality["observed_at"], "query": quality["query"], "limitations": quality["limitations"], "run_count": len(runs), "outcomes": outcomes, "parsed_runs": parsed, "failed_cases": raws[1]["observation"]["failed_cases"], "failure_signatures": quality["data"]["failure_signatures"], "retained_main_boundary": quality["data"]["retained_main_boundary"], "matching_runs": matching},
        "linkage": {"source_revision_match": True, "finish_same_utc_second": match["finished_at"][:19] == data["source"]["generated_at"][:19], "shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown", "pass_transfer_from_earlier_source": False}
    }
    require(fact["comparison"] == expected, "receipt-backed provenance, populations, linkage and arithmetic")
    print("PASS: fk678-later-coverage-source-join; unique adjacent raw inputs; resolving citations; execution 13535 exact-source pass; receipt arithmetic and zero-covered cohort; explicit linkage limits")


if __name__ == "__main__":
    main()
