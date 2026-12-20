# syntax=docker/dockerfile:1
# Multi-service image: build arg SERVICE selects services/<name>.
FROM docker.io/library/golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY services/${SERVICE} ./services/${SERVICE}
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/service ./services/${SERVICE}/cmd/${SERVICE}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/service /service
USER nonroot
ENTRYPOINT ["/service"]
