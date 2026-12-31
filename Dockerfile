FROM golang:1.27.5 AS builder

# The toolchain must match go.mod; never download another one during the build.
ENV GOTOOLCHAIN=local

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /go-hello-world

FROM scratch

LABEL org.opencontainers.image.source="https://github.com/wasilak/go-hello-world"

# scratch has no CA bundle: TLS to OTLP or Pyroscope would fail without it.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /go-hello-world /go-hello-world

# Numeric UID: scratch has no passwd file.
USER 65532:65532

# The OTel resource detector calls os/user.Current; without cgo it needs $USER.
ENV USER=nonroot

ENTRYPOINT ["/go-hello-world"]
