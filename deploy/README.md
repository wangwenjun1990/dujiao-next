# Docker Compose 部署

应用镜像包含前台、后台和 Go API。Compose 默认运行应用和 Redis，使用 SQLite；也可以叠加 `docker-compose.postgres.yml`，一并部署独立的 PostgreSQL 17。数据库、上传文件、日志和 Redis 数据都保存在 `data/` 下。

Compose 默认项目名为 `dujiao-next`，与其他同样放在 `deploy/` 目录下的项目隔离。`-p` 参数或 `COMPOSE_PROJECT_NAME` 环境变量可以覆盖该名称，使用时应确保项目名唯一。

运行时使用 `config.yml` 和 `.env`。仓库中的 `.example` 文件只用于首次生成这两个文件，实际文件已加入 Git 忽略规则。

## 1. 准备目录

```bash
git clone https://github.com/dujiao-next/dujiao-next.git
cd dujiao-next/deploy
mkdir -p data/{db,uploads,logs,redis}
cp config.yml.example config.yml
cp .env.example .env
chmod 700 data
chmod 600 config.yml
chmod 600 .env
```

如果使用发布镜像而不是仓库中的文件，可以只下载 `docker-compose.yml`、`config.yml.example`、`.env.example` 和本说明到同一个目录；使用 PostgreSQL 时还需下载 `docker-compose.postgres.yml`。

## 2. 生成并填写密钥

为 `.env` 中的 `DJ_APP_SECRET_KEY`、`DJ_JWT_SECRET`、`DJ_USER_JWT_SECRET` 分别执行一次：

```bash
openssl rand -hex 32
```

把三个不同的结果写入 `.env` 对应字段，并把 `config.yml` 中的 `web.admin_path` 改成不容易被猜到的路径。生产模式会拒绝默认密钥、过短密钥和重复密钥。

再生成一个随机密码，替换 `DJ_REDIS_PASSWORD` 和 `DJ_QUEUE_PASSWORD` 的占位值。这两个字段连接同一个 Redis，填写相同密码。

`DJ_DEFAULT_ADMIN_USERNAME` 和 `DJ_DEFAULT_ADMIN_PASSWORD` 可以留空。首次启动时程序会在容器日志中显示一次随机管理员密码，登录后立即修改。如果希望自行指定初始账号，把它们写入 `.env`，密码至少 8 位并包含大写字母、小写字母和数字。

## 3. 启动

### 可选：独立 PostgreSQL

新部署如果需要 PostgreSQL，在 `.env` 中取消 `COMPOSE_FILE` 行的注释，并填写单独生成的数据库密码：

```dotenv
COMPOSE_FILE=docker-compose.yml:docker-compose.postgres.yml
DJ_POSTGRES_DB=dujiao_next
DJ_POSTGRES_USER=dujiao_next
DJ_POSTGRES_PASSWORD=替换为openssl生成的随机密码
```

`docker-compose.postgres.yml` 可提交到 Git，其中只有环境变量引用和公开默认值。真实数据库凭据放在已被 Git 忽略的 `.env` 中，`.env.example` 只记录字段和占位值。数据库名称、用户名建议只使用字母、数字和下划线。

上述 `COMPOSE_FILE` 分隔符适用于 Linux；Windows 使用分号替代冒号。然后创建数据目录：

```bash
mkdir -p data/postgres
```

之后照常执行下面的 `docker compose` 命令即可。Compose 会启动 `app`、`redis`、`postgres` 三个服务，等待数据库和 Redis 健康后启动应用，首次启动自动创建表。应用通过环境变量覆盖 `config.yml` 中的 SQLite 数据库配置和连接池配置，无需手动修改 DSN；PostgreSQL 密码通过 `PGPASSWORD` 传入应用。

PostgreSQL 数据保存在 `data/postgres/`，5432 端口只在本项目的 Docker 网络内使用，不映射到宿主机，因此可以与 Sub2API 的 PostgreSQL 容器并行运行。两套服务使用各自的数据目录、凭据和网络。所有后续启动、更新、备份命令都需保留 `.env` 中的 `COMPOSE_FILE` 设置。

