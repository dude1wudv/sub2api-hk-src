# 额度与计费回放

在仓库根目录执行 `cd backend`。使用 `go.mod` 声明的 Go 版本和本机已有的模块缓存。

```powershell
go run -buildvcs=false -mod=readonly ./cmd/quota-replay
go run -buildvcs=false -mod=readonly ./cmd/quota-replay --list
go run -buildvcs=false -mod=readonly ./cmd/quota-replay --case charity-shared-exact
go run -buildvcs=false -mod=readonly ./cmd/quota-replay --case grok-event-no-overlap --format json
```

默认运行全部场景，输出每项检查的实际值。`--format json` 将单个 JSON 对象写到标准输出，包含整体 `passed`、场景与每项检查的 `expected`、`actual` 和 `passed`。检查不符、参数错误或运行失败时退出码为非零，诊断信息写到标准错误。`--list` 也支持 JSON。

回放使用固定时钟、合成请求和内存仓储夹具，直接调用公益准入、公益站总览、Grok 拒答识别及 `RecordUsage`。计费结果在写入仓储前由夹具捕获。回放子进程关闭 Go 模块下载。需要让外层 `go run` 也只用本机缓存时，请用 `PATH` 上已安装的 Go 版本，并设置 `$env:GOTOOLCHAIN = 'local'`、`$env:GOPROXY = 'off'` 和 `$env:GONOPROXY = 'none'`。

| 场景 | 检查内容 |
| --- | --- |
| `charity-shared-below`、`charity-shared-exact`、`charity-shared-above` | 全站总额包含独立组用量。共享余额在 $200 及以上归零，独立组继续凭自身限额准入。共享组的 429 提示重置时间和可用替代组。 |
| `charity-independent-cap` | 独立组到 $150 时返回分组限额 429，此时共享组仍有余额。 |
| `charity-midnight-reset` | 上海时间午夜前一秒与午夜整点的总览、余额和准入结果。 |
| `charity-account-cap` | 同一账号的两个 Key 跨分组、跨 IP 共用 $5 日额度，另一账号仍可用。 |
| `grok-http-default`、`grok-event-no-overlap` | 显式 HTTP 拒答与失败流事件都从余额收 $0.10。带 token 的失败事件只形成一次固定费用，订阅费和计费 token 均为零。 |
| `grok-price-zero`、`grok-price-custom` | 显式零价关闭收费和用量记录，$0.25 定价按原值从余额扣费。 |
| `grok-generic-forbidden`、`grok-success-quote` | 普通 403 不触发拒答费用。成功输出引用拒答文字时，仍走常规订阅 token 计费。 |
