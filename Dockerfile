FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/adbot ./cmd/adbot
RUN set -eu; \
    mkdir /out/licenses; \
    cp "$(go env GOROOT)/LICENSE" /out/licenses/Go; \
    for module in github.com/makiuchi-d/gozxing golang.org/x/text golang.org/x/xerrors; do \
        dir=$(go list -m -f '{{.Dir}}' "$module"); \
        cp "$dir/LICENSE" "/out/licenses/$(basename "$module")"; \
    done

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tesseract-ocr tesseract-ocr-data-chi_sim tesseract-ocr-data-eng \
    && install -d -m 0700 -o 10001 -g 10001 /var/lib/adbot/var
COPY --from=build /out/adbot /usr/local/bin/adbot
COPY --from=build /out/licenses/ /usr/share/doc/adbot/licenses/
COPY LICENSE training/NOTICE.md training/tatoeba.tsv /usr/share/doc/adbot/

WORKDIR /var/lib/adbot
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/adbot"]
