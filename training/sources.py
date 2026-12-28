"""Download fixed public data files. Never execute code from dataset repositories."""

import hashlib
import urllib.request
from pathlib import Path
from tempfile import NamedTemporaryFile


def fetch(path: Path, url: str, sha256: str, max_bytes: int) -> Path:
    def check(file: Path) -> None:
        if file.stat().st_size > max_bytes:
            raise ValueError(f"oversized download: {path.name}")
        with file.open("rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != sha256:
                raise ValueError(f"checksum mismatch: {path.name}")

    if path.exists():
        check(path)
        return path
    path.parent.mkdir(parents=True, exist_ok=True)
    with NamedTemporaryFile(dir=path.parent, delete=False) as tmp:
        staged = Path(tmp.name)
    try:
        size = 0
        with (
            urllib.request.urlopen(url, timeout=100) as response,
            staged.open("wb") as out,
        ):
            while chunk := response.read(1024 * 1024):
                size += len(chunk)
                if size > max_bytes:
                    raise ValueError(f"oversized download: {path.name}")
                out.write(chunk)
        check(staged)
        staged.replace(path)
    finally:
        staged.unlink(missing_ok=True)
    return path
