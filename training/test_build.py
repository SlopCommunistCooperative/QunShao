import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from build import key, prepare
from features import normalize
from synthetic import generate


class DatasetTests(unittest.TestCase):
    def test_obfuscation_and_masking(self):
        self.assertEqual(normalize("微·亻 言\u200b Ａ１２３！"), "微信a123")
        self.assertEqual(key("微信 123"), key("薇 信 456"))
        self.assertNotEqual(key("一天"), key("两天"))

    def test_disjoint_templates(self):
        sets: dict[str, set[str]] = {"train": set(), "test": set()}
        for split, family, label, text in generate():
            sets[split].add(family)
        self.assertTrue(sets["train"].isdisjoint(sets["test"]))

    @patch("build.corpus")
    def test_conflicting_labels_excluded(self, corpus):
        corpus.return_value = [("uci", "", "", i, "same") for i in (1, 0, 1)]
        rows, stats = prepare()
        self.assertEqual(rows, [])
        self.assertEqual(stats["conflicts"], 1)

    @patch("build.corpus")
    def test_extra_never_leaks_into_test(self, corpus):
        corpus.return_value = [("challenge", "test", "manual", 1, "abc")]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "extra.jsonl"
            path.write_text(json.dumps({"text": "abc!", "label": 0}))
            with self.assertRaisesRegex(ValueError, "overlaps"):
                prepare(path)
            path.write_text(json.dumps({"text": "def", "label": 0}))
            rows, _ = prepare(path)
            self.assertEqual([row["split"] for row in rows], ["test", "train"])
