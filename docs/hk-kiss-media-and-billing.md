# HK 音视频输入与结算更新

## HK 0.2.33 更新

本轮在官方 [920c2868d](https://github.com/Wei-Shaw/sub2api/commit/920c2868da79c98f035e1a8868cab4f971726c4c) 上选择性适配 [Kiss f32dc4773](https://github.com/kiss-kedaya/sub2api/commit/f32dc4773d1cf3217e4abb751d1581161817027f)。[视频理解开关和资源限制](hk-video-understanding.md) 独立于已有原生视频权限，新增本地处理默认关闭。保留 HK 的团队结算、渠道定价、零输出规则和逐轮用量归集。

- Codex 支持桌面端重连上下文，按账号能力选择原生压缩，区分端点和模型的 404。DeepSeek 加强工具配对、推理回放和流式转发，Gemini 隔离思考内容。
- 系统设置可配置新增上游 API Key 账号的池模式、重试、倍率和模型同步。余额快照默认关闭。Anthropic 账号可独立选择计数限流时的处理方式。
- 账号定时测试可设置思考强度及输出上限，留空保留现有行为。用量页默认滚动 24 小时。已验证邮箱的 OAuth 用户可通过验证码设置密码，管理员可以发送一次性重置邮件。
- 新增迁移 254 放开 8K 图片记录，391 为定时测试计划追加两列。应用回退保留迁移和账单，旧应用忽略新增列。开启 8K 前应确认消费端支持对应规格。

## HK 0.2.32 基线


本次在 HK `1035d5d` 上选择性适配 [Kiss 87ed615](https://github.com/kiss-kedaya/sub2api/commit/87ed6155681b542058a991073761b4f0f82da855)。参考 #1077、#1239、#1317、#1320、#1323、#1326、#1346、#1354、#1374、#1376、#1382、#1390、#1391 及上游结算和监控实现。HK 保留原有授权组、会话续接、模型定价和数据库迁移。

## 音频和视频

支持音频输入的模型可通过 `POST /v1/chat/completions` 发送以下用户消息。`data` 使用实际音频的 Base64 内容，示例中的占位符需要替换。

```json
{"role":"user","content":[{"type":"text","text":"请转写这段录音"},{"type":"input_audio","input_audio":{"data":"<BASE64>","format":"wav"}}]}
```

转换到 Responses 时，音频会成为 `input_audio` 和 `audio_url` 数据 URI。`video_url` 可使用字符串或带 `url` 的对象。网关保留上游支持的媒体格式，实际解码能力由模型和账号决定。需要原生 Responses 的文件引用及远程音频会避开有损的 Chat 转换。

### 临时 MP4

1. 在支持视频桥接的授权组中，向 `POST /v1/files` 或 `POST /files` 提交 multipart 表单，字段为 `purpose=user_data` 和 `file`。文件须包含视频轨且媒体数据自包含。单文件上限为 32 MiB，临时存储位于当前实例内存，保留 15 分钟。多实例部署需要将后续请求送到同一实例。
2. 用同一用户和密钥向 `POST /v1/responses` 发送以下非流式请求，将 `<FILE_ID>` 替换为上一步返回的 `id`，按授权组选择支持的视频模型。

```json
{"model":"gpt-6.3-astra","stream":false,"tools":[{"type":"video_read","execution":"server"}],"input":[{"role":"user","content":[{"type":"input_text","text":"概括画面变化"},{"type":"input_video_reference","execution":"server","file_id":"<FILE_ID>"}]}]}
```

3. 处理完毕后用 `DELETE /v1/files/<FILE_ID>` 释放占用。系统按用户和密钥校验归属。

沿用 `gateway.codex_video_read_bridge_enabled` 的默认关闭配置。直连 OAuth 账号遵循已有账号、渠道和全局设置，OpenAI API Key 账号需显式启用 `extra.codex_video_read_bridge`。DeepSeek 文档沿用原入口。此实现仅提供 MP4 暂存和已有的视频桥接，不提供通用云盘或跨节点 Redis 文件存储。

## 账务和指标

- 上游明确报告输出为零，终态确认没有产物，并通过既有计费排除项检查后，用户费用可减免。用量和账号统计成本保留，记录 `upstream_zero_output`。字段缺失、估算、断连、已有首字、缓存创建、WS、拒答、媒体和独立工具费用沿用原有规则。已有历史账单保持原样。
- 余额合并结算复用现有队列、事务及迁移。`billing.balance_merge_settlement_enabled` 的默认值仍为 `false`。启用前应核对积压、团队与个人扣款、缓存失效、重复结算及 worker 重启恢复。回退前核对未完成结算，保留队列和历史账单。
- 用量统计按完整筛选条件和用户或密钥合并并发查询，进程内结果最多缓存 30 秒。监控评分同时考虑首字延迟 P50 和 P95。相同站点和明确钱包身份的上游余额只计一次，仍保留账号明细。
