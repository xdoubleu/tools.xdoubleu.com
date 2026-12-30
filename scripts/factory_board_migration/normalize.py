#!/usr/bin/env python3
"""Turn exported legacy factory cards into Todos board-hook payloads.

The hook contract (PR #4470) accepts one envelope per POST:
  externalId, title, description, section, labels, priority, comment
Cards are matched by externalId, which is the old task UUID. Comments are
separate POSTs with the same externalId and a comment body, so old comments
keep their actor and timestamp inside the text because the envelope has no
author or timestamp fields.
"""

from __future__ import annotations

import argparse
import json
import sys
import uuid
from pathlib import Path
from typing import Any

MAX_EXTERNAL_ID_RUNES = 200
MAX_TITLE_RUNES = 500
MAX_DESCRIPTION_RUNES = 10000
MAX_COMMENT_RUNES = 10000
MAX_LABEL_RUNES = 100
MAX_LABELS = 50
MAX_PRIORITY = 4

# Keep this snapshot in sync with the contract used by the hook.
ALLOWED_PAYLOAD_KEYS = {
    "externalId",
    "title",
    "description",
    "section",
    "labels",
    "priority",
    "comment",
}

SECTIONS = (
    "Backlog",
    "Ready",
    "In progress",
    "In review",
    "Needs you",
    "Testing",
    "Done",
)

PRIORITY_MAP = {"p0": 4, "p1": 3, "p2": 2}

STATUS_SECTIONS = {
    "backlog": "Backlog",
    "ready": "Ready",
    "in_progress": "In progress",
    "in_review": "In review",
    "needs_you": "Needs you",
    "testing": "Testing",
    "done": "Done",
}

LIMITATIONS = [
    "Old task numbers are not imported; externalId is the old task UUID and "
    "T-<number> is kept only as text in the description.",
    "Todos task completed_at is not settable by the board hook; old done "
    "cards land in the Done section but are not marked completed.",
    "The hook has no comment author or timestamp fields; each imported "
    "comment starts with its legacy actor and timestamp.",
    "Linked PRs, signals, waits and job summaries are preserved in the "
    "description (overflowing into continuation comments), because the hook "
    "has no relation fields.",
]


def rune_len(value: str) -> int:
    return len(value)


def truncate(value: str, limit: int, suffix: str = "") -> str:
    if rune_len(value) <= limit:
        return value
    room = limit - rune_len(suffix)
    if room <= 0:
        return suffix[:limit]
    return value[:room] + suffix


def split_runes(text: str, limit: int) -> list[str]:
    """Split without losing a character, preferring newlines near the end."""
    if not text:
        return [""]
    chunks: list[str] = []
    start = 0
    total = len(text)
    while start < total:
        end = min(start + limit, total)
        if end < total:
            newline = text.rfind("\n", start, end)
            if newline >= start + limit // 2:
                end = newline + 1
        chunks.append(text[start:end])
        start = end
    return chunks


def section_for(task: dict[str, Any]) -> str:
    status = str(task.get("status", ""))
    if status == "waiting":
        wait = task.get("wait") or {}
        if not wait:
            return "Backlog"
        kind = wait.get("kind")
        set_by = wait.get("setBy")
        if kind == "pull_request":
            return "In review"
        if kind == "owner":
            return "Needs you"
        if set_by in ("system:waiting", "system:job-image"):
            return "In progress"
        return "Ready"
    if status not in STATUS_SECTIONS:
        raise ValueError(f"unknown legacy task status: {status!r}")
    return STATUS_SECTIONS[status]


def mapped_priority(task: dict[str, Any]) -> tuple[str, int]:
    raw = task.get("priority")
    if not isinstance(raw, str) or raw not in PRIORITY_MAP:
        raise ValueError(f"unknown legacy task priority: {raw!r}")
    return raw, PRIORITY_MAP[raw]


def normalize_labels(
    raw_labels: Any,
) -> tuple[list[str], list[str]]:
    if raw_labels is None:
        return [], []
    if not isinstance(raw_labels, list):
        raise ValueError("legacy labels must be a list")
    labels: list[str] = []
    omitted: list[str] = []
    seen: set[str] = set()
    for raw in raw_labels:
        name = str(raw).strip()
        if not name:
            continue
        key = name.casefold()
        if key in seen:
            continue
        seen.add(key)
        if rune_len(name) > MAX_LABEL_RUNES or len(labels) >= MAX_LABELS:
            omitted.append(name)
            continue
        labels.append(name)
    return labels, omitted


def format_line(label: str, value: Any) -> str | None:
    if value is None or value == "" or value == []:
        return None
    if isinstance(value, (dict, list)):
        rendered = json.dumps(value, ensure_ascii=False, sort_keys=True)
    else:
        rendered = str(value)
    return f"{label}: {rendered}"


