# web

这里放独立的前端项目源码。

前端拥有独立的依赖、开发服务器、构建和部署流程，通过 `/api` 调用后端接口。开发环境的前端 origin 需要加入 `conf/config.yaml` 的 `cors.allowed_origins`。

前端构建产物不由 Go 服务托管，也不会被 `scripts/package.sh` 放入后端生产包；请使用 Nginx、CDN 或独立的静态站点服务部署。生产环境可由网关将 `/api` 反向代理到 Go 服务。

