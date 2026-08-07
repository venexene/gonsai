FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /server ./cmd/server/

FROM alpine:3.24
COPY --from=builder /server /usr/local/bin/gonsai
COPY .env.example /.env
COPY web/ /web/
COPY migrations/ /migrations/
ENTRYPOINT ["/usr/local/bin/gonsai"]