"""Check saved resource-accounting facts as data, without executing project code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-3-automation-resource-accounting"
PARENTS = ["level-2-quality-duration-comparability", "level-2-automation-efficiency-evidence"]
CONTEXT = ["level-2-delivery-and-verification-populations", "level-3-open-cohort-delivery-evidence", "level-2-tooling-measurement-reconciliation"]
PUBLICATIONS = [
    ("facts/synthesized/level-2-quality-duration-comparability.json", "423ffe9ce40637b12c456199b87919e91bc49bb7"),
    ("facts/synthesized/level-2-automation-efficiency-evidence.json", "4975802de9d5f2d01bc47c1c3df984daf036c031"),
    ("evidence/quality/quality-20261227t141431z.json", "c16727469ae4ff908e89eed9b42863ccdfb1d427"),
    ("evidence/quality/quality-20261227t204120z.json", "47d5771a9d0686491a3da57f90168211af5347d2"),
    ("evidence/quality/quality-20261228t231142z.json", "5394dcf4bb1ecbd81764e3f732114ace3c1a9aff"),
    ("evidence/quality/quality-20261229t054136z.json", "f0410aadb5688086f4ee59ff92357618060cf697"),
    ("evidence/task-history/task-history-20261223t033204z.json", "9acd72e22bd929534ceee9e04a1222bf9a4cb984"),
    ("evidence/task-history/task-history-20261223t094146z.json", "d6a1a31263fddd33b684502c9cace2974b8f7056"),
    ("evidence/usage/usage-20261225t092702z.json", "98bbc722aa67db094bbab365dc6129c827323304"),
    ("evidence/usage/usage-20261226t063154z.json", "84d982f7903e7c9bbb7d0560db3c2112d4580f7e"),
]


def require(condition, message):
    """Reject a source-state claim that the saved data does not support."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve only regular inputs inside this checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Parse source documents as data without repository imports."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Resolve unique labeled local evidence paths."""
    paths = []
    for entry in item["evidence"]:
        require(bool(entry["label"].strip()), "nonempty evidence label")
        require(entry["path"].startswith(BASE), "local control-center evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique evidence paths")
    return paths


def snapshot(path, receipt):
    """Preserve observation and full sampling bounds independently of counts."""
    return {"receipt": path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"]}


def main():
    """Validate the bounded insight's lineage, citations and arithmetic."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 3, "level 3")
    require(fact["state"] == "synthesized" and fact["kind"] in ("synthesis", "comparison"), "synthesis state/kind")
    require("outcome" not in fact, "no outcome evaluation")
    require(fact["derived_from"] == PARENTS, "exactly the two named level-2 parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    # Keep the existing fk622 corpus-ID/adjacent-promotion approach, data-only.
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
        require(item["schema_version"] == "fact.v2", "ancestry schema")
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
    expected_paths = [BASE + path for path, publication in PUBLICATIONS]
    expected_paths.extend(BASE + "facts/synthesized/" + identity + ".json" for identity in CONTEXT)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, original receipts and novelty context")
    require(fact["input_provenance"] == [{"path": BASE + path, "publication_commit": publication} for path, publication in PUBLICATIONS], "publication identities")
    for identity in CONTEXT:
        require(len(index.get(identity, [])) == 1, "unique novelty context")

    quality = []
    tasks = []
    usage = []
    all_runs = []
    for path, publication in PUBLICATIONS[2:]:
        receipt = read(BASE + path)
        source = path.split("/")[1]
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "original receipt type")
        raw_id = Path(path).stem
        require(len(index.get(raw_id, [])) == 1, "unique raw receipt fact")
        require(citations(index[raw_id][0]) == [BASE + path], "original raw fact receipt linkage")
        result = snapshot(BASE + path, receipt)
        data = receipt["data"]
        if source == "quality":
            rows = data["runs"]
            all_runs.extend(rows)
            result.update({
                "run_count": len(rows),
                "populations": sorted({row["population"] for row in rows}),
                "max_duration_ms": max(row["duration_ms"] for row in rows),
                "quality_outcomes": {value: sum(row["quality_outcome"] == value for row in rows) for value in sorted({row["quality_outcome"] for row in rows})},
                "parser_statuses": sorted({row["parser_status"] for row in rows}),
                "execution_states": {value: sum(row["state"] == value for row in rows) for value in sorted({row["state"] for row in rows})},
                "strata": [{"population": population, "profile": profile, "run_count": sum((row["population"], row["profile"]) == (population, profile) for row in rows), "max_duration_ms": max(row["duration_ms"] for row in rows if (row["population"], row["profile"]) == (population, profile))} for population, profile in sorted({(row["population"], row["profile"]) for row in rows})],
            })
            quality.append(result)
        elif source == "task-history":
            require(len({row["task_id"] for row in data}) == len(data), "distinct task rows")
            result.update({"task_count": len(data), "automation_children": sum(row["automation_child"] for row in data), "closed_children": sum(row["automation_child"] and row["state"] == "closed" for row in data), "open_children": sum(row["automation_child"] and row["state"] == "open" for row in data)})
            tasks.append(result)
        else:
            total = sum(row["requests"] for row in data["routes"])
            require(total == data["total"] and data["omitted"] == 0, "usage totals reconcile")
            result.update({"total_requests": total, "task_execution_requests": sum(row["requests"] for row in data["routes"] if row["group"] == "task and execution APIs"), "omitted": data["omitted"], "reliability": data["reliability"]})
            usage.append(result)

    require(len({row["record_id"] for row in all_runs}) == len(all_runs), "distinct execution rows, excluding boundary references")
    revision = "48898ff4f11a7db476472d4069beceda9c0c54bd"
    same = sorted([row for row in all_runs if row["revision"] == revision], key=lambda row: row["finished_at"])
    passed = [row for row in same if row["quality_outcome"] == "passed"]
    require(len(passed) == 2, "two same-source positive observations")
    require(len({(row["population"], row["profile"]) for row in same}) == 1, "same-source profile alignment")
    expected = {"quality_cohorts": quality, "same_source": {"revision": revision, "runs_by_finish": same, "passing_duration_difference_ms": passed[0]["duration_ms"] - passed[1]["duration_ms"]}, "task_snapshots": tasks, "usage_snapshots": usage}
    require(fact["comparison"] == expected, "all structured figures and sampling bounds recompute from original receipts")
    print("PASS: fk627-hierarchical-resource-accounting; unique level-3 fact; two level-2 parents; adjacent acyclic lineage; local citations; eight original receipts; duration, task and request figures independently recomputed")


if __name__ == "__main__":
    main()
