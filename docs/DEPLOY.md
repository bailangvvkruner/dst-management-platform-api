# DMP 部署与旧版 dst-admin-go 迁移命令

以下命令以部署目录 `/data/dmp`、旧版目录 `/data/dst`、房间 1（DMP 集群目录 `Cluster_1`）为例。
执行迁移前请确认没有玩家在线；所有复制操作在旧目录保留备份，确认新面板正常后再自行清理。

## 1. 备份与停止旧服务

```bash
# 记录旧状态
docker ps -a > /data/dst/backup-$(date +%Y%m%d-%H%M%S)-docker-ps.txt

# 优雅关闭旧 DST 世界（在旧容器内对 screen 会话发送 c_shutdown()）
docker exec dst-admin-go screen -S DST_8level_Master_MyDediServer -X stuff 'c_shutdown()\r'
docker exec dst-admin-go screen -S DST_8level_Caves_MyDediServer -X stuff 'c_shutdown()\r'
sleep 10
docker exec dst-admin-go screen -ls || true

# 停止旧面板容器（保留容器与镜像用于回滚；如需彻底移除再执行 docker rm）
docker stop dst-admin-go
```

> 旧容器内 screen 名称可能随房间名不同而变化，可先执行 `docker exec dst-admin-go screen -ls` 查看。

## 2. 创建 DMP 目录并复制游戏/模组/存档

```bash
mkdir -p /data/dmp/{data,logs,dmp_files,steamcmd,dst,klei/DoNotStarveTogether}

# 复制整个 DST 服务端，包括：
#   - mods/DontStarveLuaJit2
#   - mods/zz_hidden_tweaks、mods/zz_mem_tuner
#   - ugc_mods（旧面板下载的创意工坊模组）
#   - bin / bin64（32/64 位二进制与旧 LuaJIT 启动器）
cp -a /data/dst/dst-dedicated-server/. /data/dmp/dst/

# 旧 ugc_mods 目录名是集群名 MyDediServer；DMP 使用 Cluster_<房间ID>
if [ -d /data/dmp/dst/ugc_mods/MyDediServer ] && [ ! -e /data/dmp/dst/ugc_mods/Cluster_1 ]; then
  cp -a /data/dmp/dst/ugc_mods/MyDediServer /data/dmp/dst/ugc_mods/Cluster_1
fi

# 复制旧存档（包含 Master/Caves 存档、cluster.ini、server.ini、modoverrides.lua 等）
cp -a /data/dst/data/DoNotStarveTogether/MyDediServer /data/dmp/klei/DoNotStarveTogether/Cluster_1

# 可选：复制旧的密码/配置记录备份（DMP 使用自己的数据库与用户体系）
cp -a /data/dst/data/password.txt /data/dmp/data/legacy-password.txt 2>/dev/null || true
```

## 3. 启动 DMP 容器

```bash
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
      - DMP_IN_CONTAINER=1
      # 可选：SteamCMD 访问受限时配置代理
      # - HTTP_PROXY=http://127.0.0.1:7890
      # - HTTPS_PROXY=http://127.0.0.1:7890
      # - ALL_PROXY=http://127.0.0.1:7890
      # - NO_PROXY=127.0.0.1,localhost
YAML
docker compose up -d
docker logs -f dmp
```

启动日志中应能看到：

- SteamCMD 已存在时跳过下载；
- 32 位 LuaJIT 启动器 `dst/bin/dontstarve_dedicated_server_nullrenderer_luajit` 已就绪（已有模组包则跳过网络下载）；
- `starting dmp on port 8082`。

> 如果 `/data/dmp/dst` 已存在可用的旧 `DontStarveLuaJit2` 模组目录，`install_luajit_x86.sh` 会校验 `libInjector.so`、`deps/libfrida-gum.so`、`bin/linux/lib32/libInjector.so` 后直接复用，并重写指向新路径的启动器与注入标记 `dst/data/unsafedata/ds_luajit_injector.path`。

## 4. 在 DMP 中恢复旧房间

### 方式 A：通过旧存档 ZIP 导入（推荐，保留存档/模组配置）

1. 将旧存档打包（zip 根目录可以是 `MyDediServer/` 或直接 `cluster.ini`）：

   ```bash
   cd /data/dst/data/DoNotStarveTogether
   zip -qr /data/dmp/legacy-MyDediServer.zip MyDediServer
   ```

