import http.server
import json
import re
import sys
import tempfile
import threading
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import filter_cards
import normalize
import send

HERE = Path(__file__).resolve().parent
FIXTURES = HERE / "fixtures"


def load_fixture() -> dict:
    return json.loads((FIXTURES / "export.sample.json").read_text(encoding="utf-8"))


def minimal_task(**overrides) -> dict:
    task = {
        "id": "44444444-4444-4444-8444-444444444444",
        "number": 200,
        "title": "Card",
        "body": "Body",
        "status": "backlog",
        "priority": "p2",
        "labels": [],
        "comments": [],
        "signals": [],
        "wait": None,
        "linkedPullRequests": [],
        "jobs": [],
    }
    task.update(overrides)
    return task


class ExportSQLTest(unittest.TestCase):
    def test_export_is_read_only_and_covers_history_tables(self):
        sql = (HERE / "export.sql").read_text(encoding="utf-8")
        stripped = re.sub(r"--[^\n]*", "", sql)
        self.assertIn("BEGIN TRANSACTION READ ONLY", stripped)
        for keyword in (
            "INSERT",
            "UPDATE",
            "DELETE",
            "DROP",
            "ALTER",
            "CREATE",
            "TRUNCATE",
            "GRANT",
            "REVOKE",
            "COPY",
        ):
            self.assertIsNone(
                re.search(rf"\b{keyword}\b", stripped, re.IGNORECASE),
                keyword,
            )
        for table in (
            "factory.tasks",
            "factory.task_comments",
            "factory.task_signals",
            "factory.task_wait",
            "factory.linked_pull_requests",
            "factory.jobs",
            "factory.repos",
            "factory.lingering_pull_requests",
        ):
            self.assertIn(table, sql)
        for key in ("schemaVersion", "tasks", "comments", "linkedPullRequests"):
            self.assertIn(key, sql)


