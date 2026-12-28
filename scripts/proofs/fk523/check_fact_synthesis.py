"""Validate the saved fk523 coverage comparison using only source JSON/text."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
SYNTHESIS_ID = "level-1-persistent-zero-coverage-cohort"
INPUTS = ("test-coverage-20261227t002233z", "test-coverage-20261228t005609z")
PUBLICATIONS = ("ef85459a3e37fd84e93b005da6d30c94de0c38c4", "1876e903330b8fd49ac00cea5f7463485cc2410f")
REVISIONS = ("f99e1576eb8bc639f1de1eb14f1c25a8ebaa0f3c", "e39bdf419976b007e0adfdba11b43fafaefc02f9")


def require(condition, message):
    """Stop when the saved analytical contract is inconsistent."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read analytical data without importing repository code."""
    require(path.is_file(), "missing file: " + str(path.relative_to(ROOT)))
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    """Check fact identity, hierarchy metadata and contained evidence links."""
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2", "expected fact.v2")
    require(fact.get("id") == path.stem, "ID must match filename")
    require(fact.get("state") == state and fact.get("kind") == kind, "wrong state/kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "wrong level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict), "expected evidence object")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected local evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def main():
    """Independently recompute the comparison from both original receipts."""
    synthesis = load_fact(FACTS / "synthesized" / (SYNTHESIS_ID + ".json"), "synthesized", "comparison", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing body")
    require(synthesis.get("derived_from") == list(INPUTS), "expected exactly two distinct level-0 direct inputs")
    evidence = {entry["path"] for entry in synthesis["evidence"]}
    snapshots = []
    cohorts = []
    for index, fact_id in enumerate(INPUTS):
        path = FACTS / "raw/test-coverage" / (fact_id + ".json")
        fact = load_fact(path, "observed", "observation", 0)
        require(synthesis["level"] == fact["level"] + 1 and not fact.get("derived_from"), "must promote exactly once")
        reference = "docs/control-center/evidence/test-coverage/" + fact_id + ".json"
        require(path.relative_to(ROOT).as_posix() in evidence and reference in evidence, "missing direct fact or original receipt citation")
        require(reference in {entry["path"] for entry in fact["evidence"]}, "input must cite original receipt")
        receipt = read_json(ROOT / reference)
        require(receipt["schema_version"] == "test-coverage.v1" and receipt["source"] == "test-coverage", "wrong receipt schema/source")
        require(receipt["query"] == {"clock": "request UTC", "days": 30, "lens": "coverage", "limit": 8, "tool": "get_project_health", "view": "files"}, "changed collection scope")
        data = receipt["data"]
        metrics = data["metrics"]
        for field in ("lines_covered", "lines_total", "functions_covered", "functions_total", "reported_files"):
            require(type(metrics[field]) is int and metrics[field] >= 0, "invalid aggregate count")
        for unit in ("lines", "functions"):
            require(0 <= metrics[unit + "_covered"] <= metrics[unit + "_total"] and metrics[unit + "_total"] > 0, "invalid coverage units")
        require(data["truncated"] is True and data["root_partial"] is False and data["warning_count"] == 0, "changed completeness limits")
        for source in ("source", "map"):
            require(data[source]["state"] == "ok" and data[source]["revision"] == data[source]["current_revision"] == REVISIONS[index], "changed measured provenance")
        observation = fact["observation"]
        require(observation["observed_at"] == receipt["observed_at"] and observation["measurement_revision"] == REVISIONS[index], "observation provenance mismatch")
        require(observation["reported_files"] == metrics["reported_files"], "reported-file mismatch")
        for unit in ("lines", "functions"):
            require(observation[unit + "_percent"] == round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 2), "observation percentage mismatch")
        rows = data["ranked"]
        require(len(rows) == len({row["path"] for row in rows}) == 8, "expected eight unique returned paths")
        for row in rows:
            require(row["state"] == "ok" and row["partial"] is False and row["score"] == 0, "changed row completeness/score")
            require(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0, "returned cohort must have zero covered units")
            require(row["metrics"]["reported_files"] == 1, "expected file metrics")
            for unit in ("lines", "functions"):
                require(type(row["metrics"][unit + "_total"]) is int and row["metrics"][unit + "_total"] > 0, "invalid cohort denominator")
        cohorts.append([{"path": row["path"], "metrics": row["metrics"]} for row in rows])
        snapshots.append({"fact_id": fact_id, "publication_revision": PUBLICATIONS[index], "observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"], "coverage_generated_at": data["source"]["generated_at"], "metrics": metrics, "ranked_population_total": data["total"], "days": receipt["query"]["days"], "limit": receipt["query"]["limit"], "truncated": data["truncated"]})
    require(cohorts[0] == cohorts[1], "returned paths, order or metrics changed; reassess persistence")
    totals = {field: sum(row["metrics"][field] for row in cohorts[0]) for field in ("lines_covered", "lines_total", "functions_covered", "functions_total", "reported_files")}
    require(totals == {"lines_covered": 0, "lines_total": 119, "functions_covered": 0, "functions_total": 19, "reported_files": 8}, "changed persistent cohort totals")
    earlier, later = [snapshot["metrics"] for snapshot in snapshots]
    delta = {field: later[field] - earlier[field] for field in earlier}
    require(delta == {"functions_covered": 3, "functions_total": 0, "lines_covered": 26, "lines_total": 7, "reported_files": 0}, "changed aggregate gains")
    percentages = [{unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")} for metrics in (earlier, later)]
    comparison = {"snapshots": snapshots, "aggregate_delta": delta, "aggregate_percentages": percentages, "persistent_returned_cohort": cohorts[0], "persistent_cohort_totals_each": totals}
    require(synthesis.get("comparison") == comparison, "published comparison differs from original receipts")
    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + INPUTS}
    for path in FACTS.rglob("*.json"):
        fact_id = read_json(path).get("id")
        if fact_id in occurrences:
            occurrences[fact_id] += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for fact_id in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if fact_id in occurrences:
                    occurrences[fact_id] += 1
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique: " + str(occurrences))
    print("PASS: fk523-coverage-gap-lineage (unique fact.v2 identities, one-level promotion, local evidence, aggregate gains and unchanged eight-file cohort: 119 lines, 19 functions)")


if __name__ == "__main__":
    main()
