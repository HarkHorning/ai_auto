FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /triage-api .

FROM alpine:3.21
RUN adduser -D -u 10001 appuser
USER appuser
WORKDIR /app
COPY --from=builder /triage-api /app/triage-api
EXPOSE 8080
ENTRYPOINT ["/app/triage-api"]
