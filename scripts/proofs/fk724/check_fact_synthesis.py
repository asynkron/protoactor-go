"""Validate the mailbox comparison's saved lineage and receipt fidelity."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-mailbox-review-boundaries"
PARENTS = ["github-issue-391", "github-issue-1016"]
HORIZON = "2026-12-24T13:58:42Z"
PUBLICATION = "1043cc246474d406e35fc1075ffc1c956abe373c"
REVISION = "2742aa958cfbb2c2182dc7b33bf04fb6f83aaa21"
RECEIPTS = [
    BASE + "evidence/github-issues/github-issues-2020-20261224t135842z.json",
    BASE + "evidence/github-issues/github-issues-2024-20261224t135842z.json",
]
BLOBS = {
    BASE + "facts/raw/github-issues/github-issue-391.json": "476cb4d189614b449c626ffc0d26de84c295d004",
    BASE + "facts/raw/github-issues/github-issue-1016.json": "a05c4558362034a70f913c2cffbd3b3388e156f2",
    RECEIPTS[0]: "ea9ac8c02b7c8b7957a67f20a9bced5d7341773b",
    RECEIPTS[1]: "02affb144ba73274b0c52f1b13a7c4b222178c87",
}
CONTEXT = [
    BASE + "github-history.md",
    BASE + "facts/synthesized/level-1-github-history-snapshot-status.json",
    BASE + "facts/synthesized/level-1-github-history-issue-closure-lineage.json",
]


def require(condition, message):
    """Reject an unsupported serialized claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained evidence: " + path)
    return target


def read(path):
    """Read saved JSON as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Require unique labeled citations that resolve."""
    paths = []
    for entry in item["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def observation(identity, receipt_path, index):
    """Compare a unique level-0 observation with its original receipt row."""
    path = BASE + "facts/raw/github-issues/" + identity + ".json"
    require(index.get(identity) == [path], "unique resolving identity: " + identity)
    raw = read(path)
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "raw schema/state")
    require(raw["kind"] == "observation" and raw["source_type"] == "github-issues", "raw kind/source")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "direct level-0 observation")
    require(citations(raw) == [receipt_path], "original receipt citation")
    original = read(receipt_path)
    require(original["source"] == "github-issues" and original["schema_version"] == "github-issues.v1", "receipt kind")
    require(original["observed_at"] == HORIZON, "receipt horizon")
    require(original["query"]["repository"] == "asynkron/protoactor-go", "receipt repository")
    number = int(identity.split("-")[-1])
    rows = [row for row in original["data"] if row["number"] == number]
    require(len(rows) == 1, "unique original row")
    row = rows[0]
    observed = raw["observation"]
    fields = ["number", "url", "state", "created_at", "updated_at", "closed_at", "state_reason", "closure", "related_prs"]
    require(all(observed[field] == row[field] for field in fields), "original status/relationship fidelity: " + identity)
    require(bool(observed["topic"].strip()) and observed["status"] == row["state"], "saved topic/status")
    require(observed["observed_at"] == HORIZON and observed["repository"] == original["query"]["repository"], "observation scope")
    require(row["state"] == "closed" and row["state_reason"] == "completed", "completed closure")
    require(row["closure"]["commit_sha"] is None and row["related_prs"] == [], "absent recorded repair links")
    return {
        "fact_id": identity,
        "receipt_path": receipt_path,
        "query": original["query"],
        "limitations": original["limitations"],
        "observation": observed,
    }


def main():
    """Validate metadata, adjacent lineage, citations and saved projections."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "fact state/kind")
    require(type(fact["level"]) is int and fact["level"] == 1, "adjacent synthesis level")
    require(fact["derived_from"] == PARENTS and len(set(PARENTS)) == 2, "exact distinct direct parents")
    require("outcome" not in fact, "omit outcome")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    index = {}
    wanted = PARENTS + [IDENTITY]
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        identity = json.loads(path.read_text(encoding="utf-8")).get("id")
        if identity in wanted:
            index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if identity in wanted:
                    index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    require(index.get(IDENTITY) == [BASE + "facts/synthesized/" + IDENTITY + ".json"], "unique synthesis identity")
    expected = [observation(identity, path, index) for identity, path in zip(PARENTS, RECEIPTS)]
    require(fact["comparison"] == {"observed_at": HORIZON, "issues": expected}, "published projections equal saved sources and original receipts")
    require(set(citations(fact)) == set(BLOBS) | set(CONTEXT), "complete cited inputs and context")
    require(fact["input_provenance"] == {"publication_commit": PUBLICATION, "verified_at_revision": REVISION, "git_blobs": BLOBS}, "inspected immutable provenance")
    print("PASS: fk724-synthesis-lineage-evidence-fidelity; unique adjacent parents; resolving citations; original issue receipt fidelity")


if __name__ == "__main__":
    main()
