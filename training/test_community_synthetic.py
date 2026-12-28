import unittest
from collections import Counter

from build import key
from community_synthetic import FAMILIES, generate


class CommunitySyntheticTests(unittest.TestCase):
    def test_independent_manual_examples(self):
        rows = list(generate())
        self.assertEqual(rows, list(generate()))
        families: dict[str, set[str]] = {"train": set(), "test": set()}
        signals: set[str] = set()
        counts: Counter[tuple[str, int]] = Counter()
        for split, family, label, text in rows:
            self.assertIn(label, (0, 1))
            self.assertTrue(text.strip())
            self.assertEqual(split == "test", family.startswith("manual_"))
            families[split].add(family)
            fingerprint = key(text)
            self.assertNotIn(fingerprint, signals)
            signals.add(fingerprint)
            counts[split, label] += 1
        self.assertTrue(families["train"].isdisjoint(families["test"]))
        for split in families:
            self.assertGreater(counts[split, 0], 0)
            self.assertEqual(counts[split, 0], counts[split, 1])

    def test_same_context_in_both_classes(self):
        expected = {f.name: f.contexts for f in FAMILIES}
        contexts: list[Counter[tuple[str, str]]] = [Counter(), Counter()]
        for split, family, label, text in generate():
            if split == "train":
                context = next(
                    prefix
                    for prefix in expected[family]
                    if text.startswith(prefix + "，")
                )
                self.assertGreater(len(text), len(context) + 1)
                contexts[label][family, context] += 1
        self.assertEqual(contexts[0], contexts[1])
