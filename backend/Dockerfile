# 构建上下文必须是仓库根目录:
#   docker build -f backend/Dockerfile .

# ---------- 阶段 1: 构建前端 ----------
FROM node:22-alpine AS frontend
ARG NPM_REGISTRY=https://registry.npmjs.org
WORKDIR /fe
# pnpm + 锁文件保证依赖版本一致;esbuild 构建脚本通过 ignoredBuiltDependencies 放行
RUN npm install -g pnpm@12.10.1 --registry=${NPM_REGISTRY}
COPY frontend/package.json frontend/pnpm-workspace.yaml frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --config.strict-dep-builds=false --registry=${NPM_REGISTRY}
COPY frontend/ ./
RUN pnpm run build

# ---------- 阶段 2: 构建后端 ----------
# Go 1.27.4+ 含 net/http 安全修复
FROM golang:1.27-alpine AS backend
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
ENV GOPROXY=${GOPROXY}
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
# 用新构建的前端产物替换嵌入的 dict 目录
COPY --from=frontend /fe/dist /fe/dist
RUN rm -rf dict && cp -r /fe/dist dict
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/nextassets .

# ---------- 阶段 3: 运行镜像 ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata font-wqy-zenhei && adduser -D -H -u 10001 nextassets
WORKDIR /app
COPY --from=backend /out/nextassets /app/nextassets
ENV GIN_MODE=release NEXTASSETS_SERVER_HOST=0.0.0.0
USER nextassets
EXPOSE 8080
ENTRYPOINT ["/app/nextassets"]
