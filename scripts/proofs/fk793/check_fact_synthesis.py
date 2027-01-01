"""Check prerequisite-callback synthesis lineage and saved receipt fidelity."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-3-feedback-production-callback-prerequisite"
PARENTS = {
    "level-2-failure-feedback-progress",
    "level-2-failure-feedback-return-direction",
}
ISSUES = {458: 2021, 772: 2023, 795: 2023, 980: 2023, 1039: 2024, 1049: 2024, 1105: 2024, 1133: 2024}
HORIZON = "2026-12-24T13:58:42Z"
REPOSITORY = "asynkron/protoactor-go"


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing citations within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Read saved JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Require labeled, distinct citations that resolve inside control-center."""
    paths = []
    for entry in fact["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def receipt_row(path, number, source):
    """Select one original row at the shared collection horizon."""
    receipt = read(path)
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt kind")
    require(receipt["observed_at"] == HORIZON and receipt["query"]["repository"] == REPOSITORY, "receipt provenance")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique original row")
    return rows[0]


def main():
    """Independently reconstruct the claimed hierarchy and historical projection."""
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        fact = read(relative)
        if "id" in fact:
            index.setdefault(fact["id"], []).append((relative, fact))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((path.relative_to(ROOT).as_posix(), {}))

    def resolve(identity):
        require(len(index.get(identity, [])) == 1, "unique identity: " + identity)
        return index[identity][0]

    required_paths = {BASE + "github-history.md"}

    def lineage(identity, level):
        path, node = resolve(identity)
        required_paths.add(path)
        require(node["schema_version"] == "fact.v2" and type(node["level"]) is int and node["level"] == level, "adjacent level: " + identity)
        if level == 0:
            require(node["state"] == "observed" and node["source_type"] == "github-issues" and not node.get("derived_from"), "issue leaf")
            return {identity}, set()
        require(node["state"] == "synthesized", "synthesized input")
        inputs = node["derived_from"]
        require(len(inputs) >= 2 and len(inputs) == len(set(inputs)), "distinct direct inputs")
        raw = set()
        syntheses = {identity}
        for parent in inputs:
            leaves, intermediate = lineage(parent, level - 1)
            raw.update(leaves)
            syntheses.update(intermediate)
        return raw, syntheses

    path, fact = resolve(IDENTITY)
    require(path == BASE + "facts/synthesized/" + IDENTITY + ".json", "filename/identity")
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "synthesis schema/state")
    require(type(fact["level"]) is int and fact["level"] == 3 and fact["kind"] == "synthesis", "level/kind")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == PARENTS, "exact direct parents")
    raw_by_parent = {}
    intermediate_by_parent = []
    for identity in sorted(PARENTS):
        leaves, intermediate = lineage(identity, 2)
        raw_by_parent[identity] = sorted(leaves)
        intermediate_by_parent.append(intermediate)
    groups = [set(values) for values in raw_by_parent.values()]
    unique = groups[0] | groups[1]
    shared = groups[0] & groups[1]
    shared_syntheses = intermediate_by_parent[0] & intermediate_by_parent[1]
    require(unique == {"github-issue-" + str(number) for number in ISSUES}, "eight issue ancestors")
    require(shared == {"github-issue-772", "github-issue-1105"}, "two shared raw ancestors")
    require(shared_syntheses == {"level-1-startup-request-failure-feedback"}, "shared synthesized ancestor")
    require(fact["ancestry"] == {"raw_by_parent": raw_by_parent, "shared_raw": sorted(shared), "unique_raw": sorted(unique), "shared_syntheses": sorted(shared_syntheses)}, "deduplicated ancestry projection")

    issues = []
    supporting_prs = []
    for source, numbers, projections in [("github-issues", ISSUES, issues), ("github-pull-requests", {983: 2023, 1405: 2026}, supporting_prs)]:
        for number, year in sorted(numbers.items()):
            identity = ("github-issue-" if source == "github-issues" else "github-pr-") + str(number)
            raw_path, raw = resolve(identity)
            require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed" and raw["source_type"] == source, "raw schema/state")
            require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "raw level")
            receipt_path = BASE + "evidence/" + source + "/" + source + "-" + str(year) + "-20261224t135842z.json"
            require(citations(raw) == [receipt_path], "original receipt citation")
            observation = raw["observation"]
            require(observation["observed_at"] == HORIZON and observation["repository"] == REPOSITORY, "raw provenance")
            row = receipt_row(receipt_path, number, source)
            fields = ("number", "url", "state", "state_reason", "closed_at", "closure", "related_prs") if source == "github-issues" else ("number", "url", "state", "base_branch", "merged_at", "merge_commit_sha", "related_issues")
            require(all(observation[field] == row[field] for field in fields), "raw agrees with receipt: " + identity)
            projection = {field: row[field] for field in fields}
            projection.update({"fact_id": identity, "receipt": receipt_path})
            if source == "github-issues":
                require(row["state"] == "closed" and row["state_reason"] == "completed" and row["closure"]["commit_sha"] is None, "historical completion and missing closing SHA")
                projection["saved_topic"] = observation["topic"]
            projections.append(projection)
            required_paths.update([raw_path, receipt_path])
    require(fact["retained_history"] == {"observed_at": HORIZON, "repository": REPOSITORY, "issues": issues, "supporting_prs": supporting_prs}, "receipt-faithful historical claims and saved topics")
    comparison_path, comparison = resolve("level-3-delivery-versus-actor-completion-evidence")
    required_paths.add(comparison_path)
    require(set(citations(fact)) == required_paths, "lineage, original records and comparison context cited separately")
    print("PASS: fk793; two adjacent inputs; eight deduplicated issue ancestors; shared lineage; contained citations; original issue and PR receipt projections agree")


if __name__ == "__main__":
    main()
