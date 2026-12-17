#!/bin/bash
# 32 位 Linux LuaJIT 自动安装器
#
# 功能：
#   1. 游戏目录缺少 DontStarveLuaJit2 时，自动从 GitHub Release 下载 linux_x86_Mod.zip
#      （支持 gh-proxy 加速镜像，并校验 sha256）；
#   2. 安装 32 位 stub libInjector.so、注入路径标记与独立启动器
#      dontstarve_dedicated_server_nullrenderer_luajit；
#   3. 不修改原版 32 位/64 位启动器，可重复执行（幂等）。

set -euo pipefail

WORK_DIR="${WORK_DIR:-$(pwd)}"
GAME_DIR="${GAME_DIR:-$WORK_DIR/dst}"
MOD_NAME="DontStarveLuaJit2"
MOD_DIR="$GAME_DIR/mods/$MOD_NAME"

# 已知可用的 32 位 LuaJIT 发行包（DontStarveLuaJIT2 仓库预览版）
LUAJIT_TAG="${DMP_LUAJIT_X86_TAG:-preview-49721099639-5ccd530}"
LUAJIT_URL="${DMP_LUAJIT_X86_URL:-https://github.com/bailangvvkruner/DontStarveLuaJIT2/releases/download/${LUAJIT_TAG}/linux_x86_Mod.zip}"
# 用户覆盖 URL 时可同时覆盖 DMP_LUAJIT_X86_SHA256；置空字符串可跳过校验
LUAJIT_SHA256="${DMP_LUAJIT_X86_SHA256-54cc3b355fe2d0e7666759bdbc683375149b54f86c45d1b3b11372bdcd8c9bde}"
LUAJIT_MIRRORS="${DMP_LUAJIT_X86_MIRRORS:-https://gh-proxy.com/ https://ghfast.top/}"

log() {
    echo "[luajit-x86] $*"
}

die() {
    echo "[luajit-x86] ERROR: $*" >&2
    exit 1
}

cleanup_dir=""
cleanup() {
    if [ -n "$cleanup_dir" ] && [ -d "$cleanup_dir" ]; then
        rm -rf "$cleanup_dir"
    fi
}
trap cleanup EXIT

download_and_extract() {
    cleanup_dir=$(mktemp -d)
    local archive="$cleanup_dir/linux_x86_Mod.zip"
    local extracted="$cleanup_dir/extract"
    local urls=()
    urls+=("$LUAJIT_URL")
    local mirror
    for mirror in $LUAJIT_MIRRORS; do
        urls+=("${mirror%/}/${LUAJIT_URL}")
    done

    local downloaded=0
    local url
    for url in "${urls[@]}"; do
        [ -n "$url" ] || continue
        log "download: $url"
        rm -f "$archive"
        if command -v curl >/dev/null 2>&1; then
            if ! curl -fL --retry 2 --connect-timeout 15 --max-time 300 -o "$archive" "$url"; then
                continue
            fi
        elif command -v wget >/dev/null 2>&1; then
            if ! wget -T 30 -t 2 -O "$archive" "$url"; then
                continue
            fi
        else
            die "未找到 curl 或 wget，无法下载 LuaJIT 包"
        fi

        if [ ! -s "$archive" ]; then
            continue
        fi
        if [ -n "$LUAJIT_SHA256" ]; then
            if command -v sha256sum >/dev/null 2>&1; then
                local actual
                actual=$(sha256sum "$archive" | awk '{print $1}')
                if [ "$actual" != "$LUAJIT_SHA256" ]; then
                    log "sha256 不匹配（$actual），尝试下一个下载源"
                    continue
                fi
            else
                log "警告：未找到 sha256sum，跳过校验"
            fi
        fi
        downloaded=1
        break
    done

    if [ "$downloaded" != "1" ]; then
        die "LuaJIT 32 位安装包下载失败；可设置 DMP_LUAJIT_X86_URL 指向可访问的镜像/文件"
    fi

    mkdir -p "$extracted"
    if command -v unzip >/dev/null 2>&1; then
        unzip -q -o "$archive" -d "$extracted"
    elif command -v python3 >/dev/null 2>&1; then
        python3 - "$archive" "$extracted" <<'PY'
import sys, zipfile
zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])
PY
    else
        die "未找到 unzip 或 python3，无法解压 LuaJIT 包"
    fi

    local root=""
    if [ -f "$extracted/libInjector.so" ]; then
        root="$extracted"
    elif [ -f "$extracted/Mod/libInjector.so" ]; then
        root="$extracted/Mod"
    else
        local candidate
        candidate=$(find "$extracted" -maxdepth 3 -name libInjector.so -type f | head -n1 || true)
        if [ -n "$candidate" ]; then
            root=$(dirname "$candidate")
        fi
    fi
    [ -n "$root" ] || die "安装包中未找到 libInjector.so"
    [ -f "$root/deps/libfrida-gum.so" ] || die "安装包中缺少 deps/libfrida-gum.so"
    [ -f "$root/bin/linux/lib32/libInjector.so" ] || die "安装包中缺少 bin/linux/lib32/libInjector.so"

    mkdir -p "$GAME_DIR/mods"
    # 先在临时目录完成校验，确认完整后再替换现有模组目录
    rm -rf "$MOD_DIR.new"
    mkdir -p "$MOD_DIR.new"
    cp -a "$root/." "$MOD_DIR.new/"
    rm -rf "$MOD_DIR"
    mv "$MOD_DIR.new" "$MOD_DIR"
    log "LuaJIT 32 位包已安装到 $MOD_DIR"
}

