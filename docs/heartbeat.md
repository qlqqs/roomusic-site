# 心跳格式与统计端合同

ROOMusic 实例一侧（生成、发送、管理员接口）的合同在 ROOMusic 仓库的 `.trellis/spec/backend/insights-contracts.md`；决策见它的 ADR 0008。

## 心跳

- `POST /api/v1/heartbeat`，`Content-Type: application/json`，不超过 4 KiB，成功 204。
- 字段固定为 `schema`、`instance_id`、`version`、`os`、`arch`、`container`、`library{tracks,releases}`、`members`、
  `features{auto_curation,steward_model,mcp_token,lan_devices,dsp,scheduled_scan,plugins}`、`devices_30d{browser,upnp,cast,airplay}`。`cast` 自 `schema` 2 起必填，`airplay` 自 `schema` 3 起必填。
- 分档：曲库 `0`、`1-999`、`1k-10k`、`10k-50k`、`50k+`；成员 `1`、`2-5`、`6-20`、`21+`；插件与设备 `0`、`1`、`2-5`、`6+`。
- 严格解码：每个字段恰好出现一次，未知字段、大小写变体、null、错误类型与枚举、尾随数据都返回 400。
- 样本在 `insights/testdata/heartbeats/`，每个版本一份；最新版本样本的字段与 ROOMusic 的 `backend/internal/app/testdata/api-samples/insights/status.json` 里的 `payload` 一致。

## 改格式的顺序

1. 在本仓库让统计端接收新版本（`heartbeat.Version` 提升，旧版本继续接收），补样本，上线。
2. 再在 ROOMusic 提升 `schema.Version`，开始发送新版本，并同步它的接口样本。

统计端不引用 ROOMusic 的 Go 包，解码与校验在 `insights/internal/heartbeat` 自己维护。

## 统计端

- 先按来源限速（IPv4 /32、IPv6 /64，每小时 30 次，超出 429），再校验格式。
  请求带合法且不含 zone 的 `X-Real-IP` 时按它限速，否则按连接对端地址。IP 只在内存的限速表里，过期清理，不写文件或日志。
- 存储：`<data>/instances.json`，按 `instance_id` 保存 `first_seen`、`last_seen` 与最新载荷；先写临时文件再改名；启动时读入；90 天未见的实例删除。
- 同时接受 `schema` 1、2、3。`cast` 分布只计近 30 天活跃且使用 `schema` 2 或更高版本的实例，`airplay` 分布只计近 30 天活跃且使用 `schema` 3 的实例。
- `GET /api/v1/summary`：公开的使用统计，结构见 `insights/internal/collector/public.go` 的 `PublicSummary`：
  `generated_at`、`active_7d`、`active_30d`，以及 `versions`（实例最多的 4 个版本，从新到旧，其余并入 `other`）。心跳里的其他字段不公开。
- `GET /stats`：使用统计页，内容与公开接口相同，不加载外部资源。
- `GET /`、`/logo.svg`、`/fonts/*.woff2`：用 `-site <目录>` 指定门户页面目录时提供门户首页（镜像里是 `/site`）；不指定时 `GET /` 跳转（302）到 `/stats`。
- 完整汇总只给维护者本地看：`roomusic-insights -summary -data <数据目录>` 把全部分布以 JSON 打到标准输出（会顺带清理 90 天未见的实例）。
- 部署：非 root、只读根文件系统、`cap_drop: [ALL]`、只监听 `127.0.0.1:18110`，由反向代理提供 HTTPS。
