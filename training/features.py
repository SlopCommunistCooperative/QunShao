import json
import re
import unicodedata
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MODEL_DIR = ROOT / "internal/model"
FOLDS = json.loads((MODEL_DIR / "folds.json").read_text(encoding="utf-8"))
MACHINE = re.compile(
    r"(?:https?://|www\.)[a-z0-9_/?#.%+:=&~@-]+|\b[0-9a-f]{16,}\b|[0-9]{12,}"
    r"|\bv?[0-9]+(?:\.[0-9]+){2,}\b|\b[0-9]{1,2}:[0-9]{2}:[0-9]{2}\b",
    re.ASCII | re.IGNORECASE,
)


def message_text(text: str) -> str:
    # Keep the original for rules and stable dataset splits.
    return MACHINE.sub(" ", text)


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


def message_features(text: str) -> list[str]:
    # Keep numeric context, but do not learn a standalone digit-run weight.
    return [
        g for g in features(normalize(message_text(text))) if g not in {"00", "000"}
    ]
