import re
import unittest
from collections import Counter

from build import key
from context_samples import SCENES, generate


class ContextSampleTests(unittest.TestCase):
    def test_pairs_are_balanced_and_differ_beyond_machine_fields(self):
        rows = list(generate())
        self.assertEqual(rows, list(generate()))
        counts: Counter[tuple[str, int]] = Counter()
        seen: set[str] = set()
        without_metadata: set[str] = set()
        fields = re.compile(r"https?://\S+|@[A-Za-z0-9_]+|\b[0-9a-f]{12,64}\b")
        for normal, spam in zip(rows[::2], rows[1::2], strict=True):
            self.assertEqual(normal[:2], spam[:2])
            self.assertEqual((normal[2], spam[2]), (0, 1))
            self.assertEqual(
                re.findall(r"https?://\S+", normal[3]),
                re.findall(r"https?://\S+", spam[3]),
            )
            for split, family, label, text in (normal, spam):
                self.assertEqual(split, "train")
                self.assertTrue(0 < len(text) <= 4096)
                counts[family, label] += 1
                for index, content in (
                    (seen, text),
                    (without_metadata, fields.sub("", text)),
                ):
                    signature = key(content)
                    self.assertNotIn(signature, index)
                    index.add(signature)
        self.assertEqual(len(counts), 2 * len(SCENES))
        for family, scene in SCENES.items():
            self.assertEqual(counts[family, 0], counts[family, 1])
            self.assertEqual(
                counts[family, 0], len(scene.frames) * len(scene.contrasts)
            )

    def test_independent_clauses(self):
        clauses = [
            key(text)
            for scene in SCENES.values()
            for pair in scene.contrasts
            for text in pair
        ]
        self.assertEqual(len(clauses), len(set(clauses)))
        self.assertGreaterEqual(len(clauses), 200)
