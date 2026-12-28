import unittest
from collections import Counter

from build import distinct_inputs, input_key
from features import message_features
from train import score, train


class MessageTests(unittest.TestCase):
    def test_drop_machine_inputs_not_adjacent_text(self):
        for token in (
            "HTTP://news.test/post/12434?a=1",
            "v1.2.3",
            "13:22:01",
            "188800000000000001",
            "a9dec205ef85cd62",
        ):
            self.assertEqual(input_key(token + "立即转账"), input_key("立即转账"))
        grams = message_features("奖励500元")
        self.assertIn("0元", grams)
        self.assertNotIn("00", grams)
        self.assertNotIn("000", grams)

    def test_keep_evaluation_and_drop_training_conflicts(self):
        data = [
            {"source": "context", "label": label, "split": split, "text": text}
            for split, label, text in [
                ("train", 0, "文档 https://docs.example.test/a"),
                ("train", 1, "链接 https://demo.example.test"),
                ("train", 0, "链接 https://other.example.test"),
                ("test", 0, "文档 https://test.example.test"),
                ("train", 1, "https://example.test/"),
            ]
        ]
        stats: Counter[str] = Counter()
        self.assertEqual(distinct_inputs(data, stats), [data[3]])
        self.assertEqual(stats["excluded_inputs"], 4)
        self.assertEqual(stats["input_conflicts"], 1)
        with self.assertRaisesRegex(ValueError, "overlapping"):
            distinct_inputs([data[3], {**data[0], "source": "extra"}], Counter())

    def test_versioned_scoring(self):
        old = {"version": 1, "weights": {"0": 4}, "bias": -1}
        new = train(
            [{"source": "context", "text": "日薪500", "label": 1} for _ in range(8)]
        )
        self.assertGreater(score(old, "https://a.test/v4"), 0.9)
        self.assertEqual(score(new, "https://a.test/v4"), 0)
        self.assertEqual(score(new, "日薪500"), score(new, "日薪500 https://a.test/v4"))
