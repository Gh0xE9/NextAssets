FROM node:22-alpine AS frontend
ARG NPM_REGISTRY=https://registry.npmjs.org
WORKDIR /fe

RUN npm install -g pnpm@12.10.1 --registry=${NPM_REGISTRY}
COPY frontend/package.json frontend/pnpm-workspace.yaml frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --config.strict-dep-builds=false --registry=${NPM_REGISTRY}
COPY frontend/ ./
RUN pnpm run build

FROM golang:1.27-alpine AS backend
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /src
ENV GOPROXY=${GOPROXY}
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./

COPY --from=frontend /fe/dist /fe/dist
RUN rm -rf dict && cp -r /fe/dist dict
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/nextassets .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/nextassets-mcp ./cmd/nextassets-mcp

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata font-wqy-zenhei && adduser -D -H -u 10001 nextassets
WORKDIR /app
COPY --from=backend /out/nextassets /app/nextassets
COPY --from=backend /out/nextassets-mcp /app/nextassets-mcp
ENV GIN_MODE=release NEXTASSETS_SERVER_HOST=0.0.0.0
USER nextassets
EXPOSE 8080
ENTRYPOINT ["/app/nextassets"]