class FilterTest(unittest.TestCase):
    def test_selectors_accept_uuid_and_old_number(self):
        self.assertEqual(
            filter_cards.parse_selector("T-101"),
            ("number", 101),
        )
        self.assertEqual(filter_cards.parse_selector("102"), ("number", 102))
        self.assertEqual(
            filter_cards.parse_selector("33333333-3333-4333-8333-333333333333"),
            ("uuid", "33333333-3333-4333-8333-333333333333"),
        )
        with self.assertRaises(ValueError):
            filter_cards.parse_selector("not-a-card")

    def test_filter_keeps_explicit_cards_only(self):
        export = load_fixture()
        selectors = filter_cards.read_kept_file(str(FIXTURES / "kept-cards.txt"))
        filtered = filter_cards.filter_export(export, selectors)
        self.assertEqual(
            [task["number"] for task in filtered["tasks"]],
            [101, 103],
        )
        self.assertEqual(filtered["cardSelection"]["keptCount"], 2)
        self.assertEqual(filtered["cardSelection"]["sourceTaskCount"], 3)
        self.assertEqual(len(filtered["repos"]), 1)
        self.assertEqual(export["tasks"][0]["id"], filtered["tasks"][0]["id"])

    def test_duplicate_selectors_dedupe_and_unknown_fails(self):
        export = load_fixture()
        filtered = filter_cards.filter_export(
            export,
            ["T-101", "11111111-1111-4111-8111-111111111111", "101"],
        )
        self.assertEqual(len(filtered["tasks"]), 1)
        with self.assertRaisesRegex(ValueError, "unknown kept-card"):
            filter_cards.filter_export(export, ["T-999"])
        with self.assertRaises(ValueError):
            filter_cards.filter_export(export, [])

    def test_empty_kept_file_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "kept.txt"
            path.write_text("# only comments\n\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "no selectors"):
                filter_cards.read_kept_file(str(path))


class NormalizeTest(unittest.TestCase):
    def test_full_fixture_maps_cards_and_preserves_history(self):
        payloads, report = normalize.normalize_export(load_fixture())
        self.assertEqual(report["cardCount"], 3)
        self.assertEqual(report["sourceTaskCount"], 3)
        self.assertEqual(report["sectionCounts"], {
            "In review": 1,
            "Needs you": 1,
            "Done": 1,
        })
        self.assertEqual(report["oldStatusCounts"], {
            "done": 1,
            "in_review": 1,
            "waiting": 1,
        })
        for payload in payloads:
            normalize.validate_payload(payload)
            self.assertLessEqual(set(payload), normalize.ALLOWED_PAYLOAD_KEYS)
            if "comment" in payload:
                self.assertEqual(set(payload), {"externalId", "comment"})
            else:
                self.assertEqual(
                    set(payload),
                    {"externalId", "title", "description", "section", "labels", "priority"},
                )

        by_external = {}
        for payload in payloads:
            by_external.setdefault(payload["externalId"], []).append(payload)

        task101 = "11111111-1111-4111-8111-111111111111"
        card101 = by_external[task101][0]
        self.assertEqual(card101["section"], "In review")
        self.assertEqual(card101["priority"], 4)
        self.assertEqual(card101["labels"], ["bug", "platform"])
        self.assertEqual(card101["externalId"], task101)
        self.assertIn("## Root cause", card101["description"])
        self.assertIn("Legacy factory card T-101", card101["description"])
        self.assertIn(
            "https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001",
            card101["description"],
        )
        self.assertIn(
            "https://github.com/xdoubleu/tools.xdoubleu.com/pull/1999",
            card101["description"],
        )
        self.assertIn("source=sentry externalId=TOOLS-42", card101["description"])
        self.assertIn("wait.kind: pull_request", card101["description"])
        self.assertIn("j1111111-1111-4111-8111-111111111111", card101["description"])
        self.assertIn("Reporter: user-1", card101["description"])

        comments101 = [
            payload["comment"]
            for payload in by_external[task101][1:]
        ]
        self.assertEqual(len(comments101), 2)
        self.assertIn("Legacy comment — human:alice — 2026-12-01T10:30:00+00:00", comments101[0])
        self.assertIn("Looks good to me.", comments101[0])
        self.assertIn("Legacy comment — agent:claude — 2026-12-01T11:00:00+00:00", comments101[1])
        self.assertIn("Pushed a fix", comments101[1])
        for payload in by_external[task101][1:]:
            self.assertEqual(set(payload), {"externalId", "comment"})

        task102 = "22222222-2222-4222-8222-222222222222"
        card102 = by_external[task102][0]
        self.assertEqual(card102["section"], "Done")
        self.assertEqual(card102["priority"], 2)
        self.assertEqual(card102["labels"], [])
        done_summary = next(
            card for card in report["cards"] if card["externalId"] == task102
        )
        self.assertTrue(done_summary["doneSectionOnly"])

        task103 = "33333333-3333-4333-8333-333333333333"
        card103 = by_external[task103][0]
        self.assertEqual(card103["section"], "Needs you")
        self.assertEqual(card103["priority"], 3)
        self.assertIn("wait.kind: owner", card103["description"])

    def test_status_wait_mapping_matches_legacy_overlay(self):
        cases = [
            ("backlog", None, "Backlog"),
            ("ready", None, "Ready"),
            ("in_progress", None, "In progress"),
            ("in_review", None, "In review"),
            ("needs_you", None, "Needs you"),
            ("testing", None, "Testing"),
            ("done", None, "Done"),
            ("waiting", None, "Backlog"),
            ("waiting", {"kind": "pull_request", "setBy": "human:alice"}, "In review"),
            ("waiting", {"kind": "owner", "setBy": "human:alice"}, "Needs you"),
            ("waiting", {"kind": "tasks", "setBy": "system:waiting"}, "In progress"),
            ("waiting", {"kind": "deploy", "setBy": "system:job-image"}, "In progress"),
            ("waiting", {"kind": "tasks", "setBy": "human:alice"}, "Ready"),
        ]
        for status, wait, expected in cases:
            with self.subTest(status=status, wait=wait):
                self.assertEqual(
                    normalize.section_for({"status": status, "wait": wait}),
                    expected,
                )
        with self.assertRaises(ValueError):
            normalize.section_for({"status": "mystery"})

    def test_priority_and_uuid_errors(self):
        with self.assertRaises(ValueError):
            normalize.mapped_priority({"priority": "p9"})
        with self.assertRaises(ValueError):
            normalize.normalize_card(minimal_task(id="not-a-uuid"))
        with self.assertRaises(ValueError):
            normalize.normalize_card(minimal_task(status="mystery"))
        with self.assertRaisesRegex(ValueError, "unsupported export schemaVersion"):
            normalize.normalize_export({"schemaVersion": 2, "tasks": []})

    def test_long_body_spills_into_continuation_comments_without_loss(self):
        body = "\n".join(f"line {i:05d} " + "x" * 40 for i in range(500))
        task = minimal_task(body=body)
        payloads, summary = normalize.normalize_card(task)
        card = payloads[0]
        self.assertLessEqual(normalize.rune_len(card["description"]), 10000)
        self.assertTrue(summary["descriptionContinued"])
        continuation = []
        for payload in payloads[1:]:
            self.assertEqual(set(payload), {"externalId", "comment"})
            self.assertTrue(
                payload["comment"].startswith("Legacy card description (continued ")
            )
            continuation.append(payload["comment"].split("\n\n", 1)[1])
        reconstructed = card["description"] + "".join(continuation)
        self.assertTrue(reconstructed.startswith(body))
        self.assertIn("Legacy factory card T-200", reconstructed)
        for payload in payloads:
            normalize.validate_payload(payload)

    def test_long_comment_splits_and_keeps_actor_timestamp(self):
        comment_body = "\n".join(f"note {i:05d} " + "y" * 30 for i in range(400))
        task = minimal_task(
            comments=[
                {
                    "author": "human:alice",
                    "body": comment_body,
                    "createdAt": "2026-12-01T10:00:00+00:00",
                }
            ]
        )
        payloads, summary = normalize.normalize_card(task)
        comments = [payload["comment"] for payload in payloads[1:]]
        self.assertGreater(len(comments), 1)
        self.assertEqual(summary["commentPayloadCount"], len(comments))
        reconstructed = []
        for message in comments:
            self.assertLessEqual(normalize.rune_len(message), 10000)
            self.assertIn("human:alice", message)
            self.assertIn("2026-12-01T10:00:00+00:00", message)
            reconstructed.append(message.split("\n\n", 1)[1])
        self.assertEqual("".join(reconstructed), comment_body)
        for payload in payloads:
            normalize.validate_payload(payload)

    def test_long_title_and_labels_are_bounded_and_preserved(self):
        long_title = "T" * 600
        labels = [f"label-{i:03d}" for i in range(60)] + ["z" * 101]
        task = minimal_task(title=long_title, labels=labels)
        payloads, summary = normalize.normalize_card(task)
        card = payloads[0]
        self.assertEqual(normalize.rune_len(card["title"]), 500)
        self.assertTrue(card["title"].endswith("…"))
        self.assertEqual(len(card["labels"]), 50)
        self.assertIn(f"Original title: {long_title}", card["description"])
        self.assertIn("label-059", card["description"])
        self.assertIn("z" * 101, card["description"])
        self.assertTrue(summary["warnings"])
        normalize.validate_payload(card)

    def test_empty_title_falls_back(self):
        task = minimal_task(title="   ")
        payloads, summary = normalize.normalize_card(task)
        self.assertEqual(payloads[0]["title"], "Legacy factory card T-200")
        self.assertTrue(summary["warnings"])


class FakeHandler(http.server.BaseHTTPRequestHandler):
    received = []

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length)
        type(self).received.append(json.loads(raw))
        body = json.dumps({"created": True}).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format, *args):
        return


