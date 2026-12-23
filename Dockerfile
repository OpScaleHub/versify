# Multi-stage build so the Docker GitHub Action stays small.
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Versify has no external dependencies; copying go.mod enables layer caching.
COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /versify .

# ---

FROM alpine:3.20

# Versify invokes the git CLI to inspect tags and commits. The workspace is
# bind-mounted from the host with its UID, so allow any repository ownership.
# Use git's environment config because GitHub overrides HOME at runtime.
RUN apk add --no-cache git
ENV GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0=safe.directory \
    GIT_CONFIG_VALUE_0=*

COPY --from=builder /versify /versify
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

ENTRYPOINT ["/entrypoint.sh"]
