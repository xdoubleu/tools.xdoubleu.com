#!/usr/bin/env python3
"""Keep only the owner-chosen cards from an exported legacy factory board.

The export always contains every card; this step makes the decision explicit.
The selector file has one card per line: either the old task UUID or its old
number (T-123 or 123). Blank lines and # comments are ignored.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import uuid
from pathlib import Path
from typing import Any

NUMBER_RE = re.compile(r"^(?:[Tt]-?)?(\d+)$")


def parse_selector(raw: str) -> tuple[str, str | int]:
    token = raw.strip()
    try:
        return ("uuid", str(uuid.UUID(token)))
    except ValueError:
        pass
    match = NUMBER_RE.fullmatch(token)
    if match:
        return ("number", int(match.group(1)))
    raise ValueError(f"not a task UUID or old task number: {raw!r}")


def read_kept_file(path: str) -> list[str]:
    if path == "-":
        text = sys.stdin.read()
    else:
        text = Path(path).read_text(encoding="utf-8")
    selectors: list[str] = []
    for line_number, line in enumerate(text.splitlines(), start=1):
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        try:
            parse_selector(stripped)
        except ValueError as error:
            raise ValueError(f"{path}:{line_number}: {error}") from error
        selectors.append(stripped)
    if not selectors:
        raise ValueError("kept-cards file has no selectors; refuse an accidental empty import")
    return selectors


def filter_export(
    export: dict[str, Any], selectors: list[str]
) -> dict[str, Any]:
    if not isinstance(export, dict) or export.get("schemaVersion") != 1:
        raise ValueError("unsupported export schemaVersion")
    tasks = export.get("tasks")
    if not isinstance(tasks, list):
        raise ValueError("export tasks must be a list")
    if not selectors:
        raise ValueError("at least one kept-card selector is required")

    by_uuid: dict[str, dict[str, Any]] = {}
    by_number: dict[int, dict[str, Any]] = {}
    for task in tasks:
        if not isinstance(task, dict):
            raise ValueError("task must be an object")
        raw_id = task.get("id")
        try:
            task_uuid = str(uuid.UUID(str(raw_id)))
        except ValueError as error:
            raise ValueError(f"invalid task UUID {raw_id!r}") from error
        by_uuid[task_uuid] = task
        number = task.get("number")
        if isinstance(number, int) and not isinstance(number, bool):
            by_number[number] = task

    chosen: list[str] = []
    unknown: list[str] = []
    for raw in selectors:
        kind, value = parse_selector(raw)
        task = by_uuid.get(value) if kind == "uuid" else by_number.get(value)
        if task is None:
            unknown.append(raw)
            continue
        task_id = by_uuid_key(task)
        if task_id not in chosen:
            chosen.append(task_id)
    if unknown:
        raise ValueError("unknown kept-card selector(s): " + ", ".join(unknown))

    chosen_set = set(chosen)
    kept_tasks = [
        task for task in tasks if by_uuid_key(task) in chosen_set
    ]
    result: dict[str, Any] = {}
    for key, value in export.items():
        if key == "tasks":
            result["cardSelection"] = {
                "keptCount": len(kept_tasks),
                "selectors": selectors,
                "sourceTaskCount": len(tasks),
            }
            result["tasks"] = kept_tasks
        else:
            result[key] = value
    return result


def by_uuid_key(task: dict[str, Any]) -> str:
    return str(uuid.UUID(str(task.get("id"))))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Filter an exported legacy factory board to explicit kept cards."
    )
    parser.add_argument("input", help="full export JSON file (or - for stdin)")
    parser.add_argument(
        "--kept-cards",
        required=True,
        help="file with one kept task UUID or old number (T-123) per line",
    )
    parser.add_argument("--out", required=True, help="filtered export JSON path")
    args = parser.parse_args(argv)

    try:
        selectors = read_kept_file(args.kept_cards)
        if args.input == "-":
            export = json.load(sys.stdin)
        else:
            export = json.loads(Path(args.input).read_text(encoding="utf-8"))
        filtered = filter_export(export, selectors)
    except (OSError, json.JSONDecodeError, ValueError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 1

    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(
        json.dumps(filtered, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    selection = filtered["cardSelection"]
    print(
        f"kept {selection['keptCount']} of {selection['sourceTaskCount']} card(s)",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
