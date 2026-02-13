# syntax=docker/dockerfile:1

FROM golang:1.22-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/testforge ./cmd/testforge

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates

COPY --from=builder /out/testforge /app/testforge
COPY web /app/web
COPY samples /app/samples

EXPOSE 8089
ENV PORT=8089
ENV ENABLE_PERSISTENCE=false

CMD ["/app/testforge"]
