"""Check the shared synthesis format before collectors read the merged graph."""

import json
from pathlib import Path


def check(path):
    if path.suffix != ".json":
        return "expected a fact.v2 JSON document"
    try:
        fact = json.loads(path.read_text(encoding="utf-8"))
    except ValueError as error:
        return str(error)
    if not isinstance(fact, dict) or fact.get("schema_version") != "fact.v2":
        return "expected a fact.v2 object"
    level = fact.get("level")
    if type(level) is not int or level < 1 or fact.get("state") != "synthesized":
        return "expected a synthesized fact with a positive integer level"
    if fact.get("id") != path.stem or not path.stem.startswith(f"level-{level}-"):
        return "filename, ID and level disagree"
    fields = ("kind", "component", "title", "summary", "why", "how", "body")
    missing = [key for key in fields if not isinstance(fact.get(key), str) or not fact[key].strip()]
    if missing:
        return "missing nonempty text for " + ", ".join(missing)
    inputs = fact.get("derived_from")
    if not isinstance(inputs, list) or not all(isinstance(item, str) and item.strip() for item in inputs):
        return "expected direct input IDs in derived_from"
    if len(set(inputs)) != len(inputs) or len(inputs) < 2 or fact["id"] in inputs:
        return "expected at least two distinct direct inputs other than this synthesis"


if __name__ == "__main__":
    root = Path(__file__).resolve().parents[2] / "docs/control-center/facts/synthesized"
    paths = sorted(path for path in root.rglob("*") if path.suffix in {".json", ".md"})
    if not paths:
        raise SystemExit("No synthesized facts found")
    errors = 0
    for path in paths:
        problem = check(path)
        if problem:
            print(f"{path.relative_to(root)}: {problem}")
            errors += 1
    if errors:
        raise SystemExit(f"{errors} invalid syntheses")
    print(f"Checked the format of {len(paths)} synthesized facts")