def build_metadata(
    task: dict[str, Any],
    *,
    section: str,
    old_priority: str,
    priority: int,
    omitted_labels: list[str],
    original_title: str | None,
) -> str:
    number = task.get("number")
    old_number = f"T-{number}" if number is not None else "T-?"
    external_id = str(task.get("id"))
    lines = [
        "---",
        f"Legacy factory card {old_number} (externalId {external_id})",
        f"Old status: {task.get('status')} -> Todos section: {section}",
        f"Old priority: {old_priority} -> Todos priority: {priority}",
    ]
    for label, value in (
        ("Created", task.get("createdAt")),
        ("Created by", task.get("createdBy")),
        ("Updated", task.get("updatedAt")),
        ("Body edited by", task.get("bodyEditedBy")),
        ("Body edited channel", task.get("bodyEditedChannel")),
    ):
        line = format_line(label, value)
        if line:
            lines.append(line)
    repo = task.get("repo")
    if isinstance(repo, dict) and (repo.get("owner") or repo.get("name")):
        lines.append(f"Repo: {repo.get('owner', '')}/{repo.get('name', '')}")
    for label, key in (
        ("Pickup blocked", "pickupBlocked"),
        ("Merge sha", "mergeSha"),
        ("Reporter", "reporterId"),
        ("Reporter notified at", "reporterNotifiedAt"),
    ):
        line = format_line(label, task.get(key))
        if line:
            lines.append(line)
    if original_title is not None:
        lines.append(f"Original title: {original_title}")
    if omitted_labels:
        lines.append(
            "Other legacy labels (not representable in Todos): "
            + ", ".join(omitted_labels)
        )

    wait = task.get("wait")
    if isinstance(wait, dict) and wait:
        lines.append("Legacy wait:")
        for label, key in (
            ("kind", "kind"),
            ("task numbers", "taskNumbers"),
            ("text", "text"),
            ("review at", "reviewAt"),
            ("set by", "setBy"),
            ("set at", "setAt"),
            ("PR url", "prUrl"),
            ("branch", "branch"),
            ("head sha", "headSha"),
            ("resume count", "resumeCount"),
            ("parked at", "parkedAt"),
        ):
            line = format_line(f"  wait.{label}", wait.get(key))
            if line:
                lines.append(line)

    signals = task.get("signals") or []
    if signals:
        lines.append(f"Legacy signals ({len(signals)}):")
        for signal in signals:
            if not isinstance(signal, dict):
                lines.append(f"- {signal}")
                continue
            parts = []
            for key in (
                "source",
                "externalId",
                "url",
                "state",
                "closedAt",
                "closedReason",
                "createdAt",
                "updatedAt",
            ):
                value = signal.get(key)
                if value is not None and value != "":
                    parts.append(f"{key}={value}")
            lines.append("- " + (" ".join(parts) if parts else "(empty)"))

    pull_requests = task.get("linkedPullRequests") or []
    if pull_requests:
        lines.append(f"Legacy linked pull requests ({len(pull_requests)}):")
        for pull in pull_requests:
            if not isinstance(pull, dict):
                lines.append(f"- {pull}")
                continue
            url = pull.get("url", "")
            parts = []
            for key in (
                "state",
                "ci",
                "review",
                "mergeable",
                "unmergeableSince",
                "checkedAt",
            ):
                value = pull.get(key)
                if value is not None and value != "":
                    parts.append(f"{key}={value}")
            suffix = f" ({' '.join(parts)})" if parts else ""
            lines.append(f"- {url}{suffix}")

    jobs = task.get("jobs") or []
    if jobs:
        lines.append(f"Legacy jobs ({len(jobs)}):")
        for job in jobs:
            if not isinstance(job, dict):
                lines.append(f"- {job}")
                continue
            parts = []
            for key in (
                "id",
                "status",
                "branch",
                "prUrl",
                "prState",
                "outcome",
                "createdBy",
                "createdAt",
                "startedAt",
                "finishedAt",
                "harness",
                "model",
                "finishedHarness",
                "finishedModel",
                "parentJobId",
                "limited",
                "routine",
                "alertKey",
            ):
                value = job.get(key)
                if value is not None and value != "" and value is not False:
                    parts.append(f"{key}={value}")
            lines.append("- " + (" ".join(parts) if parts else "(empty)"))

    return "\n".join(lines)


