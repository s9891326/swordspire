# 正式部署用的映像：建置好的前端、伺服器與遊戲內容放在同一個容器（NFR-08）。
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY migrations/ migrations/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3
WORKDIR /app
COPY --from=server /out/server ./server
COPY --from=web /src/web/dist ./web
COPY content/ content/
ENV SWORDSPIRE_ADDR=:8080 \
    SWORDSPIRE_METRICS_ADDR=:9090 \
    SWORDSPIRE_CONTENT_DIR=content \
    SWORDSPIRE_WEB_DIR=web
EXPOSE 8080 9090
USER nobody
ENTRYPOINT ["/app/server"]
