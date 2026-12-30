"""Check the saved synthesis's lineage and receipt projections without execution."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-4-quality-effort-ledger-reconciliation"
PARENTS = ["level-3-quality-continuity-coverage-attribution", "level-3-automation-resource-accounting"]
CONTEXT = ["level-2-quality-evidence-continuity", "level-2-delivery-and-verification-populations", "level-3-open-cohort-delivery-evidence"]
PUBLICATIONS = {
    PARENTS[0]: "a9d1fc315a068872d6e59e2633f60b6fd7690b9e",
    PARENTS[1]: "f18ec3546a88f5945ffd40d808bd2914e339354a",
    "quality-20261227t141431z": "c16727469ae4ff908e89eed9b42863ccdfb1d427",
    "quality-20261227t204120z": "47d5771a9d0686491a3da57f90168211af5347d2",
    "quality-20261228t231142z": "5394dcf4bb1ecbd81764e3f732114ace3c1a9aff",
    "quality-20261229t054136z": "f0410aadb5688086f4ee59ff92357618060cf697",
    "quality-20261229t120606z": "f700cfaa1e4451c3d310e7f22ff0e46f8d679d06",
    "test-coverage-20261228t005609z": "1876e903330b8fd49ac00cea5f7463485cc2410f",
    "test-coverage-20261229t011601z": "20c96577549dbca5e94983273ff40dcb3843f890",
    "task-history-20261223t033204z": "9acd72e22bd929534ceee9e04a1222bf9a4cb984",
    "task-history-20261223t094146z": "d6a1a31263fddd33b684502c9cace2974b8f7056",
    "usage-20261225t092702z": "98bbc722aa67db094bbab365dc6129c827323304",
    "usage-20261226t063154z": "84d982f7903e7c9bbb7d0560db3c2112d4580f7e",
}


def require(condition, message):
    """Reject an unsupported published claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve regular inputs confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON only as data; never import repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Require unique, labeled, resolving local evidence."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and bool(entry["label"].strip()), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique evidence: " + item["id"])
    return paths


