# HK 视频理解

适配可达鸭 f32dc4773 的 #1392、#1394、#1403。范围是 OpenAI HTTP Responses 的视频理解。沿用 HK 的 /v1/files、/v1/responses、鉴权、智能路由、账号池、审核和用量入账。视频生成、异步任务和 Grok 视频计费保持原有路径。

## 启用与回退

默认关闭新增功能。下面的本地模式在网关上读取原始 MP4，只向选定的模型发送抽帧、文本和可选音轨。需先确认模型服务允许接收这些内容。

~~~yaml
gateway:
  video_bridge_enabled: true
  video_bridge_mode: local_ffmpeg
  video_bridge_ffmpeg_path: /usr/bin/ffmpeg
  video_bridge_ffprobe_path: /usr/bin/ffprobe
  video_bridge_temp_dir: /tmp/sub2api-vbridge
  video_bridge_max_concurrency: 2
  video_bridge_disable_audio: false
  video_bridge_drop_audio_on_unsupported: true
~~~

环境变量按 GATEWAY_VIDEO_BRIDGE_ENABLED 等名称映射。设置 video_bridge_enabled=false 并按现有方式重新加载配置即可关闭新增处理。已有 codex_video_read_bridge_enabled 及渠道、账号授权继续控制原生文件上送。若要停用全部视频理解，需同时核对原有授权和显式账号覆盖。

| video_bridge_mode | 服务端请求的处理方式 |
| --- | --- |
| auto（默认） | 已有授权并有兼容候选时优先走 HK 原生上游。其他本地许可的请求在 180 秒内单次抽取，超过 180 秒按模型指定区间读取。流式请求走本地。 |
| local、local_ffmpeg | 单次抽帧及可选音轨。 |
| agentic_ffmpeg | 由模型选择时间段，最多四次工具调用、五轮推理。 |
| upstream、upstream_relay、oauth_mcp | 复用已获许可的原生路径。后两项分别限定 API Key 中继和直接 OAuth MCP。 |
| off、disabled | 关闭新增处理，保留 HK 原始策略。 |

开启新增处理后，execution=client 的视频工具和结果通过函数调用双向转换，支持 JSON 与 SSE。客户端持有视频，传入 video_id 和内联媒体，网关不代为下载远程音视频。客户端模式无需上传文件。禁音开关和自动降级只作用于桥接产生的音轨。原生上送会发送原始文件，若要求音轨不得离开网关，应同时限制为本地处理、关闭原生上送授权并启用禁音。

## 服务端请求

使用同一个用户和 API Key 向 POST /v1/files 上传单个 MP4，multipart 字段为 purpose=user_data 和 file。将返回的 id 填入下方 file_id。多实例保持请求落在同一实例。完成后可通过 DELETE /v1/files/{file_id} 提前释放文件。

~~~json
{
  "model": "<已获授权的多模态模型>",
  "stream": false,
  "tools": [{"type": "video_read", "execution": "server"}],
  "input": [{"role": "user", "content": [
    {"type": "input_text", "text": "按时间顺序说明画面变化，并标注听到的声音。"},
    {"type": "input_video_reference", "execution": "server", "file_id": "<上传返回的 id>"}
  ]}]
}
~~~

服务端限定单个引用和单个视频工具，保留 HK 对上轮引用、压缩、后台请求的限制。原生上游使用非流式请求。上传暂存沿用内存 Store，单文件 32 MiB、总额 128 MiB、每个所有者 64 MiB 和 64 个文件、默认有效期 15 分钟。原始文件不写入 Redis。本地解码会在专用工作目录写入短期副本，建议使用有容量限制的临时卷，权限仅授予应用用户。中断后由清扫任务回收过期孤立目录。

## 解码与计费

- 运行环境需提供支持 -fps_mode、JPEG 与 libmp3lame 的 FFmpeg 和 ffprobe。默认子进程并发 2，排队 5 秒，探测 3 秒，单次抽取 20 秒。只允许本地文件协议和 MP4 容器，禁用外部数据引用，限制媒体时长为 600 秒。支持可用的 nice、prlimit 和 bubblewrap，若已检测到 bubblewrap 但探测失败则停止本地处理。默认镜像的隔离依赖容器本身。建议另设容器内存、CPU 和临时卷上限。
- 分段每次最多 12 帧、音轨最多 4 MiB，累计媒体 16 MiB，重放请求 24 MiB。单次展开上限 20 MiB。抽帧发送前沿用 HK 的帧审核。明确拒绝音频时，在该轮尚未输出且满足重试条件时仅去掉桥接音轨，最多重试一次。格式、长度和审核错误按原错误返回。
- 按 Responses 的输入与输出 token 结算，多轮保留 TurnUsages 和各轮的服务层级。以实际 usage 为准，已完成轮次在中断时保留。预占估算可用每帧 255 token 加每秒音频 32 token 的参考值。分段中断缺少用量时保留估算来源。该参考值仅用于估算，不叠加已上报的实际用量，不走视频生成的按秒计价。

## 验收

在隔离环境依次验证关闭开关、跨密钥引用拒绝、短片有声和禁音、长片分段、客户端工具往返、明确拒绝音频时仅一次重试，以及已有上游两类凭证的路由。逐轮比对请求 ID、usage、预占释放与账单，确认用户、账号、路由和请求归属一致。还应检查超时、取消及临时目录回收。生产开关和真实上游验收需另行授权。
