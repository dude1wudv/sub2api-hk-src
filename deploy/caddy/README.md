# 公益入口西安、咸阳 IP 准入

`free.xjtu.shop.caddy` 使用 `client_ip` 匹配公益 API 的公网出口。HK 的 Caddy 全局配置通过 `trusted_proxies`、`trusted_proxies_strict` 和 `client_ip_headers CF-Connecting-IP` 从可信 Cloudflare 连接获取客户端地址。部署前核对当前 IPv4、IPv6 代理网段与 Cloudflare 公布的范围。

## 生成候选配置

在仓库根目录运行以下命令。原始数据和生成的匹配表保存在临时目录。更新数据时固定新的上游提交，并用同样的步骤重新验证。

```bash
set -eu
work=$(mktemp -d)
revision=f1781b7f9b7a17c96246433d83804404f0a22120
source_url="https://raw.githubusercontent.com/lionsoul2014/ip2region/$revision/data"
curl -fLsS "$source_url/ipv4_source.txt" -o "$work/ipv4_source.txt"
curl -fLsS "$source_url/ipv6_source.txt" -o "$work/ipv6_source.txt"
python3 deploy/caddy/generate-xian-xianyang-cidrs.py \
    "$work/ipv4_source.txt" "$work/ipv6_source.txt" \
    > "$work/charity-xian-xianyang.cidr.caddy"
cp deploy/caddy/free.xjtu.shop.caddy "$work/"
```

生成器按 `起始地址|结束地址|国家|省份|城市|运营商|国家代码` 读取，选取中国陕西省西安市或咸阳市且国家代码为 `CN` 的记录。两城各自都有 IPv4 和 IPv6 结果才会输出。Caddy 的公益站片段和生成文件需放在同一个目录。

## 发布与验收

将候选文件放入临时 Caddy 配置树，在包含当前全局可信代理配置的完整候选配置上运行 `caddy validate --config <候选 Caddyfile>`。授权发布时保留当前站点片段和已有匹配表的副本，将生成文件和新站点片段安装到 `/etc/caddy/`，执行 `sudo caddy validate --config /etc/caddy/Caddyfile`，通过后执行 `sudo systemctl reload caddy`。如需回滚，恢复旧站点片段及其匹配表后再次校验并重载。

- 从西安、咸阳的 IPv4 和 IPv6 公网出口以及其他地区出口检查模型发现与推理别名。区外应返回 HTTP 403、`CHARITY_REGION_RESTRICTED` 和 `Cache-Control: no-store`。
- 从区外检查主页、文档、静态资源、公益概览、Key 状态查询和 `/health`，以及管理路径的 HTTP 404。`/healthz` 保留现有路由行为。
- 直连源站的受限路径应按连接来源判定。附带伪造 `CF-Connecting-IP`、`X-Real-IP` 或 `X-Forwarded-For` 的区外直连请求应继续被拒绝。

## 公益 GitHub 登录

将 `charity-github-callback.caddy` 安装到 `/etc/caddy/`，在 Caddyfile 中提前导入该文件。在 `github_oauth_redirect_url` 对应主站的站点块内加入 `import charity_github_callback <主站域名>`，与站点的 `route` 并列。格式合法的公益 GitHub 回调仍由主站转发到应用，Caddy 跳过这类请求的访问日志。应用核验一次性 `state`。校验完整配置后再重载。

从西安、咸阳以外访问公益站，检查 GitHub 登录入口会跳转、匿名领取返回 401、未带票据的回调返回首页，以及模型请求仍返回 `CHARITY_REGION_RESTRICTED`。完成真实 GitHub 授权后，应自动回到公益站并能领取专属 Key。
