# syntax=docker/dockerfile:1

FROM node:20-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.23-alpine AS backend-builder
WORKDIR /app
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY backend/ ./backend/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/securemeet ./backend/cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=backend-builder /out/securemeet /app/securemeet
COPY --from=frontend-builder /app/frontend/dist /app/frontend/dist

ENV APP_ENV=production
ENV HOST=0.0.0.0
ENV PORT=3000
ENV FRONTEND_DIST=/app/frontend/dist
ENV AUDIT_LOGS_DIR=/tmp/audit-logs

USER nonroot:nonroot
EXPOSE 3000

ENTRYPOINT ["/app/securemeet"]
