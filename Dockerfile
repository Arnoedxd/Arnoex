# syntax=docker/dockerfile:1
#
# 两种出镜像方式，共用同一个 runtime 基础层（工具链）：
#
# ① 默认（最后一个 stage `prebuilt`，CI 用）：不在镜像里编译，放入**预编译好的
#    Linux 单二进制**。二进制由 CI 的 binaries job 交叉编译（纯 Go、无 QEMU），按目标
#    架构放在构建上下文的 dist/<TARGETARCH>/arnoex。这样多架构构建时 arm64 只需模拟
#    apt 层，不再模拟 Vite/Go 编译，速度快得多。手动准备二进制：
#      cd web && npm run build:static && cd ..
#      mkdir -p server/webui/dist && cp -R web/out/. server/webui/dist/
#      CGO_ENABLED=0 GOARCH=amd64 go build -tags embedui -o dist/amd64/arnoex ./cmd/arnoex
#      docker build -t arnoex:local .
#
# ② `--target source`（docker-compose.yml 用）：在镜像里从源码编译前端与 Go，
#    宿主机只需要 docker，不依赖任何第三方预构建镜像：
#      docker build --target source -t arnoex:local .
#    BuildKit 只构建目标 stage 依赖的部分，① 不会触发这里的 web/go 编译 stage。

# ── 源码编译：前端静态导出 ─────────────────────────
FROM node:22-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build:static

# ── 源码编译：内嵌前端的 Go 单二进制 ────────────────
FROM golang:1.27.5-bookworm AS gobuild
# .dockerignore 排除了 .git，镜像内拿不到 git describe，版本号由构建参数传入。
# 缺省 dev；Docker 部署升级通过重建镜像完成。
ARG ARNOEX_VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/out ./server/webui/dist
RUN CGO_ENABLED=0 go build -tags embedui -trimpath \
      -ldflags "-s -w -buildid= -X main.version=${ARNOEX_VERSION#v}" \
      -o /out/arnoex ./cmd/arnoex

# ── 运行时基础层（两种方式共用）─────────────────────
FROM python:3.12-slim-bookworm AS runtime
# 常用工具：ripgrep / curl / vim + recon 常备件 + 系统 Chromium。
# Node.js 运行时（供用户自行配置的 MCP/工具使用，不预装任何 MCP 服务）。
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates ripgrep curl wget vim git jq unzip chromium \
      dnsutils iputils-ping netcat-openbsd inetutils-telnet whois nmap \
    && curl -fsSL https://deb.nodesource.com/setup_24.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/*
# 容器内 Chromium 轻量包装：仅在容器 root 下追加 --no-sandbox，仅在开启 ARNOEX MITM
# 流量录制（NODE_EXTRA_CA_CERTS 非空）时忽略自签名代理证书错误；使用 exec 透明保留

RUN printf '%s\n' \
      '#!/bin/sh' \
      'extra=""' \
      'if [ "$(id -u)" = "0" ]; then extra="$extra --no-sandbox"; fi' \
      'if [ -n "${NODE_EXTRA_CA_CERTS:-}" ]; then extra="$extra --ignore-certificate-errors"; fi' \
      'exec /usr/bin/chromium $extra "$@"' \
      > /usr/local/bin/arnoex-chromium \
    && chmod +x /usr/local/bin/arnoex-chromium
ENV CHROME_PATH=/usr/local/bin/arnoex-chromium
# 预装 StealthCDP（全局提供 stealthcdp / stealthcdp-mcp 6 工具 MCP 服务与零 Token CLI），
# 运行时直接命中全局二进制，不再联网下载。
WORKDIR /app
# 守护启动脚本：进程退出后按退出码决定是否重新拉起；同时负责转发 SIGTERM。
# 把 SIGTERM 转发给 arnoex —— docker stop 只把信号发给 PID 1，
# 不转发的话 arnoex 收不到、做不了优雅关闭，10 秒后被 SIGKILL 硬杀。
COPY start.sh /app/start.sh
COPY unrestricted-prompt.md /app/unrestricted-prompt.md
COPY LICENSE NOTICE /app/
COPY THIRD_PARTY_NOTICES /app/THIRD_PARTY_NOTICES
RUN sed -i 's/\r$//' /app/start.sh && chmod +x /app/start.sh
# data/（SQLite + jwt.key）持久化点
VOLUME ["/app/data"]
EXPOSE 8787 8788
ENTRYPOINT ["/app/start.sh"]
CMD ["-addr", ":8787", "-proxy", ":8788"]

# ── ② 源码编译出的二进制 ────────────────────────────
FROM runtime AS source
COPY --from=gobuild /out/arnoex /app/arnoex
RUN chmod +x /app/arnoex /app/start.sh

# ── ① 预编译二进制（默认 stage，保持在最后）──────────
FROM runtime AS prebuilt
ARG TARGETARCH
# 预编译好的对应架构二进制（dist/amd64/arnoex 或 dist/arm64/arnoex）
COPY dist/${TARGETARCH}/arnoex /app/arnoex
RUN chmod +x /app/arnoex /app/start.sh
