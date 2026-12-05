FROM golang:1.25-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY market ./market
RUN CGO_ENABLED=0 go build -trimpath -o /out/market ./market/src

FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S market \
    && adduser -S -G market market

COPY --from=build /out/market /usr/local/bin/market

USER market
EXPOSE 28080
ENTRYPOINT ["/usr/local/bin/market"]