class SendTest(unittest.TestCase):
    def setUp(self):
        FakeHandler.received = []
        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FakeHandler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        host, port = self.server.server_address
        self.url = f"http://{host}:{port}/board-hooks/test/hook"

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()

    def test_dry_run_sends_nothing(self):
        payloads = [{"externalId": "1", "title": "a"}]
        with tempfile.TemporaryDirectory() as tmp:
            journal = str(Path(tmp) / "journal.jsonl")
            result = send.send_all(
                payloads, url=None, journal_path=journal, dry_run=True
            )
            self.assertEqual(result, {"sent": 0, "skipped": 0, "remaining": 1})
            self.assertEqual(FakeHandler.received, [])
            self.assertFalse(Path(journal).exists())

    def test_send_is_idempotent_with_journal(self):
        payloads = [
            {"externalId": "1", "title": "a", "description": "d", "section": "Backlog", "labels": [], "priority": 2},
            {"externalId": "1", "comment": "note"},
            {"externalId": "2", "title": "b"},
        ]
        with tempfile.TemporaryDirectory() as tmp:
            journal = str(Path(tmp) / "journal.jsonl")
            first = send.send_all(
                payloads, url=self.url, journal_path=journal, dry_run=False
            )
            self.assertEqual(first, {"sent": 3, "skipped": 0, "remaining": 3})
            self.assertEqual(FakeHandler.received, payloads)
            second = send.send_all(
                payloads, url=self.url, journal_path=journal, dry_run=False
            )
            self.assertEqual(second, {"sent": 0, "skipped": 3, "remaining": 0})
            self.assertEqual(len(FakeHandler.received), 3)
            extra = payloads + [{"externalId": "3", "title": "c"}]
            third = send.send_all(
                extra, url=self.url, journal_path=journal, dry_run=False
            )
            self.assertEqual(third, {"sent": 1, "skipped": 3, "remaining": 1})
            self.assertEqual(len(FakeHandler.received), 4)
            self.assertEqual(FakeHandler.received[-1]["externalId"], "3")

    def test_missing_url_env_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            payloads_path = Path(tmp) / "payloads.jsonl"
            payloads_path.write_text('{"externalId":"1","title":"a"}\n', encoding="utf-8")
            code = send.main([str(payloads_path), "--url-env", "MISSING_HOOK_URL", "--send"])
            self.assertEqual(code, 1)


if __name__ == "__main__":
    unittest.main()
