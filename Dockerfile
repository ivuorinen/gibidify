# Build stage: compile from source so `docker build .` works from a plain
# checkout. The previous single-stage file COPYed a prebuilt `gibidify` that
# .dockerignore excludes, so every build failed. Release images are built by
# GoReleaser from Dockerfile.release.
FROM golang:1.27.5-alpine3.24@sha256:73ccbb50bd7aee45389a12248d61e76f144a841429551fd6208201b535b09868 AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gibidify . \
	&& ./scripts/third-party-notices.sh /out/THIRD_PARTY_NOTICES

# Use a minimal base image
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

# Add unprivileged user with a fixed UID (Alpine uses BusyBox adduser), so the
# runtime user resolves the same way on every host (hadolint DL3066)
RUN adduser -D -u 10001 -s /bin/sh gibidify

COPY --from=builder --chmod=0755 /out/gibidify /usr/local/bin/gibidify
# The dependencies' licenses require their notices in binary distributions.
COPY --from=builder /src/LICENSE /out/THIRD_PARTY_NOTICES /usr/share/doc/gibidify/

# CLI image — no service to health-check
HEALTHCHECK NONE

USER 10001

# Set the entrypoint
ENTRYPOINT ["/usr/local/bin/gibidify"]
