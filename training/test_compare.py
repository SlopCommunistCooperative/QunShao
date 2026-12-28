import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from compare import load_cases, replay


class ComparisonTests(unittest.TestCase):
    def test_holdout_must_not_overlap_train(self):
        with tempfile.TemporaryDirectory() as folder:
            data, holdout = Path(folder) / "data", Path(folder) / "hand"
            data.write_text(
                '{"split":"train","text":"代付123"}\n{"split":"test","text":"求助"}\n',
                encoding="utf-8",
            )
            holdout.write_text("1\t代付 456\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "overlapping"):
                load_cases(data, holdout)

    @patch("compare.subprocess.run")
    def test_independent_chats_and_separate_totals(self, run):
        cases = [
            {"text": "test", "label": 0, "source": s}
            for s in ("uci", "group", "holdout")
        ]
        run.return_value.stdout = b"\n".join(
            json.dumps(
                {
                    "chat_id": -i,
                    "message_id": i,
                    "score": 0.91,
                    "action": "review",
                    "review_confidence": "low",
                }
            ).encode()
            for i in (1, 2, 3)
        )
        result = replay(cases, Path("bot"), Path("model"))
        self.assertEqual(result["original"]["normal"], 1)
        self.assertEqual(result["total"]["normal_flag"], 2)
        self.assertEqual(result["total"]["normal_hold"], 0)
        self.assertEqual(result["holdout"]["normal_model"], 1)
        self.assertEqual(result["holdout"]["normal_delete"], 0)
        run.return_value.stdout = run.return_value.stdout.splitlines()[0]
        with self.assertRaises(ValueError):
            replay(cases, Path("bot"), Path("model"))
