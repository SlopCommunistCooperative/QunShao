import unittest

from train import measure, score, train


class TrainerTests(unittest.TestCase):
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
