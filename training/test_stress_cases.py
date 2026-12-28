import json
import unittest
from collections import Counter

from build import key
from stress_cases import pairs, release_checks


class StressCaseTests(unittest.TestCase):
    def test_balanced_unique_events(self):
        samples = list(pairs())
        self.assertEqual(samples, list(pairs()))
        counts = Counter(p.scene for p in samples)
        self.assertEqual(len(counts), 16)
        self.assertEqual(set(counts.values()), {12})
        signatures: set[str] = set()
        followup = list(release_checks())
        self.assertEqual(len(followup), 8)
        for pair in samples + followup:
            for event in (pair.normal, pair.spam):
                self.assertTrue(0 < len(event["text"]) <= 4096)
                self.assertFalse(
                    {"chat_id", "message_id", "actor_id", "time"} & event.keys()
                )
                signature = key(json.dumps(event, ensure_ascii=False, sort_keys=True))
                self.assertNotIn(signature, signatures)
                signatures.add(signature)

    def test_context_only_pairs_are_indistinguishable_by_body_alone(self):
        for pair in pairs():
            same = pair.scene in {"单条推文与伪装跳转", "通知按钮", "昵称与简介"}
            self.assertEqual(key(pair.normal["text"]) == key(pair.spam["text"]), same)
            if not same:
                self.assertEqual(pair.normal.get("links"), pair.spam.get("links"))
