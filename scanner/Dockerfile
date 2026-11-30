FROM golang:1.27-bookworm AS build
ARG GOPROXY=https://proxy.golang.org,direct
ARG DEBIAN_MIRROR=
WORKDIR /build

RUN if [ -n "$DEBIAN_MIRROR" ]; then sed -i "s|deb.debian.org|$DEBIAN_MIRROR|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; fi; \
    apt-get update && apt-get install -y --no-install-recommends libpcap-dev && rm -rf /var/lib/apt/lists/*
COPY scanner/go.mod scanner/go.sum scanner/
COPY fscan/ fscan/
WORKDIR /build/scanner
ENV GOPROXY=${GOPROXY}
RUN go mod download
COPY scanner/ .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/nextassets_scanner .

FROM debian:bookworm-slim
ARG DEBIAN_MIRROR=
RUN if [ -n "$DEBIAN_MIRROR" ]; then sed -i "s|deb.debian.org|$DEBIAN_MIRROR|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; fi
RUN apt-get update && apt-get install -y --no-install-recommends \
      chromium ca-certificates tzdata curl libpcap0.8 \
    && rm -rf /var/lib/apt/lists/*

ENV CHROME_PATH=/usr/bin/chromium
WORKDIR /app
COPY --from=build /out/nextassets_scanner /app/nextassets_scanner

COPY --from=build /build/fscan/webscan/pocs /app/pocs
ENV FSCAN_POC_PATH=/app/pocs

ENV GEOLITE_CITY_PATH=/app/mmdb/GeoLite2-City.mmdb \
    GEOLITE_ASN_PATH=/app/mmdb/GeoLite2-ASN.mmdb
ENTRYPOINT ["/app/nextassets_scanner"]
CMD ["agent"]
