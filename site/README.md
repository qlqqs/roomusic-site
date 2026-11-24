# 门户页面

`roomusic.org` 的门户页面：

- `index.html`：首页，介绍 ROOMusic、展示功能与安装步骤。不加载外部资源，样式与脚本都在页面里。
- `logo.svg`：站点图标，与 ROOMusic 仓库 `docs/brand/logo.svg` 相同。

门户页面与统计端共用域名 `roomusic.org`：统计端占用 `/stats` 和 `/api/v1/`，门户首页上线后接管 `/`。公开汇总接口 `https://roomusic.org/api/v1/summary` 可以给门户页面读取，统计端本身不依赖这里。
