#!/usr/bin/env python3
"""Send normalized board-hook payloads to a Todos board hook.

Dry-run is the default. To send, set the full hook URL (including its token)
in the env var named by --url-env. A journal file records each successful
payload so a re-run skips them and does not duplicate comments.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any, Callable


class SendError(Exception):
    pass


def load_payloads(path: str) -> list[dict[str, Any]]:
    payloads: list[dict[str, Any]] = []
    with Path(path).open("r", encoding="utf-8") as handle:
        for line_number, line in enumerate(handle, start=1):
            if not line.strip():
                continue
            try:
                payload = json.loads(line)
            except json.JSONDecodeError as error:
                raise SendError(f"payload line {line_number} is not JSON: {error}") from error
            if not isinstance(payload, dict):
                raise SendError(f"payload line {line_number} is not an object")
            payloads.append(payload)
    return payloads


def load_journal(path: str | None) -> set[int]:
    if not path:
        return set()
    journal = Path(path)
    if not journal.exists():
        return set()
    done: set[int] = set()
    for line_number, line in enumerate(
        journal.read_text(encoding="utf-8").splitlines(), start=1
    ):
        if not line.strip():
            continue
        try:
            entry = json.loads(line)
            index = entry["index"]
        except (json.JSONDecodeError, KeyError, TypeError) as error:
            raise SendError(
                f"journal {path} line {line_number} is invalid: {error}"
            ) from error
        if not isinstance(index, int) or index < 0:
            raise SendError(f"journal {path} line {line_number} has invalid index")
        done.add(index)
    return done


def append_journal(path: str | None, entry: dict[str, Any]) -> None:
    if not path:
        return
    journal = Path(path)
    journal.parent.mkdir(parents=True, exist_ok=True)
    with journal.open("a", encoding="utf-8") as handle:
        handle.write(json.dumps(entry, ensure_ascii=False) + "\n")
        handle.flush()
        os.fsync(handle.fileno())


def post_payload(
    url: str,
    payload: dict[str, Any],
    opener: Callable[..., Any] = urllib.request.urlopen,
) -> Any:
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    request = urllib.request.Request(
        url,
        data=data,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with opener(request, timeout=30) as response:
            body = response.read().decode("utf-8", errors="replace")
            status = getattr(response, "status", 200)
            if status < 200 or status >= 300:
                raise SendError(f"hook returned HTTP {status}: {body[:500]}")
            try:
                return json.loads(body)
            except json.JSONDecodeError:
                return body
    except urllib.error.HTTPError as error:
        body = error.read().decode("utf-8", errors="replace")
        raise SendError(f"hook returned HTTP {error.code}: {body[:500]}") from None
    except urllib.error.URLError as error:
        raise SendError(f"hook request failed: {error.reason}") from None


def send_all(
    payloads: list[dict[str, Any]],
    *,
    url: str | None,
    journal_path: str | None,
    dry_run: bool,
    opener: Callable[..., Any] = urllib.request.urlopen,
) -> dict[str, int]:
    done = load_journal(journal_path)
    sent = 0
    skipped = 0
    remaining = 0
    for index, payload in enumerate(payloads):
        if index in done:
            skipped += 1
            continue
        remaining += 1
        if dry_run:
            continue
        if not url:
            raise SendError("hook URL is missing")
        response = post_payload(url, payload, opener=opener)
        append_journal(
            journal_path,
            {"index": index, "externalId": payload.get("externalId")},
        )
        sent += 1
        kind = "comment" if "comment" in payload else "card"
        print(
            f"sent {index + 1}/{len(payloads)} ({kind} "
            f"{payload.get('externalId', '?')})",
            file=sys.stderr,
        )
        del response
    return {"sent": sent, "skipped": skipped, "remaining": remaining}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Send Todos board-hook payloads with a resumable journal."
    )
    parser.add_argument("payloads", help="payloads JSONL from normalize.py")
    parser.add_argument(
        "--url-env",
        default="TODOS_BOARD_HOOK_URL",
        help="env var holding the full hook URL (default: TODOS_BOARD_HOOK_URL)",
    )
    parser.add_argument("--journal", help="append-only JSONL journal of sent payloads")
    parser.add_argument(
        "--send",
        action="store_true",
        help="actually POST; without it this is a dry run",
    )
    args = parser.parse_args(argv)

    try:
        payloads = load_payloads(args.payloads)
        url = os.environ.get(args.url_env) if args.send else None
        if args.send and not url:
            raise SendError(f"{args.url_env} is not set")
        if args.send and not url.startswith(("http://", "https://")):
            raise SendError(f"{args.url_env} must be an http(s) URL")
        result = send_all(
            payloads,
            url=url,
            journal_path=args.journal,
            dry_run=not args.send,
        )
    except (OSError, SendError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 1

    if not args.send:
        print(
            f"dry run: {result['remaining']} payload(s) to send, "
            f"{result['skipped']} already journaled",
            file=sys.stderr,
        )
    else:
        print(
            f"sent {result['sent']} payload(s), skipped {result['skipped']}",
            file=sys.stderr,
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
