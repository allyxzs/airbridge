# syntax=docker/dockerfile:1
FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache build-base
COPY . .
RUN go mod tidy
RUN go mod download
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/airbridge ./cmd/airbridge

FROM alpine:3.20
RUN adduser -D -H airbridge && apk add --no-cache ca-certificates sqlite-libs
COPY --from=build /out/airbridge /usr/local/bin/airbridge
RUN mkdir -p /data && chown airbridge:airbridge /data
USER airbridge
ENV AIRBRIDGE_DATA_DIR=/data AIRBRIDGE_HTTP_ADDR=0.0.0.0:8080
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/airbridge"]
