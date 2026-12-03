# Docker Compose 部署

应用镜像包含前台、后台和 Go API。Compose 同时运行应用和 Redis，数据库、上传文件、日志和 Redis 数据都保存在 `data/` 下。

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

如果使用发布镜像而不是仓库中的文件，可以只下载 `docker-compose.yml`、`config.yml.example`、`.env.example` 和本说明到同一个目录。

## 2. 生成并填写密钥

为 `.env` 中的 `DJ_APP_SECRET_KEY`、`DJ_JWT_SECRET`、`DJ_USER_JWT_SECRET` 分别执行一次：

```bash
openssl rand -hex 32
```

把三个不同的结果写入 `.env` 对应字段，并把 `config.yml` 中的 `web.admin_path` 改成不容易被猜到的路径。生产模式会拒绝默认密钥、过短密钥和重复密钥。

`DJ_DEFAULT_ADMIN_USERNAME` 和 `DJ_DEFAULT_ADMIN_PASSWORD` 可以留空。首次启动时程序会在容器日志中显示一次随机管理员密码，登录后立即修改。如果希望自行指定初始账号，把它们写入 `.env`，密码至少 8 位并包含大写字母、小写字母和数字。

## 3. 启动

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

Compose 更新：

```bash
docker compose build --pull app
docker compose up -d
docker compose logs --tail=200 app
```

更新前停止写入并备份整个 `data/` 目录、`config.yml` 和 `.env`：

```bash
docker compose stop app
tar -czf dujiao-backup-$(date +%F).tar.gz data config.yml .env
```

备份后执行 `docker compose up -d`。

## 密码和密钥放在哪里

- 应用密钥、JWT 密钥、Redis 密码、SMTP 密码、Telegram Bot Token、验证码密钥等放在 `.env`。该文件只保存在服务器，权限设为 `600`，不要提交 Git。后端会把这些 `DJ_...` 变量映射到配置。
- 首次管理员密码由程序打印到容器日志，只显示一次。单容器查看方式是 `docker logs dujiao-next`，Compose 查看方式是 `docker compose logs app`。忘记后，单容器执行 `docker exec -it dujiao-next ./dujiao-next admin reset-password --username 管理员用户名`，Compose 执行 `docker compose exec app ./dujiao-next admin reset-password --username 管理员用户名`，命令都会交互式要求输入新密码。
- Compose 没有把 Redis 端口映射到宿主机，Redis 只在内部网络可见。Redis 密码保存在 `.env`，并由 Compose 和应用共同使用。
- 支付渠道、上游凭证和站点设置优先在管理后台配置，相关加密数据仍由 `app.secret_key` 保护。

## 停止和查看状态

```bash
docker compose ps
docker compose logs --tail=200 app
docker compose stop
docker compose down
```

不要使用 `docker compose down -v`，否则会删除 Compose 管理的卷。此文件使用宿主机目录挂载，`data/`、`config.yml` 和 `.env` 仍需自行备份。
