# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM golang:1.24 AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags='-s -w' -o /out/monitor ./cmd/monitor

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /out/monitor /monitor
ENTRYPOINT ["/monitor"]
