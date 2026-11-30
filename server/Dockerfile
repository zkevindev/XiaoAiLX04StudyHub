FROM golang:1.26.2-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/studyhub ./cmd/studyhub

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata poppler-utils poppler-data font-noto-cjk tesseract-ocr tesseract-ocr-data-chi_sim
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /out/studyhub /app/studyhub
COPY web /app/web
VOLUME ["/data"]
ENV LISTEN_ADDR=:8765 DATA_DIR=/data MUSIC_DIR=/data/music WEB_DIR=/app/web
EXPOSE 8765
ENTRYPOINT ["/app/studyhub"]