2. 浏览器访问 `http://服务器IP:8082`，注册管理员并登录。
3. 在「房间 / 存档导入」中上传 `legacy-MyDediServer.zip` 新建房间；或在已有房间中导入替换存档。
4. 进入房间设置：
   - 将世界端口设置为旧端口（例如 Master `10999`、Caves `10998`，Master/MasterPort `10888` 等，以旧 `server.ini`/`cluster.ini` 为准）；
   - 启动类型选择 **32-bit-luajit**；
   - 模组页右上角隐藏模式按需求选择 `自动`/`隐藏`/`关闭`；
   - 保存房间配置。
5. 由于新导入房间的 `Cluster_<id>` 目录与旧存档复制路径可能不同：导入功能会自动把存档 save 目录复制到数据库中的 `Cluster_<房间ID>`；同时把第 2 步准备好的 `ugc_mods/Cluster_1` 与 `dst/mods/*` 保持对应房间 ID 为 `1`。若导入后房间 ID 不是 1，请把 `ugc_mods` 目录重命名为 `Cluster_<房间ID>`：

   ```bash
   # 仅在房间 ID 不是 1 时执行，<ID> 替换为实际房间 ID
   # mv /data/dmp/dst/ugc_mods/Cluster_1 /data/dmp/dst/ugc_mods/Cluster_<ID>
   ```

6. 启动世界，查看日志确认 LuaJIT 与模组隐藏生效：

   ```bash
   docker exec dmp screen -ls
   docker exec dmp sh -c 'tail -n 100 dst/data/DoNotStarveTogether/Cluster_1/Master/server_log.txt'
   # 应有 DontStarveLuaJit2 / zz_hidden_tweaks / zz_mem_tuner 加载日志
   ```

### 方式 B：直接使用已复制的 Cluster_1（适合不想打包上传的场景）

如果已经在第 2 步复制好 `/data/dmp/klei/DoNotStarveTogether/Cluster_1`，可以通过 DMP API 创建房间并指定与旧配置一致的参数；或者先用方式 A 导入后再把旧存档内容覆盖回 `Cluster_1`（先停止世界）。推荐使用面板新建房间后，把旧 `Master/save`、`Caves/save`、`modoverrides.lua`、`leveldataoverride.lua` 等覆盖到对应 `Cluster_1` 目录，并在面板中设置启动类型为 `32-bit-luajit`、隐藏模式为 `auto`/`hide`。

## 5. 验证接口与功能

```bash
# 检查容器与端口
docker ps --filter name=dmp
ss -lntup | grep 8082 || true

# 查看 32 位 LuaJIT 启动器与注入标记
ls -l /data/dmp/dst/bin/dontstarve_dedicated_server_nullrenderer_luajit
cat /data/dmp/dst/data/unsafedata/ds_luajit_injector.path
ls -l /data/dmp/dst/bin/lib32/libInjector.so

# 查看模组隐藏标记（客户端隐藏时 modinfo.lua 含 client_only_mod = true）
grep -n "client_only_mod\|all_clients_require_mod" /data/dmp/dst/mods/DontStarveLuaJit2/modinfo.lua
```

DMP API 路径前缀为 `/v3`（不是旧版 `/api`）。隐藏模组接口示例：

```bash
# 登录获取 token
TOKEN=$(curl -s -X POST http://127.0.0.1:8082/v3/user/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"你的密码"}' | jq -r .data)

# 查询/设置房间 1 的隐藏模式：auto / hide / off
curl -s 'http://127.0.0.1:8082/v3/mod/hide_mode?roomID=1' -H "X-DMP-TOKEN: $TOKEN"
curl -s -X PUT http://127.0.0.1:8082/v3/mod/hide_mode \
  -H 'Content-Type: application/json' -H "X-DMP-TOKEN: $TOKEN" \
  -d '{"roomID":1,"mode":"hide"}'
```

## 6. 回滚到旧版 dst-admin-go

旧目录 `/data/dst` 未被删除，旧镜像 `dst-admin-go:latest` 与旧容器配置仍在（若未 `docker rm`）：

```bash
docker stop dmp
cd /data/dst
docker start dst-admin-go
# 如需彻底回到旧 compose：
# docker compose -f /data/dst/docker-compose.yml up -d
```

回滚前请确认新容器已停止，避免两个 DST 占用同一 UDP 端口。
