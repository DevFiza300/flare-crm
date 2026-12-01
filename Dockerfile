FROM golang:1.27-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/flare ./cmd/server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/flare /app/flare
ENV FLARE_DB=/tmp/flare.db
ENV FLARE_SEED=true
ENV FLARE_COOKIE_SECURE=true
EXPOSE 10000
CMD ["/app/flare"]
