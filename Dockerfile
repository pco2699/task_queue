FROM golang:1.24-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o taskqueue .

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/

COPY --from=builder /app/taskqueue .
COPY --from=builder /app/templates ./templates

# Create data directory for SQLite
RUN mkdir -p /data

EXPOSE 5000
CMD ["./taskqueue"]
