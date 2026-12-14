FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 go build -o qlxd-monitor

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /qlxd
COPY --from=builder /app/qlxd-monitor .
VOLUME ["/qlxd"]
ENV EXE_DIR=/qlxd
ENTRYPOINT ["./qlxd-monitor"]
EXPOSE 8080