此方式用于新库部署，不会迁移已有 SQLite 数据。数据库初始化后，仅修改 `.env` 中的密码不会修改数据库内的用户密码；调整密码需要同步修改数据库用户。

### 启动 Compose

如果此前使用默认的 `deploy` 项目名运行，先确认并停止旧的 dujiao-next 应用和 Redis 容器，再按下方命令启动；数据继续使用原来的 `data/` 目录。如果 `deploy` 项目已混入其他应用，不要对整个项目执行 `down`，以免停止其他应用。

保持模板中的 `redis.enabled: true` 和 `queue.enabled: true`，并执行：

```bash
# 当前目录仍为 dujiao-next/deploy
docker compose build --pull app
docker compose up -d
docker compose ps
docker compose logs -f app
```

启动前可用 `docker compose config -q` 校验配置，避免直接输出包含密码的完整配置。

`docker compose build --pull app` 会使用仓库根目录的 `Dockerfile`，构建前端和 Go
后端，并生成包含完整前台、后台和 API 的本地镜像。首次构建会下载 Node、Go 和前端
依赖，可能需要几分钟。后续修改源码后重复执行这条命令即可重新打包。

如果你已经有发布镜像，也可以在 `.env` 中把 `DUJIAO_IMAGE` 改成例如
`dujiaonext/dujiao-next:latest`，然后执行：

```bash
docker compose pull app
docker compose up -d
```

默认只绑定到 Ubuntu 本机的 `127.0.0.1:8088`，适合由宿主机 Nginx、Caddy 或 Cloudflare Tunnel 反向代理。若暂时需要直接访问，可以在 `.env` 中设置 `APP_BIND=0.0.0.0`，然后执行 `docker compose up -d`。正式环境建议通过 HTTPS 反向代理对外提供服务。

健康检查地址是 `http://127.0.0.1:8088/health`。后台地址为 `https://你的域名` 加上 `config.yml` 中的 `web.admin_path`。

## 4. 更新和备份

更新前先完成下方对应数据库的备份，再更新 Compose 服务：

```bash
docker compose build --pull app
docker compose up -d
docker compose logs --tail=200 app
```

使用 SQLite 时，更新前停止应用并备份整个 `data/` 目录、`config.yml` 和 `.env`：

```bash
docker compose stop app
tar -czf dujiao-backup-$(date +%F).tar.gz data config.yml .env
```

备份后执行 `docker compose up -d`。

使用 PostgreSQL 时，先停止应用，通过 `pg_dump` 导出数据库，再备份其余文件；不要直接打包正在运行的 `data/postgres/` 作为数据库备份：

```bash
umask 077
docker compose stop app
docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > postgres-$(date +%F-%H%M%S).dump
docker compose stop redis
tar --exclude=data/postgres -czf dujiao-files-$(date +%F-%H%M%S).tar.gz data config.yml .env docker-compose.yml docker-compose.postgres.yml
docker compose up -d
```

确认数据库导出成功、备份文件可恢复，并将数据库 dump 和文件备份一起保存到服务器之外。`DJ_APP_SECRET_KEY` 用于解密已有敏感数据，务必保留。

## 密码和密钥放在哪里

- 应用密钥、JWT 密钥、Redis 密码、SMTP 密码、Telegram Bot Token、验证码密钥等放在 `.env`。该文件只保存在服务器，权限设为 `600`，不要提交 Git。后端会把这些 `DJ_...` 变量映射到配置。
- 首次管理员密码由程序打印到容器日志，只显示一次。单容器查看方式是 `docker logs dujiao-next`，Compose 查看方式是 `docker compose logs app`。忘记后，单容器执行 `docker exec -it dujiao-next ./dujiao-next admin reset-password --username 管理员用户名`，Compose 执行 `docker compose exec app ./dujiao-next admin reset-password --username 管理员用户名`，命令都会交互式要求输入新密码。
- Compose 没有把 Redis 端口映射到宿主机，Redis 只在内部网络可见。Redis 密码保存在 `.env`，并由 Compose 和应用共同使用。
- PostgreSQL 模式的数据库密码同样保存在 `.env` 的 `DJ_POSTGRES_PASSWORD` 中，由 Compose 同时传给 PostgreSQL 和应用。
- 支付渠道、上游凭证和站点设置优先在管理后台配置，相关加密数据仍由 `app.secret_key` 保护。

