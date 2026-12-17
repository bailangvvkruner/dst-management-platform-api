# DMP 饥荒管理平台（32/64 位 + 隐藏模组 Fork）

基于 [miracleEverywhere/dst-management-platform-api](https://github.com/miracleEverywhere/dst-management-platform-api) 的增强分支，源码与镜像发布在：

- 源码：<https://github.com/bailangvvkruner/dst-management-platform-api>
- 前端：<https://github.com/bailangvvkruner/dst-management-platform-web>
- 镜像：`ghcr.io/bailangvvkruner/dst-management-platform-api:latest`

## 本 Fork 新增内容

1. **存档导入/导出与模组管理**：沿用 DMP 的存档 ZIP 导入/导出、模组搜索/下载/配置/禁用等能力。
2. **隐藏模组（hide_mods）**：按房间设置三种模式：
   - `auto`（默认）：隐藏 `all_clients_require_mod != true` 的模组；
   - `hide`：强制隐藏全部模组；
   - `off`：取消隐藏。
   - 接口：`GET /v3/mod/hide_mode?roomID=1`、`PUT /v3/mod/hide_mode`（JSON：`{"roomID":1,"mode":"hide"}`）。
   - 只修改 `modinfo.lua` 隐藏标记，不删除 `modoverrides.lua` 中的模组；在保存模组配置、启用/禁用、下载、删除、房间创建/更新、导入存档、启动世界后自动应用。
   - 前端模组页右上角提供 `隐藏 / 关闭 / 自动` 切换。
3. **启动类型可选 32 位 / 64 位 + LuaJIT**：
   - `32-bit`：原版 32 位
   - `32-bit-luajit`：32 位 + LuaJIT（独立启动器 `bin/dontstarve_dedicated_server_nullrenderer_luajit`，不动原版二进制）
   - `64-bit`：原版 64 位
   - `luajit`：64 位 + LuaJIT（前端标注 LuaJIT (64-bit)）
4. **自动网络下载**：
   - 容器首次启动且未检测到 DST 时，自动下载 SteamCMD 并通过 SteamCMD 安装 DST（`DMP_AUTO_INSTALL_GAME=0` 可关闭）。
   - 自动下载安装 32 位 LuaJIT 发行包（GitHub Release，带 sha256 校验与 gh-proxy 镜像回退），已安装时跳过（`DMP_LUAJIT_X86_FORCE=1` 可强制更新）。
   - 自动补齐 64 位 LuaJIT 启动器；已有自定义 x64 启动器时保留不动。
5. **精简 Docker 镜像**：多阶段构建，运行时 `debian:bookworm-slim`，静态编译 Go，仅保留运行依赖。
6. **自动构建发布**：推送 `v*` 标签触发 GitHub Actions，构建 `dmp.tgz` / `dmp_darwin.tgz` / `dmp-lite.tgz` 草稿 Release，并推送 GHCR 镜像 `:v3.2.10` 与 `:latest`。
7. **AI 全流式调用**：AI 诊断与游戏内 AI 对话的所有 Chat Completions 请求统一使用 `stream: true`，支持流式工具调用（tool_calls 增量聚合）与正文增量回调；诊断报告继续通过 SSE 流式输出。向量（embedding）接口协议本身不支持流式，保持普通请求。
8. **TMI 控制台搜索物品 / 实体**：参考 TMIR 模组（Too Many Items Rearranged）的搜索能力，在 TMI 工具页新增搜索框和历史记录，支持中文名、英文名、prefab 代码搜索及多关键词组合（空格分隔），结果可分页并直接生成到玩家背包/脚下；接口：`GET /v3/tools/tmi/search?keyword=关键词&page=1&pageSize=20`。

## 快速部署（Docker Compose）

```bash
mkdir -p /data/dmp/{data,logs,dmp_files,steamcmd,klei,dst} /data/dmp/klei/DoNotStarveTogether
cd /data/dmp
cat > docker-compose.yml <<'YAML'
services:
  dmp:
    image: ghcr.io/bailangvvkruner/dst-management-platform-api:latest
    container_name: dmp
    restart: unless-stopped
    network_mode: host
    ulimits:
      stack: 67108864
      core: 0
    tmpfs:
      - /tmp:exec,mode:1777
    volumes:
      - ./klei:/root/.klei
      - ./data:/root/data
      - ./dst:/root/dst
      - ./logs:/root/logs
      - ./dmp_files:/root/dmp_files
      - ./steamcmd:/root/steamcmd
      - /etc/localtime:/etc/localtime:ro
    environment:
      - TZ=Asia/Shanghai
      - DMP_PORT=8082
      - LEVEL=info
      - DMP_AUTO_INSTALL_GAME=1
YAML
docker compose pull
docker compose up -d
docker logs -f dmp
```

访问 `http://服务器IP:8082`，首次使用注册管理员账号。

## 从旧版 dst-admin-go 迁移（MyDediServer / ugc_mods / 本地模组）

完整命令见 [docs/DEPLOY.md](docs/DEPLOY.md)。核心流程：

1. 停止旧面板容器并优雅关闭 DST 世界；
2. 复制旧游戏目录（包含 `mods/DontStarveLuaJit2`、`zz_hidden_tweaks`、`zz_mem_tuner`、`ugc_mods`）到 `/data/dmp/dst`；
3. 将旧 `ugc_mods/MyDediServer` 重命名为 `ugc_mods/Cluster_1`（DMP 房间 1 的集群名为 `Cluster_1`）；
4. 复制旧存档 `MyDediServer` 到 `/data/dmp/klei/DoNotStarveTogether/Cluster_1`；
5. 启动 DMP，在面板或接口中导入/配置房间，设置端口、`32-bit-luajit` 与 `hide_mods`；
6. 启动世界并验证日志/模组隐藏。

## 上游文档

- [docs/README.md](docs/README.md)
- 上游文档：<https://docs.miraclesses.top>
