# 门户部署

门户 `roomusic.org` 由一个容器 `roomusic-site` 提供：统计端程序 `roomusic-insights` 接收各实例的匿名心跳，同时提供门户首页（`/`）、使用统计（`/stats`）和接口（`/api/v1/`）。门户页面在构建镜像时从 `site/` 复制进去。

统计端收集的字段与规则见[匿名统计说明](https://github.com/qlqqs/ROOMusic/blob/main/docs/insights.md)与 [ADR 0008](https://github.com/qlqqs/ROOMusic/blob/main/docs/architecture/adr/0008-instance-insights.md)，心跳格式与处理规则见[心跳格式与统计端合同](../../docs/heartbeat.md)。

## 启动

在本目录：

```bash
mkdir -p data && sudo chown 1000:1000 data
docker compose up -d --build
```

- 只监听宿主机 `127.0.0.1:18110`，由反向代理对外提供 HTTPS。
- 数据在 `data/instances.json`，每次写入先写临时文件再改名；备份这个文件即可。
- 网段由 Docker 自动分配。统计端按请求头 `X-Real-IP` 限速，没有这个头时按连接对端地址；端口只开在宿主机回环地址上，所以只有本机的反向代理能设置它。

## 反向代理

站点 `roomusic.org`，HTTPS 证书由反向代理申请。整站转发到 `http://127.0.0.1:18110`，转发时设置：

```nginx
proxy_set_header Host $host;
proxy_set_header X-Real-IP $remote_addr;
client_max_body_size 8k;
```

DNS 给 `roomusic.org` 加 A 记录指向服务器。使用 Cloudflare 代理时，反向代理收到的 `$remote_addr` 是 Cloudflare 的地址，限速会按 Cloudflare 节点计数；只解析不代理（灰色云朵）时是客户端地址。

## 用面板管理（如 1Panel）

- 先在本仓库构建镜像：`docker build -f deploy/site/Dockerfile -t roomusic-site:$(git rev-parse --short HEAD) .`。
- 把 `compose.yaml` 改成引用这个镜像（去掉 `build`），连同数据目录放进面板能管理的编排目录；升级时构建新镜像、在面板里改镜像标签后重建容器。
- 网站用面板的“反向代理”指向 `http://127.0.0.1:18110`，HTTPS 证书也在面板里申请。
- 域名开了 Cloudflare 代理（橙色云朵）时，把反向代理里的 `proxy_set_header X-Real-IP $remote_addr;` 改成
  `proxy_set_header X-Real-IP $http_cf_connecting_ip;`，否则所有实例会按少数几个 Cloudflare 节点地址一起限速。

## 更新

```bash
git pull && docker compose up -d --build
```

## 从 roomusic-insights 迁移

旧部署在 `deploy/insights/`，Compose 项目名和容器名都是 `roomusic-insights`。新旧项目占用同一个端口，先停旧的再启动新的：

```bash
# 在旧部署目录 deploy/insights/
docker compose -p roomusic-insights down
# 回到仓库根目录，拉取改名后的代码，把数据目录移到新位置
cd ../.. && git pull
mv deploy/insights/data deploy/site/data
cd deploy/site && docker compose up -d --build
```

数据格式不变，`instances.json` 原样沿用。用面板管理的，在面板里删除旧编排（保留数据目录），按上一节用 `roomusic-site` 镜像新建编排，数据目录指向原来的位置；反向代理地址不变。

## 查看完整汇总

公开页和 `/api/v1/summary` 只有活跃实例数和版本占比。维护者要看心跳里的全部分布时，在服务器上运行：

```bash
docker exec roomusic-site roomusic-insights -summary -data /data
```
