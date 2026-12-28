import hashlib
import json
import tarfile
import tempfile
import unittest
from io import BytesIO
from pathlib import Path
from unittest.mock import patch
from zipfile import ZipFile

from community import elder_rows, massive_rows, scrub, youtube_rows
from sources import fetch


class CommunityTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    @patch("sources.urllib.request.urlopen")
    def test_fetch_checks_download_and_cache(self, urlopen):
        path = self.root / "sample"
        sha = hashlib.sha256(b"valid").hexdigest()
        for invalid in (b"other", b"very long"):
            urlopen.return_value = BytesIO(invalid)
            with self.assertRaises(ValueError):
                fetch(path, "https://example.invalid", sha, 5)
            self.assertEqual(list(self.root.iterdir()), [])
        urlopen.return_value = BytesIO(b"valid")
        for _ in range(2):
            self.assertEqual(fetch(path, "https://example.invalid", sha, 5), path)
        path.write_bytes(b"other")
        with self.assertRaisesRegex(ValueError, "checksum"):
            fetch(path, "https://example.invalid", sha, 5)
        self.assertEqual(urlopen.call_count, 3)

    def test_no_contact_or_placeholder_feature(self):
        text = "联系@example123 或 a.b@abc.test<br> https://invalid.test/abc，金额１２3"
        self.assertEqual(scrub(text), "联系 或 ，金额000")

    def test_mandarin_and_cantonese_ignore_ambiguous_labels(self):
        path = self.root / "holdout.csv"
        path.write_text(
            "label,sub_type,text,completion\n"
            "safe,friend,約埋飲茶,不应出现\n"
            "scam,prize,提交密码领奖,不应出现\n"
            "ambiguous,other,需要确认,不应出现\n"
            "safe,friend,good morning,不应出现\n",
            encoding="utf-8",
        )
        self.assertEqual(
            list(elder_rows(path, "test")),
            [
                ("elder", "test", "friend", 0, "約埋飲茶"),
                ("elder", "test", "prize", 1, "提交密码领奖"),
            ],
        )

    def test_parallel_utterances_kept_once(self):
        path = self.root / "archive.tar.gz"
        with tarfile.open(path, "w:gz") as archive:
            for locale in ("zh-CN", "zh-TW"):
                row = {
                    "locale": locale,
                    "scenario": "social",
                    "intent": "social_query",
                    "partition": "train",
                    "id": "1",
                    "utt": "今天有什么值得看的新闻",
                }
                payload = json.dumps(row).encode() + b"\n"
                member = tarfile.TarInfo(f"1.1/data/{locale}.jsonl")
                member.size = len(payload)
                archive.addfile(member, BytesIO(payload))
        self.assertEqual(len(list(massive_rows(path))), 1)

    def test_youtube_excludes_held_out_authors(self):
        path = self.root / "corpus.zip"
        header = "AUTHOR,CONTENT,CLASS\n"
        with ZipFile(path, "w") as archive:
            archive.writestr(
                "Youtube01-A.csv", header + "ALICE,not seen,0\nBob,hello,0\n"
            )
            archive.writestr("Youtube05-B.csv", header + "alice,follow me,1\n")
        self.assertEqual(
            list(youtube_rows(path)),
            [
                ("youtube", "test", "Youtube05", 1, "follow me"),
                ("youtube", "train", "Youtube01", 0, "hello"),
            ],
        )
