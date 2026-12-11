FROM golang:alpine AS builder

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/wallet-app ./cmd/app/main.go

FROM alpine:latest
WORKDIR /app

COPY --from=builder /app/wallet-app .
COPY config.env .

EXPOSE 8080
CMD ["./wallet-app"]
