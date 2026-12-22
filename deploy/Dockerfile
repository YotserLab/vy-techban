# syntax=docker/dockerfile:1
# Builder único: compila TODOS os serviços numa só invocação de `go build`,
# que compila pkg/ uma única vez para todos os binários (antes: 18x). O
# stage é idêntico para todo serviço, então o cache de camadas do buildah
# é compartilhado — o Makefile pré-aquece com um build serial antes do
# `compose up --build` paralelo. Os cache mounts mantêm o build cache do
# Go entre mudanças de fonte (rebuild incremental dentro do layer).
FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY pkg ./pkg
COPY services ./services
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/ ./services/...

# Imagem final: mesmo binário estático em distroless; SERVICE escolhe qual.
FROM gcr.io/distroless/static-debian12:nonroot
ARG SERVICE
COPY --from=build /out/${SERVICE} /service
USER nonroot
ENTRYPOINT ["/service"]