def comment_messages(
    header: str, body: str, limit: int = MAX_COMMENT_RUNES
) -> list[str]:
    header = truncate(header.strip(), min(1000, limit))
    body = body.strip()
    single = header if not body else f"{header}\n\n{body}"
    if rune_len(single) <= limit:
        return [single]

    max_header = rune_len(header) + len(" (continued 999/999)")
    if max_header > limit // 2:
        header = truncate(header, max(1, limit // 2 - 50))
        max_header = rune_len(header) + len(" (continued 999/999)")
    chunk_size = max(1, limit - max_header - 2)
    body_chunks = split_runes(body, chunk_size)
    total = len(body_chunks)
    messages = []
    for index, chunk in enumerate(body_chunks):
        if index == 0:
            chunk_header = header
        else:
            chunk_header = f"{header} (continued {index + 1}/{total})"
        message = f"{chunk_header}\n\n{chunk}"
        if rune_len(message) > limit:
            raise ValueError("comment chunk exceeds hook limit")
        messages.append(message)
    return messages


def normalize_card(
    task: dict[str, Any],
) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    if not isinstance(task, dict):
        raise ValueError("task must be an object")
    raw_id = task.get("id")
    if not isinstance(raw_id, str):
        raise ValueError("task id must be a UUID string")
    try:
        external_id = str(uuid.UUID(raw_id))
    except ValueError as error:
        raise ValueError(f"invalid task UUID {raw_id!r}") from error
    if rune_len(external_id) > MAX_EXTERNAL_ID_RUNES:
        raise ValueError("externalId exceeds hook limit")

    warnings: list[str] = []
    number = task.get("number")
    raw_title = task.get("title")
    title_text = raw_title.strip() if isinstance(raw_title, str) else ""
    original_title: str | None = None
    if not title_text:
        title_text = f"Legacy factory card T-{number if number is not None else '?'}"
        warnings.append("empty title replaced with a fallback")
    if rune_len(title_text) > MAX_TITLE_RUNES:
        original_title = title_text
        title_text = truncate(title_text, MAX_TITLE_RUNES, "…")
        warnings.append("title truncated to 500 characters; full title kept below")

    labels, omitted_labels = normalize_labels(task.get("labels"))
    if omitted_labels:
        warnings.append(
            f"{len(omitted_labels)} legacy label(s) kept in description text"
        )
    old_priority, priority = mapped_priority(task)
    section = section_for(task)

    body = task.get("body")
    body_text = body.strip() if isinstance(body, str) else ""
    metadata = build_metadata(
        task,
        section=section,
        old_priority=old_priority,
        priority=priority,
        omitted_labels=omitted_labels,
        original_title=original_title,
    )
    document = f"{body_text}\n\n{metadata}" if body_text else metadata
    if rune_len(document) <= MAX_DESCRIPTION_RUNES:
        description = document
        description_parts: list[str] = []
    else:
        chunks = split_runes(document, 9000)
        description = chunks[0]
        description_parts = chunks[1:]
        warnings.append(
            f"description overflow split into {len(description_parts)} "
            "continuation comment(s)"
        )

    payloads: list[dict[str, Any]] = [
        {
            "externalId": external_id,
            "title": title_text,
            "description": description,
            "section": section,
            "labels": labels,
            "priority": priority,
        }
    ]
    if description_parts:
        total = len(description_parts)
        for index, part in enumerate(description_parts):
            payloads.append(
                {
                    "externalId": external_id,
                    "comment": (
                        f"Legacy card description (continued {index + 1}/{total})"
                        f"\n\n{part}"
                    ),
                }
            )

    comments = task.get("comments") or []
    if not isinstance(comments, list):
        raise ValueError("task comments must be a list")
    imported_comments = 0
    for comment in comments:
        if not isinstance(comment, dict):
            raise ValueError("task comment must be an object")
        author = str(comment.get("author") or "unknown").strip() or "unknown"
        created_at = str(comment.get("createdAt") or "").strip()
        header = f"Legacy comment — {author}"
        if created_at:
            header += f" — {created_at}"
        body = comment.get("body")
        comment_body = body if isinstance(body, str) else str(body or "")
        for message in comment_messages(header, comment_body):
            payloads.append({"externalId": external_id, "comment": message})
            imported_comments += 1

    for payload in payloads:
        validate_payload(payload)

    summary = {
        "externalId": external_id,
        "oldNumber": number,
        "oldStatus": task.get("status"),
        "section": section,
        "oldPriority": old_priority,
        "priority": priority,
        "labels": labels,
        "payloadCount": len(payloads),
        "commentPayloadCount": imported_comments,
        "descriptionContinued": bool(description_parts),
        "doneSectionOnly": task.get("status") == "done",
        "warnings": warnings,
    }
    return payloads, summary


def validate_payload(payload: Any) -> None:
    if not isinstance(payload, dict):
        raise ValueError("payload must be an object")
    extra = set(payload) - ALLOWED_PAYLOAD_KEYS
    if extra:
        raise ValueError(f"unknown payload field(s): {sorted(extra)}")
    external_id = payload.get("externalId")
    if not isinstance(external_id, str):
        raise ValueError("externalId is required")
    external_id = external_id.strip()
    if not external_id or rune_len(external_id) > MAX_EXTERNAL_ID_RUNES:
        raise ValueError("externalId must be 1..200 characters")
    if "title" in payload:
        title = payload["title"]
        if not isinstance(title, str) or not title.strip():
            raise ValueError("title must not be empty")
        if rune_len(title) > MAX_TITLE_RUNES:
            raise ValueError("title exceeds hook limit")
    if "description" in payload:
        description = payload["description"]
        if not isinstance(description, str):
            raise ValueError("description must be a string")
        if rune_len(description) > MAX_DESCRIPTION_RUNES:
            raise ValueError("description exceeds hook limit")
    if "section" in payload:
        section = payload["section"]
        if not isinstance(section, str) or not section.strip():
            raise ValueError("section must not be empty")
        if section.strip() not in SECTIONS:
            raise ValueError(f"unknown section {section!r}")
    if "labels" in payload:
        labels = payload["labels"]
        if not isinstance(labels, list) or len(labels) > MAX_LABELS:
            raise ValueError("labels must be a list of at most 50 names")
        for label in labels:
            if not isinstance(label, str):
                raise ValueError("label names must be strings")
            if not label.strip() or label != label.strip():
                raise ValueError("label names must be trimmed and non-empty")
            if rune_len(label) > MAX_LABEL_RUNES:
                raise ValueError("label name exceeds hook limit")
    if "priority" in payload:
        priority = payload["priority"]
        if type(priority) is not int or priority < 0 or priority > MAX_PRIORITY:
            raise ValueError("priority must be an integer 0..4")
    if "comment" in payload:
        comment = payload["comment"]
        if not isinstance(comment, str) or not comment.strip():
            raise ValueError("comment must not be empty")
        if rune_len(comment.strip()) > MAX_COMMENT_RUNES:
            raise ValueError("comment exceeds hook limit")


def normalize_export(
    export: dict[str, Any],
) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    if not isinstance(export, dict):
        raise ValueError("export must be a JSON object")
    if export.get("schemaVersion") != 1:
        raise ValueError(f"unsupported export schemaVersion: {export.get('schemaVersion')!r}")
    tasks = export.get("tasks")
    if not isinstance(tasks, list):
        raise ValueError("export tasks must be a list")
    payloads: list[dict[str, Any]] = []
    cards: list[dict[str, Any]] = []
    old_status_counts: dict[str, int] = {}
    section_counts: dict[str, int] = {}
    for task in tasks:
        card_payloads, summary = normalize_card(task)
        payloads.extend(card_payloads)
        cards.append(summary)
        old_status = str(summary["oldStatus"])
        old_status_counts[old_status] = old_status_counts.get(old_status, 0) + 1
        section = str(summary["section"])
        section_counts[section] = section_counts.get(section, 0) + 1
    report = {
        "schemaVersion": 1,
        "sourceTaskCount": len(tasks),
        "cardCount": len(cards),
        "payloadCount": len(payloads),
        "oldStatusCounts": dict(sorted(old_status_counts.items())),
        "sectionCounts": {name: section_counts[name] for name in SECTIONS if name in section_counts},
        "limitations": LIMITATIONS,
        "cards": cards,
    }
    return payloads, report


def write_payloads(path: str, payloads: list[dict[str, Any]]) -> None:
    if path == "-":
        for payload in payloads:
            sys.stdout.write(json.dumps(payload, ensure_ascii=False) + "\n")
        return
    out = Path(path)
    out.parent.mkdir(parents=True, exist_ok=True)
    with out.open("w", encoding="utf-8") as handle:
        for payload in payloads:
            handle.write(json.dumps(payload, ensure_ascii=False) + "\n")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Normalize a filtered legacy factory export into Todos board-hook payloads."
    )
    parser.add_argument("input", help="filtered export JSON file (or - for stdin)")
    parser.add_argument(
        "--payloads",
        required=True,
        help="output JSONL payload file (or - for stdout)",
    )
    parser.add_argument("--report", help="optional JSON mapping report path")
    args = parser.parse_args(argv)

    try:
        if args.input == "-":
            export = json.load(sys.stdin)
        else:
            export = json.loads(Path(args.input).read_text(encoding="utf-8"))
        payloads, report = normalize_export(export)
    except (OSError, json.JSONDecodeError, ValueError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 1

    write_payloads(args.payloads, payloads)
    if args.report:
        report_path = Path(args.report)
        report_path.parent.mkdir(parents=True, exist_ok=True)
        report_path.write_text(
            json.dumps(report, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )
    print(
        f"normalized {report['cardCount']} card(s) into "
        f"{report['payloadCount']} hook payload(s)",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
