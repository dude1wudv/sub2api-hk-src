# 渠道质量产物同步

仅获取已有历史和卡片信号，不触发测试。六个分组分别同步糖果、指纹和鹈鹕测试，路由、计费和缓存逻辑保持原样。鹈鹕的 `completed` 仅代表生成完成。

| 本站 ID | 检测组 ID | 检测分组名称 |
| ---: | ---: | --- |
| 72 | 62 | Pro稳定 |
| 237 | 142 | Pro企业 |
| 208 | 151 | ProMax企业 |
| 252 | 219 | UltraFast企业 |
| 238 | 205 | UltraFast稳定 |
| 253 | 216 | 不降智特惠 |

模型白名单保留 `gpt-6-astra`、`gpt-6.1-sol`、`gpt-6.2-astra`、`gpt-6.2-sol`、`gpt-6.3-astra`，按模型原名入库，每个模型最多展示最近 10 条鹈鹕记录。252 已从 171 切换到 219。迁移 348 保留的历史来源 `170` 及其原始检测时间仍参与裁剪，脚本不再抓取该组。

## 卡片与历史

每轮复用现有授权 GET 一次 `/api/v1/channel-monitor-v2/quality/svip-cards`，随后按组 GET 原 history。401 时刷新并重试一次。按检测组和五模型白名单提取数据，仅在每组首批鹈鹕（最多 10 条）的 `/external-quality/import` 请求中添加与 payload 平级的 signals。没有已完成历史时跳过该组导入。卡片请求出错时继续同步历史，摘要记录接口、错误类型及 HTTP 状态，进程返回非零。

signals 按模型名索引，三类记录按 Unix 秒 t 降序排列。

- candy 取最近 100 条，state 为 correct、incorrect、failed。
- fingerprints 取最近 100 条，state 为 match、different、running、partial、failed，可带短模型名 prediction 和 0–100 的数值 score。
- pics 取最近 10 张，仅含 t 和静态 SVG 的 src，前缀为 `data:image/svg+xml;base64,`，含前缀和编码每张最多 192 KiB。信号剔除 id、motion、bank。按完整 UTF-8 JSON 的 4 MiB 限额裁图，优先各模型最新 3 张。

GET `/external-quality` 保留 events。指定 model 时顶层 signals 只返回该模型，未指定时返回各模型的 candy 和 fingerprints，省略 pics。

## 服务器安装

先部署支持 signals、六组绑定及迁移 `392_external_quality_signals.sql` 的后端，确认六组绑定通过校验且迁移已应用，再从同一精确提交更新同步脚本。仓库脚本为 0644，由服务通过 `/usr/bin/python3` 读取，安装时设置 root 所有、0700。已有安装保留凭据、状态和现有 systemd 单元；备份旧脚本后在同一目录暂存新版，以 `0700` 权限原子替换，随后手动运行一次服务并检查状态。首次安装：

```sh
install -d -m 700 /opt/sub2api-external-quality
install -m 700 sync.py /opt/sub2api-external-quality/sync.py
install -m 644 sub2api-external-quality.service sub2api-external-quality.timer /etc/systemd/system/
systemctl daemon-reload
```

将已授权 mdkj 会话的 `refresh_token` 通过 SSH 标准输入直接写到服务器 `/opt/sub2api-external-quality/mdkj.refresh`（0600），不要写入本地文件、命令参数、聊天或 Git。若源站要求验证码，由账号持有人在浏览器完成。同步程序自动轮换刷新令牌；撤销登录或源站拒绝刷新时需要重新授权，不尝试绕过验证码。

```sh
systemctl start sub2api-external-quality.service
systemctl enable --now sub2api-external-quality.timer
systemctl list-timers sub2api-external-quality.timer
cat /opt/sub2api-external-quality/status.json
```

定时器在上次执行结束后五分钟运行；单进程不重叠，超时180秒、内存上限96MiB。只允许固定 HTTPS 源站，拒绝重定向，JSON响应上限8MiB。

若本站 208、252、238、253的检测历史接口返回 HTTP 404，其他绑定继续同步；`status.json` 和日志按本站组 ID 记录 HTTP 404，同时保留本轮成功项，进程返回非零。旧组、刷新凭据接口、本地导入接口的错误及检测历史接口的其他未恢复错误仍保持原有失败行为。

本站导入鉴权优先从服务器 `/opt/sub2api-external-quality/admin.key` 读取管理 Key 明文。独立管理 Key 的数据库记录仅有摘要，无法通过查库取回明文；在管理页创建或轮换后，须将明文经 SSH 标准输入直接写入该文件（root 所有、0600），不要写入本地文件、命令参数、聊天或 Git。当前受限权限目录未登记该导入路由，独立 Key 需具备现有 `full_access` 权限；受限 Key 会返回 403。Key 只由此脚本发往 localhost 导入端点。轮换或撤销后须同步更新文件。

仅在 `admin.key` 不存在时兼容从本地数据库读取旧版 `settings.admin_api_key`；空文件不会回退。两者均未配置时，状态文件和日志明确记录 `AdminIntegrationKeyMissing`，不再只是 `ValueError`。刷新检测服务令牌不能修复本站导入 Key 缺失。日志和状态文件只包含分组、数量、原始检测时间及错误类型，不包含密钥、令牌或 HTML；服务文件不携带凭据。

## 清理与展示

后端每次导入即去重、裁剪，每组每模型仅留最新10条。现有V2 Aggregator启动及每8小时再次裁剪；生产不得禁用该 Aggregator。列表查询不加载HTML，用户展开产物才取单条，前端刷新时释放已过期产物缓存。数据库保留的是最近结果；同步故障时不清空最后结果，超过两小时明确标为待更新，按原始检测时间判断。

V1 主动监控和 V2 统计卡片共用质量报告接口，保留当前监控模式。卡片上的站内可用率、延迟和缓存指标与质量报告独立。

产物在独立的opaque-origin iframe中运行内联动画和交互，仅启用 `sandbox="allow-scripts"`，不允许same-origin、顶层导航、弹窗、表单或下载。预览文档CSP限制外部资源、网络连接与嵌套框架，宿主CSP保持原样；暂停销毁预览框，重播重新创建。前台不输出内部来源、远端事件ID与账号信息；来源映射保留在服务端。DeepSeek仅移出外部质量结果，不改变手动缓存测试配置。

## 验证与停止

`python3 -m unittest discover -s deploy/external-quality -p 'test_*.py'` 使用隔离mock，不访问真实站点。

验收须检查两次真实同步（含一次定时器触发）、六组导入汇总及原始检测时间、轮换凭据写入、用户分组权限和产物按需加载。页面和用户接口只展示本站分组和检测结果。

暂停抓取使用 `systemctl disable --now sub2api-external-quality.timer`，不会删除最后产物或共享数据库。旧应用镜像不等于数据库回滚；迁移 392 新增信号表并扩展分组约束，兼容旧绑定。回退时一并恢复备份的同步脚本，保留数据库历史。
