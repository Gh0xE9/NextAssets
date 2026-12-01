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
ARG NUCLEI_VERSION=v3.11.1
ARG NUCLEI_DOWNLOAD=https://github.com/projectdiscovery/nuclei/releases/download
RUN if [ -n "$DEBIAN_MIRROR" ]; then sed -i "s|deb.debian.org|$DEBIAN_MIRROR|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; fi
RUN apt-get update && apt-get install -y --no-install-recommends \
      chromium ca-certificates tzdata curl libpcap0.8 unzip \
    && rm -rf /var/lib/apt/lists/*

# Nuclei powers the optional nuclei scan engine (user-maintained templates).
# The image still builds when every download fails; the engine reports the
# missing binary at run time and the other engines keep working.
RUN mkdir -p /tmp/nuclei \
 && (curl -fsSL --max-time 300 "https://gh-proxy.com/${NUCLEI_DOWNLOAD}/${NUCLEI_VERSION}/nuclei_${NUCLEI_VERSION#v}_linux_amd64.zip" -o /tmp/nuclei/nuclei.zip \
     || curl -fsSL --max-time 300 "${NUCLEI_DOWNLOAD}/${NUCLEI_VERSION}/nuclei_${NUCLEI_VERSION#v}_linux_amd64.zip" -o /tmp/nuclei/nuclei.zip) \
 && unzip -o /tmp/nuclei/nuclei.zip nuclei -d /usr/local/bin \
 && chmod +x /usr/local/bin/nuclei \
 || echo "warning: nuclei download failed; the nuclei engine will be unavailable in this image"

ENV CHROME_PATH=/usr/bin/chromium
WORKDIR /app
COPY --from=build /out/nextassets_scanner /app/nextassets_scanner

COPY --from=build /build/fscan/webscan/pocs /app/pocs
ENV FSCAN_POC_PATH=/app/pocs

# Host-mounted GeoLite2 (if present) overrides this path. A redistributable
# DB-IP IP to Country Lite database (CC-BY 4.0, https://db-ip.com) is baked in
# so public addresses still get a country when MaxMind files are absent.
ARG DBIP_COUNTRY_URL=https://download.db-ip.com/free/dbip-country-lite-2026-11.mmdb.gz
RUN mkdir -p /app/mmdb-builtin \
 && (curl -fsSL "$DBIP_COUNTRY_URL" | gunzip > /app/mmdb-builtin/dbip-country-lite.mmdb \
     || rm -f /app/mmdb-builtin/dbip-country-lite.mmdb)
ENV GEOLITE_CITY_PATH=/app/mmdb/GeoLite2-City.mmdb \
    GEOLITE_ASN_PATH=/app/mmdb/GeoLite2-ASN.mmdb \
    GEOIP_COUNTRY_PATH=/app/mmdb-builtin/dbip-country-lite.mmdb
ENTRYPOINT ["/app/nextassets_scanner"]
CMD ["agent"]