## 与已有 Sub2API 和宿主机 Caddy 共存

以下按全新部署 Dujiao、已有宿主机 Caddy 服务、配置文件位于 `/etc/caddy/Caddyfile` 说明。Dujiao 使用独立的 `dujiao-next` Compose 项目名、网络和数据目录，不复用 Sub2API 的 PostgreSQL 或 Redis，也不发布 5432、6379、80、443 端口。两套应用仍共享服务器 CPU、内存和磁盘，构建镜像期间尤其需要留出资源。

### 部署前检查

```bash
docker compose version
docker compose ls
docker ps --format 'table {{.Names}}\t{{.Ports}}'
free -h
df -h
ss -ltnp 'sport = :8088'
```

确认 `dujiao-next` 项目名未被其他应用使用、8088 端口空闲，并为商城准备一个解析到该服务器的新域名。不要替换 Sub2API 的域名或 Caddy 站点配置。若 8088 已占用，在 Dujiao 的 `.env` 中修改 `APP_PORT`，并同步修改下面的 Caddy 上游端口。

### 同步配置并启动

准备好服务器上的源码后，将本地已经配置好的四个文件同步到服务器的 `deploy/`：`docker-compose.yml`、`docker-compose.postgres.yml`、`config.yml`、`.env`。如果 Compose 模板尚未提交，本地生成的文件不会通过 `git clone` 或 `git pull` 自动出现在服务器上；`.env` 和 `config.yml` 始终需要单独传输，不要用示例文件覆盖已配置好的实际文件。

在服务器的 `deploy/` 目录执行：

```bash
mkdir -p data/{db,postgres,uploads,logs,redis}
chmod 700 . data
chmod 600 .env config.yml
docker compose config -q
docker compose build --pull app
docker compose up -d
docker compose ps
curl -fsS http://127.0.0.1:8088/health
```

### 配置可信代理

宿主机 Caddy 连接 Docker 发布端口时，应用通常看到 Docker 网关 IP，而不是 `127.0.0.1`。先查询本项目网关：

```bash
docker inspect "$(docker compose ps -q app)" --format '{{range .NetworkSettings.Networks}}{{println .Gateway}}{{end}}'
```

把输出的实际 IPv4 地址以 `/32` 形式补充到 `config.yml` 的 `server.trusted_proxies`，保留已有的回环地址。例如输出为 `172.19.0.1` 时：

```yaml
server:
  trusted_proxies:
    - 127.0.0.1/32
    - ::1/128
    - 172.19.0.1/32
```

上面只展示需要修改的字段，不要覆盖 `server` 下的其他配置，不要直接照抄示例网关。这样真实客户端 IP 才能用于登录限流等功能。修改后重新创建应用容器：

```bash
docker compose up -d --no-deps --force-recreate app
```

### 给现有 Caddy 增加站点

先备份现有配置：

```bash
cp /etc/caddy/Caddyfile /etc/caddy/Caddyfile.bak.$(date +%F-%H%M%S)
```

保留已有 Sub2API 站点，在文件中新增以下站点，并把 `shop.example.com` 换成商城真实域名：

```caddyfile
shop.example.com {
    reverse_proxy 127.0.0.1:8088
}
```

检查成功后再重载，不需要停止 Caddy：

```bash
caddy validate --config /etc/caddy/Caddyfile
systemctl reload caddy
curl -fsS https://shop.example.com/health
```

打开商城域名及 `config.yml` 中的后台路径，管理员账号和初始密码读取 `.env` 的 `DJ_DEFAULT_ADMIN_USERNAME`、`DJ_DEFAULT_ADMIN_PASSWORD`。登录后配置 SMTP、支付渠道、站点设置等业务凭据，并验证原有 Sub2API 域名仍可访问。

## 停止和查看状态

```bash
docker compose ps
docker compose logs --tail=200 app
docker compose stop
docker compose down
```

不要使用 `docker compose down -v`，否则会删除 Compose 管理的卷。此文件使用宿主机目录挂载，`data/`、`config.yml` 和 `.env` 仍需自行备份。
