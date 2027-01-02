"""Validate the saved lineage and deletion-adjusted line accounting for fk875."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACTS = "docs/control-center/facts/"
IDS = (
    "git-1612330995054d7a0192044420fbe20ee16829f7",
    "git-58b129185b08983f3e58f86bf0c8b75d3536ecdd",
)
SUBJECT = "level-1-git-proof-retained-line-balance"
CONTEXT = (
    "level-1-git-proof-addition-concentration",
    "level-1-git-proof-addition-distribution",
    "level-2-tooling-measurement-reconciliation",
)


def read(path):
    return json.loads((ROOT / path).read_text(encoding="utf-8"))


fact = read(FACTS + "synthesized/" + SUBJECT + ".json")
assert fact["id"] == SUBJECT
assert fact["schema_version"] == "fact.v2"
assert fact["state"] == "synthesized" and fact["kind"] == "comparison"
assert fact["level"] == 1 and fact["derived_from"] == list(IDS)
assert fact["comparison"]["path_prefix"] == "scripts/proofs/"
snapshots = fact["comparison"]["snapshots"]
assert len(snapshots) == len(IDS)
citations = [entry["path"] for entry in fact["evidence"]]
assert len(citations) == len(set(citations))
required_citations = []
receipts = []
sha_sets = []
for input_id, snapshot in zip(IDS, snapshots):
    raw_path = FACTS + "raw/git/" + input_id + ".json"
    receipt_path = "docs/control-center/evidence/git/" + input_id + ".json"
    required_citations.extend([raw_path, receipt_path])
    raw = read(raw_path)
    receipt = read(receipt_path)
    receipts.append(receipt)
    assert raw["id"] == input_id and raw["schema_version"] == "fact.v2"
    assert raw["level"] == fact["level"] - 1
    assert raw["state"] == "observed" and raw["source_type"] == "git"
    assert receipt_path in [entry["path"] for entry in raw["evidence"]]
    assert receipt["schema_version"] == "git-history.v1"
    observation = raw["observation"]
    for boundary in ("base_exclusive", "through_inclusive"):
        assert receipt[boundary] == observation[boundary]
    assert input_id == "git-" + receipt["through_inclusive"]
    commits = receipt["commits"]
    shas = {commit["sha"] for commit in commits}
    sha_sets.append(shas)
    assert len(shas) == len(commits) == observation["commit_count"]
    assert commits[-1]["sha"] == receipt["through_inclusive"]
    assert commits[-1]["committed_at"] == observation["observed_at"]
    changes = [change for commit in commits for change in commit["changes"]]
    for change in changes:
        for field in ("added", "deleted"):
            assert type(change[field]) is int and change[field] >= 0
    added = sum(change["added"] for change in changes)
    deleted = sum(change["deleted"] for change in changes)
    proof = [change for change in changes if change["path"].startswith("scripts/proofs/")]
    proof_added = sum(change["added"] for change in proof)
    proof_deleted = sum(change["deleted"] for change in proof)
    assert added == observation["lines_added"]
    assert deleted == observation["lines_deleted"]
    assert len({change["path"] for change in changes}) == observation["distinct_paths"]
    assert sum(any(not change["path"].startswith("docs/") for change in commit["changes"]) for commit in commits) == observation["commits_outside_docs"]
    balance = added - deleted
    proof_balance = proof_added - proof_deleted
    assert balance > 0 and 2 * proof_balance > balance
    assert snapshot == {
        "input_id": input_id,
        "raw_fact": raw_path,
        "receipt": receipt_path,
        "observation": observation,
        "policy": receipt["policy"],
        "retained_commit_time_first": commits[0]["committed_at"],
        "retained_commit_time_last": commits[-1]["committed_at"],
        "proof_additions": proof_added,
        "proof_deletions": proof_deleted,
        "retained_line_balance": balance,
        "proof_line_balance": proof_balance,
        "other_line_balance": balance - proof_balance,
        "proof_balance_share": {"numerator": proof_balance, "denominator": balance},
    }
    print(f"{input_id}: proof balance {proof_balance}/{balance}; strict majority")
for context_id in CONTEXT:
    path = FACTS + "synthesized/" + context_id + ".json"
    required_citations.append(path)
    assert read(path)["id"] == context_id
assert set(citations) == set(required_citations)
assert receipts[0]["through_inclusive"] == receipts[1]["base_exclusive"]
assert receipts[0]["policy"] == receipts[1]["policy"]
assert sha_sets[0].isdisjoint(sha_sets[1])
print("Validated adjacent lineage, separate citations, raw/receipt agreement and retained balances")
