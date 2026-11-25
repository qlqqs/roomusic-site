# roomusic-site

[ROOMusic](https://github.com/qlqqs/ROOMusic) 项目门户的源码：统计端与公开汇总页，以后加入门户首页、安装说明与文档。

## 目录

| 目录 | 内容 | 对外地址 |
| --- | --- | --- |
| `insights/` | 统计端 `roomusic-insights`（Go）：接收各实例的匿名心跳，公开汇总接口与使用统计页 | `https://roomusic.org/stats`、`/api/v1/` |
| `deploy/site/` | 门户（容器 `roomusic-site`，含统计端与门户页面）的 Compose、Dockerfile 与部署说明 | |
| `site/` | 预留：门户页面 | `https://roomusic.org/` 下的其他路径 |
| `docs/` | 心跳格式与统计端合同 | |

所有页面共用域名 `roomusic.org`，按路径区分：`/` 是门户首页，`/stats` 是使用统计。门户页面由统计端程序一起提供（`-site site`），构建镜像时复制进去。

统计端收集的字段与关闭方法见 ROOMusic 的[匿名统计说明](https://github.com/qlqqs/ROOMusic/blob/main/docs/insights.md)；心跳格式与统计端的处理规则见 [docs/heartbeat.md](docs/heartbeat.md)。

## 开发

```bash
mise trust && mise install
cd insights
mise exec -- go vet ./...
mise exec -- go test ./...
```

本地运行统计端：`mise exec -- go run ./cmd/roomusic-insights -data ../temp/dev/insights -site ../site`，默认监听 `127.0.0.1:18110`。

## 部署

见 [deploy/site/README.md](deploy/site/README.md)。

## 许可

AGPL-3.0，见 [LICENSE](LICENSE)。
