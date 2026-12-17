#!/bin/bash

# DMP 容器入口脚本
# - 首次启动自动补齐 SteamCMD（缺失时）
# - 首次启动自动安装 DST（可用 DMP_AUTO_INSTALL_GAME=0 关闭）
# - 每次启动自动补齐 32 位 LuaJIT 启动器（已存在包则跳过下载）
# - 已有 64 位自定义 LuaJIT 启动器时保持不动；缺失时使用内嵌的 x64 LuaJIT

set -u

DMP_HOME="${DMP_HOME:-/root}"
STEAM_DIR="$DMP_HOME/steamcmd"
DST_DIR="$DMP_HOME/dst"
DMP_PORT="${DMP_PORT:-80}"
export DMP_IN_CONTAINER="${DMP_IN_CONTAINER:-1}"

cd "$DMP_HOME" || exit 1

log() {
    echo "[entrypoint] $*"
}

cleanup() {
    trap - SIGTERM SIGINT
    log "received stop signal, stopping dmp..."
    if [ -n "${DMP_PID:-}" ] && kill -0 "$DMP_PID" 2>/dev/null; then
        kill -TERM "$DMP_PID" 2>/dev/null || true
        wait "$DMP_PID" 2>/dev/null || true
    fi
    exit 0
}
trap cleanup SIGTERM SIGINT

download_file() {
    local url="$1"
    local output="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fL --retry 2 --connect-timeout 15 --max-time 300 -o "$output" "$url"
    elif command -v wget >/dev/null 2>&1; then
        wget -T 30 -t 2 -O "$output" "$url"
    else
        return 1
    fi
}

install_steamcmd() {
    if [ -f "$STEAM_DIR/steamcmd.sh" ]; then
        log "steamcmd already installed"
        return 0
    fi

    log "steamcmd not found, downloading..."
    mkdir -p "$STEAM_DIR" || return 1
    local tmp_dir
    tmp_dir=$(mktemp -d)
    local archive="$tmp_dir/steamcmd_linux.tar.gz"
    local urls=(
        "https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz"
        "https://media.steampowered.com/client/installer/steamcmd_linux.tar.gz"
    )
    local url
    for url in "${urls[@]}"; do
        rm -f "$archive"
        if download_file "$url" "$archive" && tar -zxf "$archive" -C "$STEAM_DIR" && [ -f "$STEAM_DIR/steamcmd.sh" ]; then
            chmod +x "$STEAM_DIR/steamcmd.sh" 2>/dev/null || true
            rm -rf "$tmp_dir"
            log "steamcmd installed"
            return 0
        fi
    done
    rm -rf "$tmp_dir"
    log "WARN: steamcmd download failed"
    return 1
}

populate_luajit() {
    mkdir -p "$DMP_HOME/dmp_files/luajit"
    if [ -d /usr/local/share/dmp/luajit ]; then
        cp -a /usr/local/share/dmp/luajit/. "$DMP_HOME/dmp_files/luajit/" 2>/dev/null || true
    fi
}

link_so() {
    if [ -f /usr/lib/x86_64-linux-gnu/libcurl-gnutls.so.4 ] && [ -d "$DST_DIR/bin64/lib64" ]; then
        ln -sfn /usr/lib/x86_64-linux-gnu/libcurl-gnutls.so.4 "$DST_DIR/bin64/lib64/libcurl-gnutls.so.4" || true
    fi
    if [ -f /usr/lib/i386-linux-gnu/libcurl-gnutls.so.4 ] && [ -d "$DST_DIR/bin/lib32" ]; then
        ln -sfn /usr/lib/i386-linux-gnu/libcurl-gnutls.so.4 "$DST_DIR/bin/lib32/libcurl-gnutls.so.4" || true
    fi
}

dst_installed() {
    [ -x "$DST_DIR/bin/dontstarve_dedicated_server_nullrenderer" ] \
        || [ -x "$DST_DIR/bin64/dontstarve_dedicated_server_nullrenderer_x64" ]
}

auto_install_game() {
    if dst_installed; then
        return 0
    fi
    if [ "${DMP_AUTO_INSTALL_GAME:-1}" != "1" ]; then
        log "DST not installed, DMP_AUTO_INSTALL_GAME=${DMP_AUTO_INSTALL_GAME:-1}, skip auto install"
        return 0
    fi
    if [ ! -f "$DMP_HOME/manual_install.sh" ]; then
        log "WARN: manual_install.sh missing, cannot auto install DST"
        return 0
    fi
    log "DST not installed, starting automatic download/install via SteamCMD (set DMP_AUTO_INSTALL_GAME=0 to disable)..."
    if (cd "$DMP_HOME" && DMP_IN_CONTAINER=1 WORK_DIR="$DMP_HOME" bash "$DMP_HOME/manual_install.sh"); then
        log "DST automatic install finished"
    else
        log "WARN: DST automatic install failed; start the panel and use its game install page, or check docker logs"
    fi
}

ensure_x64_luajit() {
    [ -d "$DST_DIR/bin64" ] || return 0
    local wrapper="$DST_DIR/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit"
    [ -f "$wrapper" ] && return 0
    [ -d "$DMP_HOME/dmp_files/luajit" ] || return 0
    cp -a "$DMP_HOME/dmp_files/luajit/." "$DST_DIR/bin64/" 2>/dev/null || true
    cat > "$wrapper" <<'EOF'
#!/bin/bash
cd "$(dirname "$0")" || exit 1
export LD_PRELOAD=./libpreload.so
exec ./dontstarve_dedicated_server_nullrenderer_x64 "$@"
EOF
    chmod 0755 "$wrapper" 2>/dev/null || true
    log "64-bit LuaJIT launcher installed"
}

ensure_x86_luajit() {
    [ -d "$DST_DIR/bin" ] || return 0
    [ -f "$DMP_HOME/install_luajit_x86.sh" ] || return 0
    if (cd "$DMP_HOME" && WORK_DIR="$DMP_HOME" bash "$DMP_HOME/install_luajit_x86.sh"); then
        log "32-bit LuaJIT launcher ready"
    else
        log "WARN: 32-bit LuaJIT setup failed; 32-bit-luajit start type will fall back to stock 32-bit server"
    fi
}

mkdir -p "$DMP_HOME/data" "$DMP_HOME/.klei" "$DMP_HOME/logs" "$DMP_HOME/dmp_files/luajit" "$DST_DIR" "$STEAM_DIR"
populate_luajit
install_steamcmd || true
link_so
auto_install_game
link_so
ensure_x64_luajit
ensure_x86_luajit

DMP_ARGS=("./dmp" "-bind" "$DMP_PORT" "-dbpath" "./data" "-level" "${LEVEL:-info}")
if [ "${TLS:-false}" = "true" ]; then
    TLS_CERT="${TLS_CERT:-/etc/ssl/dmp/fullchain.pem}"
    TLS_KEY="${TLS_KEY:-/etc/ssl/dmp/privkey.pem}"
    DMP_ARGS+=("-cert" "$TLS_CERT" "-key" "$TLS_KEY")
    log "TLS enabled, cert: $TLS_CERT, key: $TLS_KEY"
fi

log "starting dmp on port $DMP_PORT"
"${DMP_ARGS[@]}" 2>&1 &
DMP_PID=$!

set +e
wait "$DMP_PID"
exit $?
