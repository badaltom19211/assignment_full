FROM node:22-alpine AS web
WORKDIR /src/frontend
RUN corepack enable pnpm
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm run build

FROM golang:1.23-alpine AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /deploycheck ./cmd/server

FROM alpine:3.21
RUN addgroup -S deploycheck && adduser -S deploycheck -G deploycheck \
    && mkdir -p /app/data && chown -R deploycheck:deploycheck /app
WORKDIR /app
COPY --from=api /deploycheck /app/deploycheck
COPY --from=web /src/frontend/dist /app/web
USER deploycheck
ENV ADDRESS=:8080 DATA_FILE=/app/data/runs.json WEB_DIR=/app/web
EXPOSE 8080
VOLUME ["/app/data"]
HEALTHCHECK --interval=10s --timeout=2s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/api/health || exit 1
ENTRYPOINT ["/app/deploycheck"]

