# 第1阶段：构建应用（构建镜像不进入最终镜像）
FROM golang:1.27.5 AS build

ARG GOPROXY
ARG GOSUMDB
ARG GOPRIVATE
ARG TARGETOS
ARG TARGETARCH

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags '-s -w' -v -o dmp ./cmd/dmp

# 第2阶段：精简运行时（Debian 12 bookworm，glibc 2.36）
FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive

# 仅保留 DST 32/64 位运行、SteamCMD、面板控制台与自动下载所需的最小依赖
RUN dpkg --add-architecture i386 \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        wget \
        screen \
        procps \
        tar \
        gzip \
        unzip \
        lib32gcc-s1 \
        lib32stdc++6 \
        libcurl4-gnutls-dev \
        libcurl4-gnutls-dev:i386 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

WORKDIR /root

COPY --from=build /app/dmp /root/dmp
COPY --from=build /app/docker/entry-point.sh /root/entry-point.sh
COPY --from=build /app/embedFS/shell/manual_install.sh /root/manual_install.sh
COPY --from=build /app/embedFS/shell/manual_update.sh /root/manual_update.sh
COPY --from=build /app/embedFS/shell/install_luajit_x86.sh /root/install_luajit_x86.sh
# 卷会遮蔽 /root/dmp_files，因此把内嵌 x64 LuaJIT 放到镜像系统目录供入口脚本填充
COPY --from=build /app/embedFS/luajit /usr/local/share/dmp/luajit

RUN chmod +x /root/dmp /root/entry-point.sh /root/manual_install.sh /root/manual_update.sh /root/install_luajit_x86.sh \
    && mkdir -p /root/data /root/.klei /root/dmp_files/luajit /root/logs /root/dst /root/steamcmd

# 环境变量
# - 平台暴露端口，默认为 8082（compose 可覆盖）
ENV DMP_PORT=8082
# 是否以容器方式启动
ENV DMP_IN_CONTAINER=1
# 首次启动自动下载安装 DST；已安装时跳过，可设为 0 关闭
ENV DMP_AUTO_INSTALL_GAME=1

# web端口
EXPOSE 8082/tcp

ENTRYPOINT ["/root/entry-point.sh"]
