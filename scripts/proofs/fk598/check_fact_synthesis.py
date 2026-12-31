"""Validate the saved PubSub comparison without executing repository code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-pubsub-review-boundaries"
PARENTS = ["github-issue-1007", "github-issue-1011"]
RECEIPT = BASE + "evidence/github-issues/github-issues-2023-20261224t135842z.json"
PUBLICATION = "1043cc246474d406e35fc1075ffc1c956abe373c"
# Git blob identities inspected at PUBLICATION and the task base; not runtime IDs.
BLOBS = {
    BASE + "facts/raw/github-issues/github-issue-1007.json": "b3153b2f5031a5816958a06f66d3cf7d3dbe26c1",
    BASE + "facts/raw/github-issues/github-issue-1011.json": "6fd2c8c89d319345e4cc08c0cddb867a8b5051f8",
    RECEIPT: "aae2d74b101493e7ed181723b8bf0993beeb0eb0",
}
CONTEXT = [
    BASE + "github-history.md",
    BASE + "facts/synthesized/level-1-github-history-snapshot-status.json",
    BASE + "facts/synthesized/level-1-github-history-issue-closure-lineage.json",
]
TOPICS = [
    "The proposal called for explicit topic actor registration to prevent nodes without a configured persistence store from silently spawning nonpersistent topic actors.",
    "The report described how a slow subscriber could delay delivery of the next batch in PubSubMemberDeliveryActor.",
]


def require(condition, message):
    """Reject a source claim that does not match the retained evidence."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    """Read a contained saved JSON document as data."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return json.loads(target.read_text(encoding="utf-8"))


def citations(item):
    """Resolve each labeled local citation without following external URLs."""
    paths = []
    for entry in item["evidence"]:
        path = entry["path"]
        target = (ROOT / path).resolve()
        require(ROOT in target.parents and target.is_file(), "resolving citation: " + path)
        require(bool(entry["label"].strip()), "citation label")
        paths.append(path)
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def seconds(timestamp):
    """Compare UTC seconds only within the explicitly retained closure day."""
    match = re.fullmatch(r"2026-01-16T(\d{2}):(\d{2}):(\d{2})Z", timestamp)
    require(match is not None, "closure date and UTC format")
    hour, minute, second = [int(value) for value in match.groups()]
    require(hour < 24 and minute < 60 and second < 60, "valid closure time")
    return hour * 3600 + minute * 60 + second


def main():
    """Recompute adjacent lineage, receipt agreement and comparison arithmetic."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity and schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison" and fact["level"] == 1, "level-1 comparison")
    require(fact["derived_from"] == PARENTS, "exactly the two named direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    cited = citations(fact)
    require(set(cited) == set(BLOBS) | set(CONTEXT), "parents, receipt and bounded context citations only")
    require(fact["input_provenance"] == {
        "publication_commit": PUBLICATION,
        "git_blobs": BLOBS,
    }, "immutable publication references (not measured runtime identity)")
    receipt = read(RECEIPT)
    require(receipt["schema_version"] == "github-issues.v1" and receipt["source"] == "github-issues", "receipt identity")
    require(receipt["observed_at"] == "2026-12-24T13:58:42Z", "observation horizon")
    query = receipt["query"]
    require(query["repository"] == "asynkron/protoactor-go" and query["record_type"] == "issue" and query["state"] == "all", "collection population")
    require(query["created_from"] == "2023-01-01T00:00:00Z" and query["created_through"] == "2023-12-31T23:59:59Z", "collection creation window")
    observations = []
    for identity, topic in zip(PARENTS, TOPICS):
        path = BASE + "facts/raw/github-issues/" + identity + ".json"
        raw = read(path)
        require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "parent identity")
        require(raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "adjacent level-0 leaf; acyclic lineage")
        require(raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "github-issues", "observed GitHub parent")
        require(citations(raw) == [RECEIPT], "shared receipt lineage")
        observation = raw["observation"]
        require(observation["number"] == int(identity.split("-")[-1]), "parent issue number")
        matches = [row for row in receipt["data"] if row["number"] == observation["number"]]
        require(len(matches) == 1, "one original issue record")
        record = matches[0]
        for field in ("number", "closed_at", "closure", "created_at", "updated_at", "related_prs", "state", "state_reason", "url"):
            require(observation[field] == record[field], "raw/receipt agreement: " + field)
        require(observation["status"] == record["state"] == "closed" and record["state_reason"] == "completed", "contrary closure evidence")
        require(record["closure"]["commit_sha"] is None and record["related_prs"] == [], "no saved closing commit or related PR")
        require(observation["observed_at"] == receipt["observed_at"] and observation["repository"] == query["repository"], "observation provenance")
        require(observation["topic"] == topic, "historical topic retained in direct fact")
        observations.append({"fact_id": identity, "observation": observation})
    first, second = [row["observation"] for row in observations]
    closure_gap = seconds(first["closed_at"]) - seconds(second["closed_at"])
    offsets = {row["fact_id"]: seconds(row["observation"]["closure"]["at"]) - seconds(row["observation"]["closed_at"]) for row in observations}
    require(closure_gap == 3 and offsets == {PARENTS[0]: 0, PARENTS[1]: 1}, "closed_at precedence and distinct timeline times")
    require(fact["comparison"] == {
        "observed_at": receipt["observed_at"],
        "query": query,
        "limitations": receipt["limitations"],
        "observations": observations,
        "closed_at_gap_seconds": closure_gap,
        "timeline_offset_seconds": offsets,
    }, "published structured claims independently agree with saved inputs")
    print("PASS: fk598-pubsub-synthesis-source-state; two level-0 parents; resolving citations; receipt agreement; closure gap 3s; timeline offsets 0s/1s; publication references")


if __name__ == "__main__":
    main()
