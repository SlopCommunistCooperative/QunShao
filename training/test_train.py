import unittest

from community_synthetic import FAMILIES
from train import measure, score, train


class TrainerTests(unittest.TestCase):
    def test_context_permutations_do_not_make_a_rare_phrase_frequent(self):
        family = FAMILIES[0]
        rows = [
            {
                "source": "group",
                "family": family.name,
                "label": 1,
                "text": prefix + "独特",
            }
            for prefix in family.contexts
        ]
        self.assertNotIn("独特", train(rows)["weights"])
        rows.extend(
            {"source": "elder", "label": 1, "text": "独特" + letter}
            for letter in "甲乙丙丁戊"
        )
        self.assertIn("独特", train(rows)["weights"])

    def test_observed_metrics(self):
        rows = [(1, 0.8), (1, 0.79), (0, 0.8), (0, 0.2)]
        self.assertEqual(
            measure(rows, 0.8),
            ["4", "1", "1", "1", "1", "50.00%", "50.00%", "50.00%", "50.00%"],
        )

    def test_zero_denominator(self):
        self.assertEqual(measure([(0, 0.1)], 0.8)[5:], ["—", "—", "0.00%", "—"])

    def test_learned_ranking(self):
        rows = [
            {"source": "extra", "label": 1, "text": "很低价" + str(i)}
            for i in range(10)
        ] + [
            {"source": "extra", "label": 0, "text": "早上好" + str(i)}
            for i in range(10)
        ]
        model = train(rows)
        self.assertLess(score(model, "早上好"), score(model, "很低价"))
        self.assertEqual(score(model, "🌐"), 0.0)
        self.assertEqual(train(rows), model)
