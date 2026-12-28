import unittest
from pathlib import Path
from unittest.mock import patch

from build import key
from stress_cases import Pair
from stress_eval import VARIANTS, exclude_overlap, fit, summarize
from stress_fit import supplements


class StressEvaluationTests(unittest.TestCase):
    def test_fixed_budget_and_aligned_interventions(self):
        trials = {
            name: list(supplements(scope, ads)) for name, _, scope, ads in VARIANTS
        }
        for name, rows in trials.items():
            self.assertEqual(len(rows), 192)
            self.assertEqual(len({key(r["text"]) for r in rows}), 192)
            self.assertEqual(
                sum(r["label"] for r in rows), 0 if name in {"plain", "hard"} else 96
            )
        self.assertEqual(trials["plain"][1::2], trials["hard"][1::2])
        self.assertEqual(trials["paired"][::2], trials["hard"][::2])
        for name, changes in (("paired", 96), ("build_only", 12), ("no_build", 84)):
            self.assertEqual(trials[name][1::2], trials["ads"][1::2])
            self.assertEqual(
                sum(a != b for a, b in zip(trials[name], trials["ads"], strict=True)),
                changes,
            )

    def test_rejects_body_and_hidden_target_overlap(self):
        e = {"text": "点击这里", "links": ["https://example.test/123"]}
        for text in ("点击这里", "点击这里 https://example.test/456"):
            with self.assertRaisesRegex(ValueError, "overlap"):
                exclude_overlap([e], {key(text)})

    @patch("stress_eval.train")
    def test_reserved_supplement_rejected_before_training(self, trainer):
        first = next(supplements("all", True))
        with self.assertRaisesRegex(ValueError, "overlap"):
            fit([], {key(first["text"])}, "all", True, Path("unused"))
        trainer.assert_not_called()

    def test_balanced_score_requires_both_outcomes(self):
        events = [Pair("a", {}, {}), Pair("b", {}, {}), Pair("a", {}, {})]
        allow = {"action": "allow"}
        review = {"action": "review", "review_confidence": "medium"}
        delete = {"action": "delete"}
        results = [allow, review, review, delete, delete, allow]
        counts = summarize(events, results)
        self.assertEqual(
            counts["合计"], {"false": 2, "delete": 1, "hold": 1, "hit": 2, "both": 1}
        )
        self.assertEqual(counts["a"]["both"], 1)
        self.assertEqual(counts["b"]["both"], 0)
        with self.assertRaises(ValueError):
            summarize(events, results[:-1])
