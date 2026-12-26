FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /go-service .

FROM alpine:3.22

COPY --from=builder /go-service /go-service

EXPOSE 8080 6060

ENTRYPOINT ["/go-service"]