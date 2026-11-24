# 门户页面

`roomusic.org` 的门户页面：

- `index.html`：首页，介绍 ROOMusic、展示功能与安装步骤。不加载外部资源，样式与脚本都在页面里。
- `logo.svg`：站点图标，与 ROOMusic 仓库 `docs/brand/logo.svg` 相同。
- `fonts/`：标题用的思源宋体 Light 与 Cormorant Garamond 子集（SIL OFL 1.1）。改了 `h1`–`h3` 的文字后运行 `fonts/fetch.sh` 重新生成。

门户页面与统计端共用域名 `roomusic.org`，由统计端程序一起提供：`/` 是首页，`/stats` 与 `/api/v1/` 是统计端。只发布 `index.html`、`logo.svg` 和 `fonts/*.woff2`。公开汇总接口 `https://roomusic.org/api/v1/summary` 可以给门户页面读取，统计端本身不依赖这里。
