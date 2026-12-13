FROM golang:alpine AS builder

WORKDIR /src

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/trackingcf-api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/trackingcf-cli ./cmd/cli

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 appuser

WORKDIR /app

COPY --from=builder /out/trackingcf-api /app/trackingcf-api
COPY --from=builder /out/trackingcf-cli /app/trackingcf-cli

USER appuser

EXPOSE 3001

CMD ["/app/trackingcf-api"]
