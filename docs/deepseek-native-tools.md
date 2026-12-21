# DeepSeek 网页搜索与抓取

固定分组和智能选组 API Key 都可以调用已授权的工具。推荐直接按动作请求，无需从 `/v1/models` 查找工具。

```bash
curl https://patrickapi.microedulab.com/v1/tools/search \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"query":"DeepSeek API 文档","count":1,"need_content":true}'

curl https://patrickapi.microedulab.com/v1/tools/fetch \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/"}'
```

原生接口以路径决定动作。即使请求带有 `model`，转发时也会移除该字段。网页由上游抓取。

## 旧客户端兼容

`POST /v1/chat/completions` 和 `POST /v1/responses` 均接受两个历史别名。下表中两种请求体也可以分别改用显式的 `query` 和 `url`。

| 接口 | 示例请求体 | 上游接口 |
| --- | --- | --- |
| Chat Completions | `{"model":"deepseek-search","messages":[{"role":"user","content":"DeepSeek API 文档"}]}` | `/v1/tools/search` |
| Responses | `{"model":"deepseek-fetch","input":"请读取 https://example.com/ 。"}` | `/v1/tools/fetch` |

显式字段优先，提供了无效值时返回校验错误。字段缺失时只读取最后一条用户输入。Search 使用其文本，Fetch 要求其中恰有一个 HTTP(S) 链接，缺失或多条均返回 400。网关移除聊天封装字段，保留工具选项。两种入口都返回原生工具 JSON，客户端应直接读取搜索结果或抓取正文，传入 `stream` 也不会生成聊天事件流。

## 授权与调度

在上游 API Key 账号的 `extra` 中按需合并以下字段，示例分组为 123。

```json
{
  "deepseek_tools_group_ids": [123],
  "deepseek_web_preferred_group_ids": [123]
}
```

- `deepseek_tools_group_ids` 授予对应分组的 Search、Fetch 权限。账号需属于该组、可调度且平台为 `openai` 或 `deepseek`。聊天模型列表无需包含工具别名。智能选组仅在密钥可访问的分组中按工具能力选组。
- `deepseek_web_preferred_group_ids` 可选，仅对该组已经符合条件的网页工具账号生效。存在首选时从首选集合调度，否则使用原候选集合。该字段不授予权限，不改变聊天的优先级、绑定账号或文件等其他能力。
- 变更时保留其他字段，按现有流程发布 `account_changed`，核对数据库与调度快照。回退时仅撤回本次配置，保留并发管理操作和历史账单。

## 结算与验收

两种入口共用鉴权、余额、配额、并发、审计和结算流程。一次入站请求最多转发一次，客户端重发会产生新的请求。可用响应头 `X-DeepSeek-Operation-ID` 关联操作与用量。用量保留原始入站路径，工具标签为 `deepseek-search` 或 `deepseek-fetch`。网页工具按工具价卡以 1× 结算，Flash 和 Pro 文本沿用聊天折扣。计量未确认时保留 `awaiting_meter` 操作，等待核对。

发布后分别检查原生和旧入口的响应、选中分组和账号、用量条数与金额。校验错误应在转发前返回。应用回退按 HK 发布流程恢复上一版镜像，保留数据库、Redis 和历史操作记录。