def counts(rows, field):
    """Count original receipt values independently of parent projections."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    """Recompute adjacent ancestry, execution membership and continuity examples."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 4, "level 4")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents, no outcome")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append((path.relative_to(ROOT).as_posix(), item))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((path.relative_to(ROOT).as_posix(), {"id": identity}))

    def visit(identity, active):
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        item = index[identity][0][1]
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int and item["level"] >= 0, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        paths = citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            path, parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1 and path in paths, "cited adjacent parent")
            leaves.update(visit(parent_id, active + [identity]))
        return leaves if parents else {identity}

    leaves = visit(IDENTITY, [])
    parent_leaves = {identity: visit(identity, []) for identity in PARENTS}
    require(leaves == set(PUBLICATIONS) - set(PARENTS), "exact eleven raw ancestors")
    shared = parent_leaves[PARENTS[0]] & parent_leaves[PARENTS[1]]
    require(shared == {"quality-20261228t231142z", "quality-20261229t054136z"}, "two shared raw ancestors")
    paths = [index[identity][0][0] for identity in PARENTS + CONTEXT]
    provenance = [{"path": index[identity][0][0], "publication_commit": PUBLICATIONS[identity]} for identity in PARENTS]
    cohorts = []
    rows_by_id = {}
    ids_by_raw = {}
    receipts = {}
    for identity in sorted(leaves):
        raw_path, raw = index[identity][0]
        source = raw["source_type"]
        receipt_path = BASE + "evidence/" + source + "/" + identity + ".json"
        receipt = read(receipt_path)
        require(raw["state"] == "observed" and raw["kind"] == "observation", "raw state/kind")
        require(citations(raw) == [receipt_path], "raw original receipt link")
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt type")
        require(raw["observation"]["observed_at"] == receipt["observed_at"], "raw collection identity")
        paths.extend([raw_path, receipt_path])
        provenance.extend({"path": path, "publication_commit": PUBLICATIONS[identity]} for path in (raw_path, receipt_path))
        if source != "quality":
            continue
        receipts[identity] = receipt
        rows = receipt["data"]["runs"]
        ids = {row["record_id"] for row in rows}
        require(len(ids) == len(rows), "unique execution IDs within original cohort")
        ids_by_raw[identity] = ids
        for row in rows:
            require(row["record_id"] not in rows_by_id or rows_by_id[row["record_id"]] == row, "consistent repeated execution")
            rows_by_id[row["record_id"]] = row
        cohorts.append({"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "record_ids": sorted(ids), "retained_main_boundary": receipt["data"]["retained_main_boundary"], "failure_signatures": receipt["data"]["failure_signatures"]})

    parent_ids = {identity: set().union(*(ids_by_raw[raw] for raw in parent_leaves[identity] if raw in ids_by_raw)) for identity in PARENTS}
    shared_ids = parent_ids[PARENTS[0]] & parent_ids[PARENTS[1]]
    rows = list(rows_by_id.values())
    strata = [{"population": population, "profile": profile, "record_ids": sorted(row["record_id"] for row in rows if (row["population"], row["profile"]) == (population, profile))} for population, profile in sorted({(row["population"], row["profile"]) for row in rows})]
    missing_query = receipts["quality-20261229t054136z"]
    recovery = missing_query["query"]["checkpoint_recovery"]
    missing = rows_by_id[recovery["missing_record_id"]]
    require(missing["record_id"] not in ids_by_raw["quality-20261229t054136z"], "query absence distinct from saved outcome")
    require(missing["quality_outcome"] == "passed" and recovery["overlap_record_id"] in rows_by_id, "saved positive outcome and retained overlap")
    source = rows_by_id[13586]["revision"]
    chronology = sorted((row for row in rows if row["revision"] == source), key=lambda row: row["finished_at"])
    require([row["record_id"] for row in chronology] == [13578, 13586], "exact same-source chronology")
    require([row["quality_outcome"] for row in chronology] == ["passed", "quality_evidence_unavailable"], "pass followed by unavailable quality")
    require(chronology[-1]["duration_ms"] > 0, "positive elapsed observation retained separately from resources")
    latest = max(rows, key=lambda row: row["finished_at"])
    require(latest["record_id"] == 13587 and latest["quality_outcome"] == "passed" and latest["revision"] != source, "contrary later pass at another source")
    require(rows_by_id[13490]["revision"] == rows_by_id[13491]["revision"] and rows_by_id[13491]["quality_outcome"] == "passed", "contrary same-source recovery example")
    expected = {
        "ancestry": {"raw_by_parent": {identity: sorted(parent_leaves[identity]) for identity in PARENTS}, "shared_raw": sorted(shared), "unique_raw": sorted(leaves)},
        "quality_cohorts": cohorts,
        "execution_accounting": {"parent_record_ids": {identity: sorted(parent_ids[identity]) for identity in PARENTS}, "shared_record_ids": sorted(shared_ids), "unique_record_ids": sorted(rows_by_id), "run_count": len(rows), "quality_outcomes": counts(rows, "quality_outcome"), "execution_states": counts(rows, "state"), "parser_statuses": counts(rows, "parser_status"), "strata": strata},
        "continuity_examples": {"missing_query_receipt": BASE + "evidence/quality/quality-20261229t054136z.json", "checkpoint_recovery": recovery, "saved_missing_execution": missing, "same_source_chronology": chronology, "global_latest_execution": latest, "earlier_unavailable_then_pass": [rows_by_id[13490], rows_by_id[13491]]},
    }
    require(fact["comparison"] == expected, "all published projections and sets agree with original receipts")
    require(fact["input_provenance"] == provenance, "publication identities checked at Build base")
    require(set(citations(fact)) == set(paths), "parents, supporting ancestors, original receipts and context")
    require([len(parent_ids[identity]) for identity in PARENTS] == [27, 36] and len(shared_ids) == 20 and len(rows) == 43, "deduplicated execution union")
    require(counts(rows, "quality_outcome") == {"passed": 40, "quality_evidence_unavailable": 3}, "separate outcome count")
    for identity in CONTEXT:
        require(len(index.get(identity, [])) == 1, "unique context identity")
    for identity, entries in index.items():
        for _, other in entries:
            if identity != IDENTITY and other.get("state") == "synthesized":
                require(set(other.get("derived_from", [])) != set(PARENTS), "no existing identical direct synthesis")
    print("PASS: fk708-synthesis-lineage-evidence-fidelity; adjacent acyclic lineage; 11 raw ancestors (2 shared); 43 unique executions (20 shared); resolving citations; original-receipt projections, recovery and availability distinctions")


if __name__ == "__main__":
    main()
