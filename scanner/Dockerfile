# 扫描器 / 分布式 Agent 镜像(含 Chromium,支持网页截图;内嵌 fscan 引擎)
# 构建上下文必须是仓库根目录:
#   docker build -f scanner/Dockerfile .

# ---------- 阶段 1: 构建(目录布局需满足 go.mod 的 replace ../fscan) ----------
FROM golang:1.26-bookworm AS build
WORKDIR /build
# SYN 扫描需要 libpcap(CGO)
RUN sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn/debian-security|g' /etc/apt/sources.list.d/debian.sources 2>/dev/null; \
    sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn/debian-security|g' /etc/apt/sources.list 2>/dev/null; \
    apt-get update && apt-get install -y --no-install-recommends libpcap-dev && rm -rf /var/lib/apt/lists/*
COPY scanner/go.mod scanner/go.sum scanner/
COPY fscan/ fscan/
WORKDIR /build/scanner
ENV GOPROXY=https://goproxy.cn,direct
RUN go mod download
COPY scanner/ .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/nextassets_scanner .

# ---------- 阶段 2: 运行镜像 ----------
FROM debian:bookworm-slim
# 网络受限环境下使用清华 Debian 镜像源
RUN sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn/debian-security|g' /etc/apt/sources.list.d/debian.sources 2>/dev/null; \
    sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn/debian-security|g' /etc/apt/sources.list 2>/dev/null; true
RUN apt-get update && apt-get install -y --no-install-recommends \
      chromium ca-certificates tzdata curl libpcap0.8 \
    && rm -rf /var/lib/apt/lists/*
# chromedp 会在 PATH 中找到 chromium
ENV CHROME_PATH=/usr/bin/chromium
WORKDIR /app
COPY --from=build /out/nextassets_scanner /app/nextassets_scanner
# fscan POC 规则(YAML)运行时需要
COPY --from=build /build/fscan/webscan/pocs /app/pocs
ENV FSCAN_POC_PATH=/app/pocs
# GeoLite2 数据库受 MaxMind EULA 限制,不在镜像中分发,运行时挂载:
#   -v ./scanner/mmdb:/app/mmdb
ENV GEOLITE_CITY_PATH=/app/mmdb/GeoLite2-City.mmdb \
    GEOLITE_ASN_PATH=/app/mmdb/GeoLite2-ASN.mmdb
ENTRYPOINT ["/app/nextassets_scanner"]
CMD ["agent"]
