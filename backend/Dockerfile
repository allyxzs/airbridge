# Multi-stage build for the AirBridge Go node.
FROM golang:1.27.4-alpine3.24 AS build
WORKDIR /src
RUN apk add --no-cache build-base
COPY . .
RUN go version && go mod tidy -v
RUN CGO_ENABLED=1 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/airbridge ./cmd/airbridge

FROM alpine:3.24
RUN addgroup -S airbridge && adduser -S -G airbridge -H airbridge \
    && apk add --no-cache ca-certificates sqlite-libs wget
COPY --from=build /out/airbridge /usr/local/bin/airbridge
RUN mkdir -p /data && chown airbridge:airbridge /data
USER airbridge
ENV AIRBRIDGE_DATA_DIR=/data AIRBRIDGE_HTTP_ADDR=0.0.0.0:8080
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/airbridge"]
