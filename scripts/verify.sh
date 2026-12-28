#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
test -z "$(gofmt -l cmd internal)"
go mod verify
go vet ./...
uv sync --frozen
uv run --frozen ruff check training
uv run --frozen ruff format --check training
uv run --frozen mypy training
uv run --frozen python -m unittest discover -s training
uv run --frozen python training/build.py
uv run --frozen python training/train.py
cmp data/model.json internal/model/model.json
cmp data/evaluation.md docs/evaluation.md
cmp data/probes.json internal/model/probes.json
mkdir -p data/parity
uv run --frozen python training/train.py --all-probes --probes data/parity/probes.json >/dev/null
cp data/model.json data/parity/model.json
MODEL_PARITY_DIR="$PWD/data/parity" EVAL_DATASET="$PWD/data/dataset.jsonl" go test -count=1 -race -cover ./...
go build -trimpath -o bin/adbot ./cmd/adbot
bin/adbot -replay examples/replay.jsonl
uv run --frozen python training/acceptance.py > data/acceptance.md
cmp data/acceptance.md docs/acceptance.md
