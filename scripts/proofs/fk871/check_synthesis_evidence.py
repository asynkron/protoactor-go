"""Validate saved lineage and receipt claims; never execute historical quality."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = "docs/control-center/"
IDENTITY = "level-3-quality-failure-inquiry-prerequisites"
PARENTS = ["level-2-quality-cross-outcome-task-omissions",
           "level-2-quality-diagnostic-selection"]
CONTEXT = ["level-3-quality-population-diagnostic-selection",
           "level-2-later-pass-earlier-evidence-questions",
           "level-1-quality-failed-task-query-omission"]


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(relative):
    path = ROOT / relative
    require(path.resolve().is_relative_to(ROOT) and path.is_file() and not path.is_symlink(),
            "Expected contained regular source: " + relative)
    return json.loads(path.read_text(encoding="utf-8"))


def synthesis_path(identity):
    return CENTER + "facts/synthesized/" + identity + ".json"


def leaves(identity, level):
    path = synthesis_path(identity) if level else CENTER + "facts/raw/quality/" + identity + ".json"
    fact = read(path)
    require(fact["id"] == identity and fact["schema_version"] == "fact.v2"
            and type(fact["level"]) is int and fact["level"] == level, "Lineage identity/level")
    require(fact["state"] == ("synthesized" if level else "observed"), "Lineage state")
    if not level:
        require(not fact.get("derived_from"), "Observed leaf has parents")
        return {identity}
    parents = fact["derived_from"]
    require(len(parents) >= 2 and len(parents) == len(set(parents)), "Distinct adjacent inputs")
    result = set()
    for parent in parents:
        result.update(leaves(parent, level - 1))
    return result


def main():
    fact = read(synthesis_path(IDENTITY))
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2"
            and fact["level"] == 3 and fact["state"] == "synthesized"
            and fact["kind"] == "synthesis" and fact["derived_from"] == PARENTS,
            "Exact level-3 publication and direct parents")
    ancestry = [leaves(parent, 2) for parent in PARENTS]
    raw_ids = sorted(ancestry[0].union(ancestry[1]))
    require(len(raw_ids) == 8 and not ancestry[0].intersection(ancestry[1]), "Eight raw observations")
    cited = [item["path"] for item in fact["evidence"]]
    expected_citations = [synthesis_path(identity) for identity in PARENTS + CONTEXT]
    for identity in raw_ids:
        expected_citations.extend([CENTER + "facts/raw/quality/" + identity + ".json",
                                   CENTER + "evidence/quality/" + identity + ".json"])
    require(len(cited) == len(set(cited)) and set(cited) == set(expected_citations), "Separate exact citations")
    for path in cited:
        read(path)

    receipts, rows, collections = {}, {}, []
    for identity in raw_ids:
        raw = read(CENTER + "facts/raw/quality/" + identity + ".json")
        receipt_path = CENTER + "evidence/quality/" + identity + ".json"
        receipt = read(receipt_path)
        receipts[identity] = receipt
        require(receipt_path in [item["path"] for item in raw["evidence"]], "Original receipt link")
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "Quality receipt")
        observation = raw["observation"]
        cohort = receipt["data"]["runs"]
        outcomes = {}
        for row in cohort:
            require(row["record_id"] not in rows, "Distinct incremental execution rows")
            rows[row["record_id"]] = row
            outcomes[row["quality_outcome"]] = outcomes.get(row["quality_outcome"], 0) + 1
            require(row["parser_status"] == "unknown" and row["finished_at"] < receipt["observed_at"],
                    "Unknown parser and separate collection chronology")
        require(observation["observed_at"] == receipt["observed_at"] and observation["run_count"] == len(cohort)
                and observation["outcomes"] == outcomes, "Raw/receipt agreement")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None
                and receipt["data"]["failure_signatures"] == [], "Diagnostic limits")
        query = receipt["query"]
        require(query["days"] == 3 and query["limit"] == 50 and query["has_more"] is False, "Retained query bounds")
        collections.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": query,
                            "limitations": receipt["limitations"],
                            "record_ids": sorted(row["record_id"] for row in cohort)})

    def later_passes(identity):
        original = rows[identity]
        return sorted(row["record_id"] for row in rows.values()
                      if all(row[key] == original[key] for key in ("revision", "population", "profile"))
                      and row["finished_at"] > original["finished_at"] and row["quality_outcome"] == "passed")

    require(len(rows) == 84, "84 incremental rows; boundaries add no executions")
    require((rows[14004]["population"], rows[14004]["profile"], rows[14004]["quality_outcome"],
             rows[14004]["revision"]) == ("task", "run-quality", "real_verification_failure",
                                         "88806f01d923682a38653f54498fee7f4909905a"), "Saved task failure")
    require(rows[13896]["quality_outcome"] == "real_verification_failure"
            and rows[13586]["quality_outcome"] == "quality_evidence_unavailable"
            and rows[13934]["quality_outcome"] == "passed", "Contrasting recorded outcomes")
    require(later_passes(14004) == [] and later_passes(13586) == []
            and later_passes(13896) == [13898], "Bounded successor distinctions")
    omissions = []
    for identity, missing_id, overlap_id in [("quality-20270101t093356z", 13934, 13928),
                                             ("quality-20270101t234542z", 14004, 14003)]:
        receipt = receipts[identity]
        recovery = receipt["query"]["checkpoint_recovery"]
        require(recovery == {"missing_record_id": missing_id, "overlap_record_id": overlap_id}, "Explicit omission")
        cohort = receipt["data"]["runs"]
        require(missing_id not in [row["record_id"] for row in cohort], "Missing row remains absent")
        require(rows[overlap_id]["finished_at"] < rows[missing_id]["finished_at"] < receipt["observed_at"], "Older overlap")
        boundary = receipt["data"]["retained_main_boundary"]
        require(boundary["record_id"] == overlap_id and boundary == {key: rows[overlap_id][key] for key in boundary},
                "Boundary repeats saved main row")
        require(all(row["population"] == "main" and row["profile"] == "main-evidence"
                    and row["quality_outcome"] == "passed" and row["revision"] != rows[missing_id]["revision"]
                    for row in cohort), "Contrary main passes cannot answer missing task chronology")
        omissions.append({"fact_id": identity, "recovery": recovery, "boundary": boundary,
                          "later_same_population_profile_revision_pass_ids": later_passes(missing_id)})
    boundary = receipts["quality-20270101t030251z"]["data"]["retained_main_boundary"]
    require(boundary["record_id"] == 13896 and boundary == {key: rows[13896][key] for key in boundary},
            "Shared cross-parent boundary is not independent corroboration")
    cases = []
    for identity in [14004, 13896, 13586]:
        case = {"record_id": identity, "recorded_outcome": rows[identity]["quality_outcome"],
                "proposed_historical_check": "recover_outcome_before_failure_classification" if identity == 13586 else "explain_classified_failure",
                "later_same_population_profile_revision_pass_ids": later_passes(identity)}
        if identity == 14004:
            case["query_restoration_required_to_propose_historical_check"] = False
            case["latest_task_result"] = "unestablished"
        cases.append(case)
    expected = {
        "ancestry": {"by_parent": [{"parent_id": parent, "raw_ids": sorted(ancestry[index])}
                                    for index, parent in enumerate(PARENTS)],
                     "shared_raw_ids": sorted(ancestry[0].intersection(ancestry[1])),
                     "unique_raw_ids": raw_ids, "incremental_execution_count": len(rows)},
        "collections": collections,
        "examples": [rows[identity] for identity in [13578, 13586, 13587, 13896, 13898, 13934, 14004]],
        "omissions": omissions, "inquiry_cases": cases,
    }
    require(fact["comparison"] == expected, "Every structured receipt claim and proposed inquiry label")
    print("PASS: fk871 evidence; adjacent lineage; eight original observations; 84 distinct rows; citations; omission and outcome distinctions; shared boundary; bounded successors. Novelty and inquiry precedence require editorial review.")


if __name__ == "__main__":
    main()
