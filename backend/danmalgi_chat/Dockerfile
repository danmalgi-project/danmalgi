FROM golang:1.24.3 AS builder

ENV CGO_ENABLED=1 GOOS=linux GOARCH=amd64

WORKDIR /app

RUN apt-get update && apt-get install -y libwebp-dev && rm -rf /var/lib/apt/lists/*

COPY . .

RUN go mod download

RUN go build -o ./chat ./cmd/chat/main.go

FROM gcr.io/distroless/cc

COPY --from=builder /app/chat /cmd/chat/chat

ENTRYPOINT ["/cmd/chat/chat"]