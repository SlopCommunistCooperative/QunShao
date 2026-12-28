import json
import tempfile
import unittest
from pathlib import Path

from matters_eval import evaluate, verified_file


class MattersTests(unittest.TestCase):
    def test_corrupt_cache_rejected_before_parsing(self):
        with tempfile.TemporaryDirectory() as folder:
            cache = Path(folder)
            (cache / "train-00000-of-00001.parquet").write_bytes(b"broken")
            with self.assertRaisesRegex(ValueError, "checksum"):
                verified_file(cache, "train")

    def test_whole_article_and_feature_overlap(self):
        model = {"bias": -1, "weights": {"广": 4}}
        articles = [
            ("甲" * 6000 + "广告", "spam", ["manual"], 2.0),
            ("乙文", "ham", ["manual"], 2.0),
            ("样本 123", "ham", ["other"], 1.0),
        ]
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "data.jsonl"
            path.write_text('{"text":"样本456"}\n', encoding="utf-8")
            report = evaluate(model, articles, path)
        self.assertEqual(report["overlap_excluded"], 1)
        self.assertEqual(report["threshold"], 0.90)
        self.assertEqual(report["metrics"]["count"], 2)
        self.assertEqual(report["metrics"]["tp"], 1)
        self.assertEqual(report["metrics"]["tn"], 1)
        self.assertEqual(
            report["annotations"],
            [{"label_source": ["manual"], "label_weight": 2.0, "count": 2}],
        )
        self.assertNotIn("甲", json.dumps(report, ensure_ascii=False))

    def test_no_comparison_corpus(self):
        report = evaluate(
            {"bias": 2, "weights": {}}, [("内容", "spam", ["a"], 1)], None
        )
        self.assertIsNone(report["overlap_excluded"])
        self.assertEqual(report["metrics"]["fn"], 1)
