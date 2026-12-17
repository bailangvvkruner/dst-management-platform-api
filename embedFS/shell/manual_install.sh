#!/bin/bash

# 设置错误处理
set -e

# 定义变量
WORK_DIR=$(pwd)
STEAM_DIR="$WORK_DIR/steamcmd"
DST_DIR="$WORK_DIR/dst"

# 错误处理函数
function error_exit() {
    echo -e "==>dmp@@ 安装失败 @@dmp<=="
    exit 1
}

# 设置trap捕获所有错误
trap error_exit ERR

# 工具函数
function install_ubuntu() {
    dpkg --add-architecture i386
    apt-get update -y
    apt-get install -y screen wget
    apt-get install -y lib32gcc1 || true	# ubuntu ≤ 22
    apt-get install -y lib32gcc-s1 || true
    apt-get install -y libcurl4-gnutls-dev:i386 || error_exit
    apt-get install -y libcurl4-gnutls-dev || true
    apt-get install -y lib32stdc++6 || error_exit
}

function install_rhel() {
    yum -y install epel-release
    yum update -y
    yum -y install glibc.i686 libstdc++.i686 libcurl.i686
    yum -y install glibc libstdc++ libcurl
    yum -y install screen wget
    ln -sf /usr/lib/libcurl.so.4 /usr/lib/libcurl-gnutls.so.4
}

function check_screen() {
    if ! which screen > /dev/null 2>&1; then
        echo -e "screen命令安装失败"
        error_exit
    fi
}

function check_wget() {
    if ! which wget > /dev/null 2>&1; then
        echo -e "wget命令安装失败"
        error_exit
    fi
}

# 安装依赖
OS=$(grep -P "^ID=" /etc/os-release | awk -F'=' '{print($2)}' | sed "s/['\"]//g")
# 容器镜像已内置运行依赖，避免面板内重建/更新时再次 apt-get 修改容器
if [[ "${DMP_IN_CONTAINER}" != "1" ]]; then
    if [[ "${OS}" == "ubuntu" || "${OS}" == "debian" ]]; then
        install_ubuntu
    else
        if grep -P "^ID_LIKE=" /etc/os-release | awk -F'=' '{print($2)}' | sed "s/['\"]//g" | grep rhel > /dev/null 2>&1; then
            install_rhel
        else
            echo -e "系统不支持"
            error_exit
        fi
    fi
fi

# 检查screen命令
check_screen

# 检查wget命令
check_wget

# 仅在缺失时安装 steamcmd，保留已完成的 SteamCMD 自更新文件
cd "$WORK_DIR" || error_exit
if [[ ! -f "$STEAM_DIR/steamcmd.sh" ]]; then
    rm -f steamcmd_linux.tar.gz
    if ! wget -O steamcmd_linux.tar.gz https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz; then
        wget -O steamcmd_linux.tar.gz https://media.steampowered.com/client/installer/steamcmd_linux.tar.gz || error_exit
    fi
    mkdir -p "$STEAM_DIR"
    tar -zxvf steamcmd_linux.tar.gz -C "$STEAM_DIR" || error_exit
    rm -f steamcmd_linux.tar.gz
fi

# 安装DST
cd "$STEAM_DIR" || error_exit
./steamcmd.sh +force_install_dir "$DST_DIR" +login anonymous +app_update 343050 validate +quit || true
# 第一次安装dst可能会失败
./steamcmd.sh +force_install_dir "$DST_DIR" +login anonymous +app_update 343050 validate +quit

# PR77 清理可能损坏的acf文件
rm -rf "$DST_DIR/steamapps/appmanifest_343050.acf"

# 一些必要的so文件
cd "$WORK_DIR" || error_exit
# 2026年10月09日 新版本dst不兼容steam自带的GNU Standard C++ Library
# cp steamcmd/linux32/libstdc++.so.6 dst/bin/lib32/

# 2026年11月10日 取消PR166的软连接
#if [[ "${OS}" == "ubuntu" || "${OS}" == "debian" ]]; then
#	LIBSTDCPP32=/usr/lib/i386-linux-gnu/libstdc++.so.6
#else
#	LIBSTDCPP32=/usr/lib/libstdc++.so.6
#fi
#if [[ ! -f "$LIBSTDCPP32" ]]; then
#	error_exit
#fi
#
#ln -sfn "$LIBSTDCPP32" "$DST_DIR/bin/lib32/libstdc++.so.6"
if [[ "${OS}" == "ubuntu" || "${OS}" == "debian" ]]; then
	[ ! -L "dst/bin64/lib64/libcurl-gnutls.so.4" ] && ln -sf /usr/lib/x86_64-linux-gnu/libcurl-gnutls.so.4 dst/bin64/lib64/libcurl-gnutls.so.4
	[ ! -L "dst/bin/lib32/libcurl-gnutls.so.4" ] && ln -sf /usr/lib/i386-linux-gnu/libcurl-gnutls.so.4 dst/bin/lib32/libcurl-gnutls.so.4
else
	[ ! -L "dst/bin64/lib64/libcurl-gnutls.so.4" ] && ln -sf /usr/lib64/libcurl.so.4 dst/bin64/lib64/libcurl-gnutls.so.4
	[ ! -L "dst/bin/lib32/libcurl-gnutls.so.4" ] && ln -sf /usr/lib/libcurl.so.4 dst/bin/lib32/libcurl-gnutls.so.4
fi

# 64位 luajit：仅在尚未安装时写入，保留已有的自定义 x64 LuaJIT 启动器
cd "$WORK_DIR" || error_exit
if [[ ! -f "dst/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit" && -d "dmp_files/luajit" ]]; then
    mkdir -p dst/bin64
    cp -a dmp_files/luajit/* dst/bin64/ || true
    cat >dst/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit <<-"EOF"
#!/bin/bash
cd "$(dirname "$0")" || exit 1
export LD_PRELOAD=./libpreload.so
exec ./dontstarve_dedicated_server_nullrenderer_x64 "$@"
EOF
    if [[ -f dst/bin64/dontstarve_dedicated_server_nullrenderer_x64 ]]; then
        chmod --reference=dst/bin64/dontstarve_dedicated_server_nullrenderer_x64 dst/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit 2>/dev/null || chmod +x dst/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit
    else
        chmod +x dst/bin64/dontstarve_dedicated_server_nullrenderer_x64_luajit
    fi
fi

# 32位 LuaJIT：独立启动器 dontstarve_dedicated_server_nullrenderer_luajit，不覆盖原版二进制
if [[ -f "$WORK_DIR/install_luajit_x86.sh" ]]; then
    bash "$WORK_DIR/install_luajit_x86.sh" || echo -e "[WARN] 32位 LuaJIT 安装失败，可稍后重试 install_luajit_x86.sh"
fi

# 清理
cd "$WORK_DIR" || error_exit
rm -f steamcmd_linux.tar.gz

# 安装完成
echo -e "==>dmp@@ 安装完成 @@dmp<=="
