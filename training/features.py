import json
import unicodedata
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MODEL_DIR = ROOT / "internal/model"
FOLDS = json.loads((MODEL_DIR / "folds.json").read_text(encoding="utf-8"))


def normalize(text: str) -> str:
    text = "".join(c.lower() for c in unicodedata.normalize("NFKC", text))
    text = "".join(c for c in text if c.isalnum())
    for before, after in FOLDS:
        text = text.replace(before, after)
    return text


def features(clean: str) -> list[str]:
    masked = "".join(
        "0" if unicodedata.category(c).startswith("N") else c for c in clean
    )
    return list(
        dict.fromkeys(
            masked[i : i + n] for n in (1, 2, 3) for i in range(len(masked) - n + 1)
        )
    )
