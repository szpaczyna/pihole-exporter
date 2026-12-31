FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/pihole-exporter ./cmd/exporter

FROM alpine:3.25
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/pihole-exporter /usr/bin/pihole-exporter
RUN chmod 0755 /usr/bin/pihole-exporter
USER 65532:65532
EXPOSE 9617
ENTRYPOINT ["/usr/bin/pihole-exporter"]
