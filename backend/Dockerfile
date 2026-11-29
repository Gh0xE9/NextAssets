# 构建上下文必须是仓库根目录:
#   docker build -f backend/Dockerfile .

# ---------- 阶段 1: 构建前端 ----------
FROM node:22-alpine AS frontend
WORKDIR /fe
# pnpm + 锁文件保证依赖版本一致;esbuild 构建脚本通过 ignoredBuiltDependencies 放行
RUN npm install -g pnpm@12.10.1 --registry=https://registry.npmmirror.com
COPY frontend/package.json frontend/pnpm-workspace.yaml frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --config.strict-dep-builds=false --registry=https://registry.npmmirror.com
COPY frontend/ ./
RUN pnpm run build

# ---------- 阶段 2: 构建后端 ----------
FROM golang:1.26-alpine AS backend
WORKDIR /src
ENV GOPROXY=https://goproxy.cn,direct
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
# 用新构建的前端产物替换嵌入的 dict 目录
COPY --from=frontend /fe/dist /fe/dist
RUN rm -rf dict && cp -r /fe/dist dict
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/nextassets .

# ---------- 阶段 3: 运行镜像 ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend /out/nextassets /app/nextassets
EXPOSE 8080
ENTRYPOINT ["/app/nextassets"]