ensure_mod_package() {
    if [ "${DMP_LUAJIT_X86_FORCE:-0}" != "1" ] \
        && [ -f "$MOD_DIR/libInjector.so" ] \
        && [ -f "$MOD_DIR/deps/libfrida-gum.so" ] \
        && [ -f "$MOD_DIR/bin/linux/lib32/libInjector.so" ]; then
        log "已存在可用的 32 位 LuaJIT 包，跳过下载"
        return 0
    fi
    download_and_extract
}

install_launcher() {
    local stub_src="$MOD_DIR/bin/linux/lib32/libInjector.so"
    [ -f "$stub_src" ] || die "缺少 32 位 stub: $stub_src"
    [ -f "$MOD_DIR/libInjector.so" ] || die "缺少真实注入模块: $MOD_DIR/libInjector.so"

    mkdir -p "$GAME_DIR/bin/lib32" "$GAME_DIR/data/unsafedata"
    cp -f "$stub_src" "$GAME_DIR/bin/lib32/libInjector.so"
    chmod 0644 "$GAME_DIR/bin/lib32/libInjector.so" 2>/dev/null || true

    local marker="$GAME_DIR/data/unsafedata/ds_luajit_injector.path"
    printf '%s\n' "$MOD_DIR/libInjector.so" > "$marker"

    local launcher="$GAME_DIR/bin/dontstarve_dedicated_server_nullrenderer_luajit"
    cat > "$launcher" <<EOF
#!/bin/sh
set -eu
bin_dir=\$(CDPATH= cd -- "\$(dirname -- "\$0")" && pwd)
mod_root="\$bin_dir/../mods/${MOD_NAME}"
export TRACY_NO_INVARIANT_CHECK="\${TRACY_NO_INVARIANT_CHECK:-1}"
export LD_LIBRARY_PATH="\$bin_dir/lib32:\$mod_root/deps\${LD_LIBRARY_PATH:+:\$LD_LIBRARY_PATH}"
export LD_PRELOAD="\$bin_dir/lib32/libInjector.so\${LD_PRELOAD:+:\$LD_PRELOAD}"
cd "\$bin_dir"
exec "\$bin_dir/dontstarve_dedicated_server_nullrenderer" "\$@"
EOF
    chmod 0755 "$launcher"

    if [ ! -x "$GAME_DIR/bin/dontstarve_dedicated_server_nullrenderer" ]; then
        log "警告：未找到原版 32 位启动器 $GAME_DIR/bin/dontstarve_dedicated_server_nullrenderer"
    fi
    log "32 位 LuaJIT 启动器已就绪: $launcher"
}

main() {
    [ -d "$GAME_DIR" ] || die "游戏目录不存在: $GAME_DIR（请先安装/下载 DST）"
    [ -d "$GAME_DIR/bin" ] || die "缺少游戏 32 位目录: $GAME_DIR/bin（请先安装 DST）"
    ensure_mod_package
    install_launcher
    log "完成"
}

main "$@"
