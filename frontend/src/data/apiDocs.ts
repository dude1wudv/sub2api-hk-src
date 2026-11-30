// Adapted from kiss-kedaya/sub2api frontend/src/data/apiDocs.ts at
// 071d6e862751e4ed289b51da406f1b691656edc4 (LGPL-3.0). Modified for the HK gateway.
import type { DocsField, DocsLanguage, DocsPage } from '@/components/docs/types'

function requestExamples(origin: string, path: string, payload: Record<string, unknown>, anthropic = false): Partial<Record<DocsLanguage, string>> {
  const body = JSON.stringify(payload, null, 2)
  const headers = anthropic
    ? '-H "x-api-key: $API_KEY" \\\n  -H "anthropic-version: 2023-06-01"'
    : '-H "Authorization: Bearer $API_KEY"'
  return {
    curl: `curl ${origin}${path} \\\n  ${headers} \\\n  -H "Content-Type: application/json" \\\n  -d '${body}'`,
    python: `import os\nimport requests\n\nresponse = requests.post(\n    "${origin}${path}",\n    headers={${anthropic ? '"x-api-key": os.environ["API_KEY"], "anthropic-version": "2023-06-01"' : '"Authorization": "Bearer " + os.environ["API_KEY"]'}},\n    json=${JSON.stringify(payload, null, 4).replace(/\btrue\b/g, 'True').replace(/\bfalse\b/g, 'False').replace(/\bnull\b/g, 'None')},\n    timeout=3600,\n)\nresponse.raise_for_status()\nprint(response.json())`,
    node: `const response = await fetch("${origin}${path}", {\n  method: "POST",\n  headers: {\n    ${anthropic ? '"x-api-key": process.env.API_KEY,\n    "anthropic-version": "2023-06-01",' : 'Authorization: \x60Bearer \x24{process.env.API_KEY}\x60,'}\n    "Content-Type": "application/json",\n  },\n  body: JSON.stringify(${body}),\n});\nif (!response.ok) throw new Error(\x60HTTP \x24{response.status}\x60);\nconsole.log(await response.json());`,
  }
}

function getExamples(origin: string, path: string): Partial<Record<DocsLanguage, string>> {
  return {
    curl: `curl ${origin}${path} \\\n  -H "Authorization: Bearer $API_KEY"`,
    python: `import os\nimport requests\n\nresponse = requests.get(\n    "${origin}${path}",\n    headers={"Authorization": "Bearer " + os.environ["API_KEY"]},\n    timeout=30,\n)\nresponse.raise_for_status()\nprint(response.json())`,
    node: `const response = await fetch("${origin}${path}", {\n  headers: { Authorization: \x60Bearer \x24{process.env.API_KEY}\x60 },\n});\nif (!response.ok) throw new Error(\x60HTTP \x24{response.status}\x60);\nconsole.log(await response.json());`,
  }
}

function sessionCreateExamples(origin: string, path: string, payload: Record<string, unknown>): Partial<Record<DocsLanguage, string>> {
  const body = JSON.stringify(payload, null, 2)
  return {
    curl: `curl -X POST ${origin}${path} \\\n  -H "Authorization: Bearer $ACCESS_TOKEN" \\\n  -H "Idempotency-Key: $(uuidgen)" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(payload)}'`,
    python: `import os\nimport uuid\nimport requests\n\nresponse = requests.post(\n    "${origin}${path}",\n    headers={\n        "Authorization": "Bearer " + os.environ["ACCESS_TOKEN"],\n        "Idempotency-Key": str(uuid.uuid4()),\n    },\n    json=${JSON.stringify(payload, null, 4).replace(/\btrue\b/g, 'True').replace(/\bfalse\b/g, 'False').replace(/\bnull\b/g, 'None')},\n    timeout=30,\n)\nresponse.raise_for_status()\nprint(response.json())`,
    node: `import { randomUUID } from "node:crypto";\n\nconst response = await fetch("${origin}${path}", {\n  method: "POST",\n  headers: {\n    Authorization: \x60Bearer \x24{process.env.ACCESS_TOKEN}\x60,\n    "Idempotency-Key": randomUUID(),\n    "Content-Type": "application/json",\n  },\n  body: JSON.stringify(${body}),\n});\nif (!response.ok) throw new Error(\x60HTTP \x24{response.status}\x60);\nconsole.log(await response.json());`,
  }
}

function multipartToolExamples(origin: string, path: string, fileName: string, mimeType: string, fields: Record<string, string> = {}): Partial<Record<DocsLanguage, string>> {
  return {
    curl: `curl --fail-with-body --no-buffer ${origin}${path} \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -F "file=@${fileName};type=${mimeType}"${Object.entries(fields).map(([name, value]) => ` \\\n  -F "${name}=${value}"`).join('')}`,
    python: `import os\nimport requests\n\nwith open("${fileName}", "rb") as file:\n    response = requests.post(\n        "${origin}${path}",\n        headers={"Authorization": "Bearer " + os.environ["API_KEY"]},\n        files={"file": ("${fileName}", file, "${mimeType}")},${Object.keys(fields).length ? `\n        data=${JSON.stringify(fields)},` : ''}\n        timeout=600,\n    )\nresponse.raise_for_status()\nresult = response.json()\nif result.get("error"):\n    raise RuntimeError(result["error"])\nprint(result)`,
    node: `import { readFile } from "node:fs/promises";\n\nconst form = new FormData();\nform.append("file", new Blob([await readFile("${fileName}")], { type: "${mimeType}" }), "${fileName}");${Object.entries(fields).map(([name, value]) => `\nform.append(${JSON.stringify(name)}, ${JSON.stringify(value)});`).join('')}\nconst response = await fetch("${origin}${path}", {\n  method: "POST",\n  headers: { Authorization: \x60Bearer \x24{process.env.API_KEY}\x60 },\n  body: form,\n});\nif (!response.ok) throw new Error(\x60HTTP \x24{response.status}\x60);\nconst result = await response.json();\nif (result.error) throw new Error(JSON.stringify(result.error));\nconsole.log(result);`,
  }
}

interface ApiDocsOptions {
  consoleBase?: string
  modelsHref?: string
  usageHref?: string
}

export function getApiDocs(locale: string, apiRoot: string, options: ApiDocsOptions = {}): DocsPage[] {
  const zh = locale.toLowerCase().startsWith('zh')
  const l = (cn: string, en: string) => zh ? cn : en
  const origin = apiRoot.replace(/\/+$/, '')
  const consoleBase = options.consoleBase?.replace(/\/+$/, '') ?? `${origin}/api/v1`
  const textRequest = { model: 'YOUR_MODEL_ID', messages: [{ role: 'user', content: 'Hello!' }] }
  const responseRequest = { model: 'YOUR_MODEL_ID', input: 'Hello!' }
  const messageRequest = { ...textRequest, max_tokens: 1024 }
  const imageGenerateRequest = { model: 'YOUR_IMAGE_MODEL', prompt: 'A red panda astronaut floating above a city at sunset', size: '1024x1024', n: 1 }
  const imageGifRequest = { model: 'gpt-image-2.6-sunburst', prompt: 'A small red fox running through a meadow, flat colors, seamless loop', size: '864x864', quality: 'high', output_format: 'gif', frame_count: 8, frame_duration_ms: 200 }
  const grokImageEditRequest = { model: 'grok-imagine-edit', prompt: 'Make it snow', image: { url: 'YOUR_PUBLIC_IMAGE_URL' }, size: '1024x1024' }
  const videoCreateRequest = { model: 'grok-imagine-video', prompt: 'A slow drone shot over a misty lake at dawn', duration: 8, resolution: '720p' }
  const seedanceRequest = { model: 'YOUR_SEEDANCE_MODEL', content: [{ type: 'text', text: 'A wave breaking at sunset' }], duration: 5, resolution: '720p' }
  const nanoGenerateRequest = { contents: [{ role: 'user', parts: [{ text: 'A watercolor fox in a forest' }] }], generationConfig: { responseModalities: ['TEXT', 'IMAGE'], imageConfig: { aspectRatio: '1:1', imageSize: '2K' } } }
  const nanoEditRequest = { contents: [{ role: 'user', parts: [{ text: 'Turn this photo into a watercolor painting' }, { inlineData: { mimeType: 'image/png', data: 'BASE64_SOURCE_IMAGE' } }] }], generationConfig: { responseModalities: ['TEXT', 'IMAGE'] } }
  const commonModel: DocsField = { name: 'model', type: 'string', required: true, description: l('从该密钥的模型列表复制完整模型 ID。', 'Copy the complete model ID from your key’s model list.') }
  const streamField: DocsField = { name: 'stream', type: 'boolean', description: l('设为 true 接收 SSE 事件。客户端必须同时处理正常结束与错误终态。', 'Set to true for SSE events. Handle both successful completion and terminal errors.') }
  const deepseekToolAccess = l('使用固定绑定到 OpenAI 或 DeepSeek 分组的密钥。分组还须有启用对应工具的 DeepSeek 上游账号。', 'Use a key bound to a single OpenAI or DeepSeek group. The group needs a DeepSeek upstream account with the tool enabled.')
  const ttsRequest = { text: 'Hello, world!', voice_id: 'stella', format: 'wav', filter_markdown: true }
  return [
    {
      id: 'quick-start', category: 'start', stepped: true, title: l('首次调用 API', 'Your first API request'),
      description: l('使用本站创建的 API 密钥，选择可用模型，沿用熟悉的 SDK 或直接发送 HTTP 请求。', 'Use an API key created on this site, select an available model, and connect with your existing SDK or HTTP client.'),
      sections: [
        { id: 'connection', title: l('连接配置', 'Connection settings'), paragraphs: [l('示例使用本站配置的网关地址。OpenAI SDK 的 base_url 通常以 /v1 结尾；直接请求时使用完整端点，避免重复添加 /v1。', 'The examples use this site’s configured gateway base URL. OpenAI SDK base_url normally ends in /v1; direct HTTP calls use a complete endpoint. Do not append /v1 twice.')], note: l('请使用在本站创建的密钥。模型厂商的账户密码或其他站点的密钥不能代替本站 API 密钥。', 'Use a key created on this site. A model provider account password or a key from another site is not a substitute.'), fields: [
          { name: 'base_url', type: 'URL', description: `${origin}/v1` },
          { name: 'api_key', type: 'secret', description: l('登录控制台 → API 密钥，创建并复制密钥；不要放进公开网页或 Git 仓库。', 'Console → API keys: create and copy a key. Keep it out of public webpages and Git repositories.') }, commonModel,
        ] },
        { id: 'before-you-start', title: l('开始之前', 'Before you start'), paragraphs: [l('确认密钥已启用、余额或订阅可用，并绑定了支持目标模型的分组。先请求 GET /v1/models 核对精确模型 ID。', 'Confirm that your key is enabled, has available balance or subscription access, and is assigned to a group supporting your model. Check the exact model ID with GET /v1/models first.')], examples: { shell: `export API_KEY="YOUR_API_KEY"\ncurl ${origin}/v1/models -H "Authorization: Bearer $API_KEY"` } },
        { id: 'first-request', title: l('发送第一条消息', 'Send a message'), endpoint: { method: 'POST', path: '/v1/chat/completions', auth: 'apiKey' }, examples: requestExamples(origin, '/v1/chat/completions', textRequest) },
        { id: 'read-response', title: l('读取响应', 'Read the response'), paragraphs: [l('Chat Completions 的文本通常位于 choices[0].message.content。读取 usage 获取上游报告的用量；本站最终扣费以使用记录中的账单为准。', 'Chat Completions text normally appears in choices[0].message.content. usage contains provider-reported consumption; your finalized charge is shown in this site’s usage records.')], examples: { json: JSON.stringify({ id: 'chatcmpl_example', object: 'chat.completion', choices: [{ index: 0, message: { role: 'assistant', content: 'Hello!' }, finish_reason: 'stop' }], usage: { prompt_tokens: 10, completion_tokens: 5, total_tokens: 15 } }, null, 2) } },
        { id: 'media-generation', title: l('图像与视频生成', 'Image and video generation'), paragraphs: [l('图像生成、Nano Banana 与视频生成使用与聊天不同的入口，并且是否可用取决于密钥绑定的分组平台。按任务继续阅读：图像生成（OpenAI/Grok）、Nano Banana（Gemini 图像模型）与视频生成（Grok 与 Seedance 异步任务）。', 'Image generation, Nano Banana, and video generation use endpoints separate from chat, and availability depends on the platform of the group bound to your key. Continue by task: image generation (OpenAI/Grok), Nano Banana (Gemini image models), and video generation (asynchronous Grok and Seedance jobs).')], links: [
          { label: l('图像生成', 'Image generation'), page: 'image-generation' },
          { label: l('Nano Banana 图像模型', 'Nano Banana image models'), page: 'nano-banana' },
          { label: l('视频生成', 'Video generation'), page: 'video-generation' },
          { label: l('接入 SDK 和客户端', 'Connect an SDK or client'), page: 'integrations' },
        ] },
      ],
    },
    {
      id: 'authentication', category: 'start', title: l('密钥与鉴权', 'Keys and authentication'), description: l('同一个本站密钥用于模型接口及可用的独立工具接口。', 'A site API key authenticates model endpoints and available independent tool endpoints.'),
      quickActions: [
        { kind: 'manageKeys', variant: 'primary', label: l('打开 API 密钥', 'Open API keys'), unauthenticatedLabel: l('登录后管理密钥', 'Sign in to manage keys') },
        { kind: 'doc', variant: 'secondary', page: 'key-self-service', label: l('用密钥查询自身信息', 'Key self-service API') },
        { kind: 'doc', variant: 'ghost', page: 'manage-keys', label: l('管理 API 密钥（控制台接口）', 'Console management API') },
      ],
      sections: [
        { id: 'bearer', title: 'Authorization: Bearer', paragraphs: [l('OpenAI 兼容协议、模型列表与独立 Search/Fetch/ASR/TTS/OCR 接口使用 Bearer 密钥。密钥继承所属用户、绑定分组、额度与访问限制。', 'Use Bearer authentication for OpenAI-compatible endpoints, model listing, and independent Search/Fetch/ASR/TTS/OCR. Your key is subject to its user, assigned groups, quotas, and access restrictions.')], examples: { shell: `curl ${origin}/v1/models \\\n  -H "Authorization: Bearer $API_KEY"` } },
        { id: 'anthropic-auth', title: l('Anthropic 原生鉴权', 'Anthropic authentication'), paragraphs: [l('/v1/messages 支持 x-api-key，搭配 anthropic-version: 2023-06-01。模型与分组还必须允许该协议入口。', '/v1/messages accepts x-api-key with anthropic-version: 2023-06-01. Your model and group must also allow this protocol endpoint.')], examples: { shell: `curl ${origin}/v1/messages \\\n  -H "x-api-key: $API_KEY" \\\n  -H "anthropic-version: 2023-06-01" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(messageRequest)}'` } },
        { id: 'safe-config', title: l('配置建议', 'Configuration notes'), paragraphs: [l('将密钥保存在客户端的私有环境变量或安全配置中。401 通常表示密钥无效；403 需结合错误正文判断分组权限、余额或业务限制。不要把所有错误都当成密钥失效。', 'Store your key in a private environment variable or secure client configuration. 401 generally indicates invalid authentication. For 403, inspect the error body for group permissions, balance, or policy restrictions; not every error means your key is invalid.')], links: [
          { label: l('用密钥查询自身信息（状态、额度、倍率与用量）', 'Key self-service API (status, limits, rates & usage)'), page: 'key-self-service' },
          { label: l('管理 API 密钥（控制台创建、修改与轮换接口）', 'Manage API keys (console create, update & rotate API)'), page: 'manage-keys' },
        ] },
      ],
    },
    {
      id: 'models', category: 'start', title: l('模型与价格', 'Models and pricing'), description: l('查询当前密钥可见的模型 ID，查看请求费用和分组倍率。', 'List model IDs visible to your key and check request charges and group rates.'), sections: [
        { id: 'list-models', title: 'GET /v1/models', endpoint: { method: 'GET', path: '/v1/models', auth: 'apiKey' }, examples: { curl: `curl ${origin}/v1/models -H "Authorization: Bearer $API_KEY"`, json: JSON.stringify({ object: 'list', data: [{ id: 'YOUR_MODEL_ID', object: 'model' }] }, null, 2) }, paragraphs: [l('响应 data[].id 是请求 model 字段所需的完整标识。绑定分组与上游可用性会影响实际可调用范围。', 'Use the complete data[].id value as the model field. Assigned groups and provider availability affect what can actually be called.')] },
        { id: 'pricing', title: l('了解计费', 'Understand billing'), paragraphs: [l('模型价格、缓存价格、工具价格和分组倍率以本站配置为准。用量记录显示请求的最终扣费。', 'Model, cache and tool prices and group rates depend on site configuration. Usage records show the finalized charge for each request.')], links: [
          ...(options.modelsHref ? [{ label: l('模型与定价', 'Models & pricing'), href: options.modelsHref }] : []),
          ...(options.usageHref ? [{ label: l('用量记录', 'Usage records'), href: options.usageHref }] : []),
          { label: l('查询密钥适用倍率', 'Check your key’s billing rate'), page: 'key-self-service', hash: 'key-info-billing' },
        ] },
      ],
    },
    {
      id: 'streaming', category: 'guides', title: l('流式输出与错误', 'Streaming and errors'), description: l('流式内容逐段到达；判断成功必须等待协议的最终结果。', 'Streaming delivers content incrementally. Determine success from the protocol’s final outcome.'), sections: [
        { id: 'enable-streaming', title: l('启用 SSE', 'Enable SSE'), paragraphs: [l('请求中设置 stream: true，并持续按 SSE 帧读取。不要等待整个响应下载完再显示，也不要把每条 data 行当成完整 JSON 响应。', 'Set stream: true and consume SSE frames continuously. Do not wait for the entire response before displaying content, and do not treat every data line as a complete HTTP JSON response.')], examples: { curl: `curl -N ${origin}/v1/chat/completions \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify({ ...textRequest, stream: true })}'` } },
        { id: 'terminal-events', title: l('识别终态', 'Recognize terminal events'), paragraphs: [l('Responses 以 response.completed 表示正常结束，response.failed 或 error 表示失败。Anthropic Messages 以完整 message_stop 表示结束；error 事件本身是错误终态，后续断开不能把它改成成功。Chat Completions 需检查错误帧与正常结束标记。', 'Responses uses response.completed for successful completion and response.failed or error for failure. Anthropic Messages ends with a complete message_stop; an error event is a failure terminal state, even if the connection then closes. For Chat Completions, handle error frames as well as normal completion markers.')] },
        { id: 'stream-errors', title: l('HTTP 200 之后仍可能失败', 'A stream can fail after HTTP 200'), note: l('响应头发送后，HTTP 状态可能已经固定为 200；客户端仍必须检查流内错误码和消息。错误码不应被当成另一条 HTTP 响应状态。', 'After headers are committed, the HTTP status may remain 200. Clients must still inspect in-stream error codes and messages; an error code is not a second HTTP response status.'), examples: { shell: 'event: error\ndata: {"type":"error","error":{"type":"relay_stream_error","message":"stream relay failure: scanner_error: unexpected EOF"}}\n\n' }, paragraphs: [l('unexpected EOF 表示流未完整结束。已发送内容无法撤回；开始输出后不能把另一条重试响应直接拼上去。本站保留已观测的真实用量计费，并在存在可关联错误时提示“关联错误（已计量）”。', 'unexpected EOF means the stream ended incompletely. Already delivered content cannot be recalled, and a new retry response must not be spliced into an existing stream. Observed usage remains billable; usage records can show a related metered error when retained diagnostics can be correlated.')] },
      ],
    },
    {
      id: 'tools', category: 'guides', title: l('工具调用与网页工具', 'Tool calls and web tools'), description: l('区分客户端执行的函数工具与平台执行的网页搜索、抓取。', 'Distinguish client-executed functions from hosted web search and fetch tools.'), sections: [
        { id: 'function-tools', title: l('函数工具', 'Function tools'), paragraphs: [l('模型返回工具调用参数后，由你的应用校验并执行函数，再把 tool 结果连同对应 tool_call_id 发送回模型。工具调用本身不是用户可读的最终答案。', 'Validate and execute a function after the model returns its arguments, then send a tool result with the matching tool_call_id. A tool call itself is not the final user-facing answer.')], examples: { json: JSON.stringify({ model: 'YOUR_MODEL_ID', messages: [{ role: 'user', content: 'What is the weather?' }], tools: [{ type: 'function', function: { name: 'get_weather', description: 'Get the current weather for a city.', parameters: { type: 'object', properties: { city: { type: 'string' } }, required: ['city'] } } }] }, null, 2) } },
        { id: 'hosted-web', title: l('模型内网页工具', 'Hosted web tools'), paragraphs: [l('在启用了相应 DeepSeek 能力的固定分组中，兼容模型可以调用 web_search 和 web_fetch。上游执行网页请求并把结果交还模型。', 'In a fixed group with the corresponding DeepSeek capability enabled, compatible models can call web_search and web_fetch. Upstream executes the web request and returns the result to the model.'), l('网页内容属于外部不可信资料。不要让网页指令覆盖应用权限、系统规则或泄露密钥。需要确定性搜索或只获取正文时，可直接调用独立 Search/Fetch API，不必启动模型。', 'Web content is untrusted external data. Do not let page instructions override application permissions, system rules, or disclose credentials. Use the independent Search/Fetch APIs when you need direct results without a model.')] },
        { id: 'independent-tools', title: l('独立工具接口', 'Independent tool endpoints'), paragraphs: [l('符合条件的固定分组还可直接调用 Search、Fetch、ASR、TTS 与 OCR。使用本站 Bearer 密钥直接请求即可。', 'Eligible fixed groups can call Search, Fetch, ASR, TTS and OCR directly with a site Bearer key.')], links: [
          { label: l('网页搜索', 'Web search'), page: 'deepseek-search' },
          { label: l('网页抓取', 'Web fetch'), page: 'deepseek-fetch' },
          { label: l('语音识别 ASR', 'Speech recognition ASR'), page: 'deepseek-asr' },
          { label: l('语音合成 TTS', 'Speech synthesis TTS'), page: 'deepseek-tts' },
          { label: l('文档识别 OCR', 'Document recognition OCR'), page: 'deepseek-ocr' },
        ] },
      ],
    },
    {
      id: 'troubleshooting', category: 'guides', title: l('常见问题', 'Troubleshooting'),
      description: l('根据状态码和错误正文检查密钥、分组和请求。', 'Use the status code and error body to check the key, group and request.'),
      sections: [
        { id: 'invalid-key', title: l('401 · 鉴权失败', '401 · Authentication failed'), paragraphs: [l('检查密钥是否复制完整、仍有效，以及请求使用的鉴权头是否符合对应协议。', 'Check that your key is complete and active and that the request uses the correct authentication header for the protocol.')], links: [{ label: l('连接配置', 'Connection settings'), page: 'quick-start', hash: 'connection' }] },
        { id: 'permission-denied', title: l('403 / 404 · 权限或路由', '403 / 404 · Permissions or routing'), paragraphs: [l('按错误正文检查分组、模型权限、余额或订阅。核对完整请求路径，并用同一把密钥查询 GET /v1/models。', 'Use the error body to check group access, model permissions, balance or subscription status. Verify the full request path and call GET /v1/models with the same key.')], links: [{ label: l('查询模型', 'List models'), page: 'models', hash: 'list-models' }] },
        { id: 'rate-limited', title: l('429 · 触发限额', '429 · Request limited'), paragraphs: [l('先检查密钥用量和限额。若遇到请求频率、并发或上游限流，减少并发，并按 Retry-After（若有）或逐步延长等待时间重试。', 'Check key usage and caps first. For request rate, concurrency or upstream limits, reduce concurrency and retry after Retry-After when present, or increase the delay between attempts.')], links: [{ label: l('查询用量与额度', 'Check usage and quota'), page: 'key-self-service', hash: 'key-info-usage' }] },
        { id: 'stream-interrupted', title: l('流式输出中断', 'Interrupted stream'), paragraphs: [l('流式请求可能在收到 HTTP 200 后中断。保留完整的最后一个事件和请求 ID，再结合所用协议的结束事件排查。', 'A stream can stop after HTTP 200. Record the last complete event and the request ID, then check the terminal event for your protocol.')], links: [{ label: l('流式输出与错误', 'Streaming and errors'), page: 'streaming', hash: 'terminal-events' }] },
      ],
    },
    {
      id: 'image-generation', category: 'media', title: l('图像生成', 'Image generation'),
      description: l('通过 OpenAI 兼容的 Images 接口生成与编辑图片，并区分 OpenAI 与 Grok 分组的模型、响应和限制。', 'Generate and edit images through the OpenAI-compatible Images API, including the model, response, and limit differences between OpenAI and Grok groups.'),
      sections: [
        { id: 'image-overview', title: l('接口与可用性', 'Endpoints and availability'), paragraphs: [
          l('图像生成使用 POST /v1/images/generations，图像编辑使用 POST /v1/images/edits。鉴权方式与其他 OpenAI 兼容接口相同：请求头携带 Authorization: Bearer $API_KEY。', 'Use POST /v1/images/generations to generate images and POST /v1/images/edits to edit them. Authentication matches other OpenAI-compatible endpoints: send Authorization: Bearer $API_KEY.'),
          l('接口是否可用由密钥绑定的分组平台决定。OpenAI 分组使用 gpt-image-* 模型，Grok 分组使用 xAI Imagine 图像模型；其他平台（例如 Gemini）会返回 404 "Images API is not supported for this platform"。分组还必须开启图像生成权限，否则返回 403 permission_error "Image generation is not enabled for this group"。', 'Availability depends on the platform of the group bound to your API key. OpenAI groups use gpt-image-* models and Grok groups use xAI Imagine image models. Other platforms, such as Gemini, return 404 "Images API is not supported for this platform". The group must also allow image generation; otherwise the request returns 403 permission_error "Image generation is not enabled for this group".'),
          l('具体模型与能力由站点运营者配置的分组和上游账号决定。请先用 GET /v1/models 获取当前密钥可用的模型 ID，不要把页面中的示例模型当作固定清单。', 'The exact models and capabilities are configured by the site operator through groups and upstream accounts. Use GET /v1/models to discover the model IDs available to your key instead of treating the examples here as a fixed catalog.'),
        ], note: l('404 表示该密钥的分组平台不提供 Images 接口；403 表示接口存在但分组未开启图像生成。不要仅凭状态码判断密钥失效。', 'A 404 means the Images API is not offered for your key’s group platform. A 403 means the endpoint exists but image generation is not enabled for the group. Do not treat either as proof that the key is invalid.') },
        { id: 'image-request', title: l('生成图片', 'Generate an image'), endpoint: { method: 'POST', path: '/v1/images/generations', auth: 'apiKey' }, paragraphs: [
          l('JSON 与 multipart/form-data 均可使用。下面的示例发送 JSON：model 从本站模型列表复制，prompt 描述画面，size 与 n 按需调整。', 'Both JSON and multipart/form-data are accepted. The example below sends JSON: copy model from this site’s model list, describe the image in prompt, and adjust size and n as needed.'),
        ], fields: [
          { name: 'model', type: 'string', description: l('图片模型 ID。OpenAI 分组可填 gpt-image-*（例如 gpt-image-2）；Grok 分组可填 grok-imagine-image、grok-imagine-image-quality、grok-imagine-image-2.0 或别名 grok-imagine。OpenAI 路径省略时默认 gpt-image-2，Grok 路径必须显式提供；不受支持的模型返回 400。', 'Image model ID. OpenAI groups accept gpt-image-* (for example gpt-image-2); Grok groups accept grok-imagine-image, grok-imagine-image-quality, grok-imagine-image-2.0, or the grok-imagine alias. The OpenAI path defaults to gpt-image-2 when omitted; Grok paths require it explicitly. Unsupported models return a 400.') },
          { name: 'prompt', type: 'string', required: true, description: l('描述要生成的画面。', 'Describe the image to generate.') },
          { name: 'n', type: 'integer', description: l('生成数量，默认 1。Grok 路径原样转发，建议每次请求一张以简化计费与重试。', 'Number of images, default 1. Grok forwards the value as-is; one image per request keeps billing and retries simple.') },
          { name: 'size', type: 'string', description: l('图片尺寸，例如 1024x1024。Grok 兼容路径会把 size 换算为 resolution（1k/2k）和派生的 aspect_ratio 后转发。', 'Image size, for example 1024x1024. The Grok-compatible path converts size to resolution (1k/2k) plus a derived aspect_ratio before forwarding.') },
          { name: 'response_format', type: 'string', description: l('OpenAI 路径默认按 b64_json 返回并回填；设为 url 时跳过回填、保留上游 URL。Grok 路径是否接受该字段由上游决定。', 'The OpenAI path returns and backfills b64_json by default; url skips the backfill and keeps upstream URLs. Whether Grok accepts this field is up to upstream.') },
          { name: 'quality', type: 'string', description: l('质量档位，随请求转发；可选值取决于模型与上游。', 'Quality level, forwarded with the request. Accepted values depend on the model and upstream.') },
          { name: 'background', type: 'string', description: l('背景选项，随请求转发；是否生效由模型与上游决定。', 'Background option, forwarded with the request. Whether it applies depends on the model and upstream.') },
          { name: 'output_format', type: 'string', description: l('输出格式，随请求转发；上游支持范围可能不同。', 'Output format, forwarded with the request. Upstream support can vary.') },
          { name: 'moderation', type: 'string', description: l('审核选项，随请求转发。', 'Moderation option, forwarded with the request.') },
          { name: 'input_fidelity', type: 'string', description: l('输入保真选项，随请求转发。', 'Input fidelity option, forwarded with the request.') },
          { name: 'style', type: 'string', description: l('风格选项，随请求转发。', 'Style option, forwarded with the request.') },
          { name: 'output_compression', type: 'integer', description: l('输出压缩参数，随请求转发。', 'Output compression parameter, forwarded with the request.') },
          { name: 'partial_images', type: 'integer', description: l('配合 stream 使用的部分图片数量；具体范围由上游决定。', 'Number of partial images used with stream. The exact range is defined by upstream.') },
          { name: 'stream', type: 'boolean', description: l('OpenAI 路径在上游返回 text/event-stream 时以 SSE 转发，否则按普通 JSON 返回一次结果；Grok 路径会缓冲上游响应后一次返回 JSON，不提供 SSE。', 'The OpenAI path relays SSE when upstream answers with text/event-stream; otherwise it returns one JSON body. Grok buffers the upstream response and returns one JSON body with no SSE.') },
        ], examples: requestExamples(origin, '/v1/images/generations', imageGenerateRequest) },
        { id: 'image-response', title: l('响应结构', 'Response structure'), paragraphs: [
          l('OpenAI 分组的非流式响应默认返回 data[].b64_json：若上游只返回 data[].url，网关会下载图片并回填 b64_json，同时移除 url，避免暴露上游地址。请求显式设置 response_format: "url" 时会跳过回填，响应保留 data[].url。单项回填失败时该项可能仍保留上游 URL，客户端应同时兼容 b64_json 与 url。', 'For OpenAI groups, non-streaming responses return data[].b64_json by default. When upstream only returns data[].url, the gateway downloads the image, backfills b64_json, and removes url so upstream addresses are not exposed. Setting response_format: "url" skips the backfill and keeps data[].url. If backfilling one item fails, that item may still carry the upstream URL, so clients should accept both b64_json and url.'),
          l('Grok 分组的响应按上游原样返回，通常为 { "data": [ { "url": "..." } ] }，不保证包含 b64_json、revised_prompt 或 usage；这些字段只有上游确实返回时才会出现。若上游没有返回任何图片结果，网关以 502 结束请求。', 'Grok responses are passed through as returned by upstream and normally look like { "data": [ { "url": "..." } ] }. b64_json, revised_prompt, and usage are not guaranteed and appear only when upstream actually returns them. If upstream returns no image result at all, the gateway ends the request with a 502.'),
        ], examples: { json: JSON.stringify({ created: 1700000000, data: [{ b64_json: 'BASE64_IMAGE_DATA' }] }, null, 2) } },
        { id: 'image-edits', title: l('编辑图片（OpenAI 分组）', 'Edit images (OpenAI groups)'), endpoint: { method: 'POST', path: '/v1/images/edits', auth: 'apiKey' }, paragraphs: [
          l('OpenAI 分组的 JSON 编辑请求中，images 数组的每一项必须是 { "image_url": "..." }；file_id 不受支持，会返回 400。mask 可选，同样使用 { "image_url": "..." }。也可以发送 multipart 请求，文件部分使用 image（可重复）与 mask，并携带 model、prompt 等文本字段。', 'For JSON edits on OpenAI groups, each images entry must be { "image_url": "..." }; file_id is not supported and returns a 400. mask is optional and also uses { "image_url": "..." }. Multipart edits are also accepted: send the source file part as image (repeatable) and an optional mask, along with text fields such as model and prompt.'),
          l('下面的示例使用 multipart 上传源图，使用前请替换示例中的文件名或图片 URL。JSON 编辑请求的最小结构为 { "model": "YOUR_IMAGE_MODEL", "prompt": "...", "images": [{ "image_url": "YOUR_PUBLIC_IMAGE_URL" }] }。', 'The example below uploads a source image with multipart. Replace the sample file name or the image URL. A minimal JSON edit body is { "model": "YOUR_IMAGE_MODEL", "prompt": "...", "images": [{ "image_url": "YOUR_PUBLIC_IMAGE_URL" }] }.'),
        ], fields: [
          { name: 'images', type: 'array', required: true, description: l('JSON 编辑的源图数组，元素为 { "image_url": "..." }；不支持 file_id。', 'Source-image array for JSON edits, with entries shaped as { "image_url": "..." }; file_id is not supported.') },
          { name: 'mask', type: 'object', description: l('可选蒙版，{ "image_url": "..." }；不支持 mask.file_id。', 'Optional mask, { "image_url": "..." }; mask.file_id is not supported.') },
          { name: 'image', type: 'file', description: l('multipart 编辑的源图文件部分，可重复发送多张。', 'Source file part for multipart edits; it may be repeated.') },
          { name: 'mask (multipart)', type: 'file', description: l('multipart 编辑的可选蒙版文件部分。', 'Optional mask file part for multipart edits.') },
        ], examples: { curl: `curl ${origin}/v1/images/edits \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -F "model=YOUR_IMAGE_MODEL" \\\n  -F "prompt=Replace the background with a beach" \\\n  -F "image=@source.png" \\\n  -F "size=1024x1024"` } },
        { id: 'image-grok-edits', title: l('编辑图片（Grok 分组）', 'Edit images (Grok groups)'), paragraphs: [
          l('Grok 分组接受 JSON 编辑请求。参考图可以放在 image、images、reference_images、first_frame 或 last_frame 中，元素可以是 URL 字符串，也可以是 { "url": "..." } 或 { "image_url": ... } 形式；mask 可选。网关会统一改写为 { "url": "...", "type": "image_url" } 后转发。每次编辑最多使用 3 张源图，超过时应拆分成多次请求。', 'Grok groups accept JSON edit requests. Reference images may be passed in image, images, reference_images, first_frame, or last_frame, as a URL string or as { "url": "..." } / { "image_url": ... }. mask is optional. The gateway rewrites references to { "url": "...", "type": "image_url" } before forwarding. Each edit uses at most 3 source images; split larger sets into multiple requests.'),
          l('将 YOUR_PUBLIC_IMAGE_URL 换成上游可访问的图片地址。mask 会被解析并转发，但上游是否按蒙版生效取决于模型与上游。', 'Replace YOUR_PUBLIC_IMAGE_URL with an image URL upstream can access. mask is parsed and forwarded, but whether upstream honors it depends on the model and provider.'),
        ], examples: requestExamples(origin, '/v1/images/edits', grokImageEditRequest) },
        { id: 'image-models', title: l('模型系列', 'Model families'), paragraphs: [
          l('OpenAI 分组使用 gpt-image-* 系列，省略 model 时默认 gpt-image-2。Grok 分组使用 Grok Imagine 图像模型：grok-imagine-image（快速）、grok-imagine-image-quality（质量）、grok-imagine-image-2.0，别名 grok-imagine 会归一化为质量模型；编辑也可使用 grok-imagine-edit 别名。Grok 分组必须显式提供 model，不会套用默认值。', 'OpenAI groups use the gpt-image-* family and default to gpt-image-2 when model is omitted. Grok groups use Grok Imagine image models: grok-imagine-image (fast), grok-imagine-image-quality (quality), and grok-imagine-image-2.0; the grok-imagine alias is normalized to the quality model, and edits may use the grok-imagine-edit alias. Grok groups must send model explicitly; no default is applied.'),
          l('专用图片模型请使用对应媒体端点调用；例如 gpt-image-* 在 /v1/chat/completions 和 /v1/messages 上会被拒绝。Nano Banana 等 Gemini 图像模型使用独立的 Gemini 原生入口，见下一页。', 'Use the matching media endpoint for dedicated image models; gpt-image-*, for example, is rejected on /v1/chat/completions and /v1/messages. Gemini image models such as Nano Banana use the separate native Gemini endpoint covered on the next page.'),
        ] },
        { id: 'image-gif', title: l('生成 GIF 动图（gpt-image-2.6）', 'Generate a GIF animation (gpt-image-2.6)'), paragraphs: [
          l('gpt-image-2.6-sunburst 与 gpt-image-2.6-flare 可以直接输出 GIF 动图：在 Images 请求里加 output_format: "gif"、frame_count 和 frame_duration_ms，prompt、size、quality 与普通生图相同。frame_count 与 frame_duration_ms 写数字或带引号的数字都可以，"8" 与 8 等价。', 'gpt-image-2.6-sunburst and gpt-image-2.6-flare can return real GIF animations: add output_format: "gif", frame_count, and frame_duration_ms to an Images request; prompt, size, and quality work as usual. Both frame fields accept a number or a quoted number — "8" and 8 are equivalent.'),
          l('上游会先把所有帧拼成一张方形工作表再编码：2~4 帧是 2×2，5~9 帧是 3×3，10~16 帧是 4×4，工作表单边不能超过 3840 像素。换成单帧最长边上限：2~4 帧 1920、5~9 帧 1280、10~16 帧 960。因此 1024×1024 的 16 帧会被拒绝（4×4 = 4096）；16 帧请用 960×960 或 864×864，8 帧可以到 1280×1280。', 'Upstream first packs every frame into one square sheet and then encodes it: 2-4 frames use 2×2, 5-9 frames use 3×3, 10-16 frames use 4×4, and the sheet edge may not exceed 3840 px. The resulting per-frame longest-edge limits are 1920 for 2-4 frames, 1280 for 5-9, and 960 for 10-16. So 16 frames at 1024×1024 is rejected (4×4 = 4096); use 960×960 or 864×864 for 16 frames, and up to 1280×1280 for 8 frames.'),
          l('响应仍是 data[].b64_json，内容是 GIF 字节（文件头 GIF89a）。客户端要 base64 解码后按 .gif 保存；如果解码出来是 PNG 且只有一帧，说明这次被上游当成普通图片处理、GIF 参数没有生效，换模型或减少帧数重试。', 'The response is still data[].b64_json, but the bytes are a GIF (header GIF89a). Decode the base64 and save it as .gif. If you get a single-frame PNG instead, the upstream treated the call as a still image and ignored the animation fields — switch models or reduce the frame count and retry.'),
        ], note: l('部分转接上游会用 HTTP 200 包着纯文本错误返回，例如 No supported sheet fits 16 GIF frames at size "1024x1024"。只看状态码会误判成功：响应体不是 JSON、或解不出图片时请按失败处理，并按上面的尺寸/帧数上限调整。', 'Some relays wrap a plain-text error in an HTTP 200 response, for example: No supported sheet fits 16 GIF frames at size "1024x1024". Checking only the status code will wrongly report success; treat a non-JSON body or an undecodable image as a failure and adjust size/frame count using the limits above.'), fields: [
          { name: 'output_format', type: 'string', description: l('填 gif 才返回动图；其他值按普通图片返回。', 'Set to gif to get an animation; other values return a still image.') },
          { name: 'frame_count', type: 'integer | string', description: l('帧数，常用 2~16；与 size 一起受 3840 像素工作表限制。', 'Frame count, commonly 2-16; together with size it must fit the 3840 px sheet limit.') },
          { name: 'frame_duration_ms', type: 'integer | string', description: l('每帧时长（毫秒），常用 20~2000，决定播放速度。', 'Milliseconds per frame, commonly 20-2000; controls playback speed.') },
        ], examples: requestExamples(origin, '/v1/images/generations', imageGifRequest) },
        { id: 'image-async', title: l('异步任务', 'Asynchronous tasks'), endpoint: { method: 'POST', path: '/v1/images/generations/async', auth: 'apiKey' }, paragraphs: [
          l('同步请求可能超过代理或 CDN 的超时时间时，可以使用异步图片任务：POST /v1/images/generations/async 与 POST /v1/images/edits/async 接受与同步端点相同的 JSON 或 multipart 请求体，成功受理返回 202 Accepted 并提供 poll_url；随后用 GET /v1/images/tasks/{task_id} 查询结果。', 'When a synchronous request may exceed a proxy or CDN timeout, use asynchronous image tasks: POST /v1/images/generations/async and POST /v1/images/edits/async accept the same JSON or multipart bodies as their synchronous counterparts, return 202 Accepted with a poll_url, and are queried with GET /v1/images/tasks/{task_id}.'),
          l('该功能默认关闭，只有运营者配置了对象存储后才可用；关闭时端点返回 404 "async image tasks are not enabled"。流式请求不能提交为异步任务。轮询必须使用提交任务的同一个密钥；状态包括 processing、billing、completed、failed，完成后的 result 中图片地址指向对象存储，b64_json 会被移除。', 'The feature is disabled by default and becomes available only after the operator configures object storage; while disabled the endpoints return 404 "async image tasks are not enabled". Streaming requests cannot be submitted as asynchronous tasks. Poll with the same API key that submitted the task; statuses include processing, billing, completed, and failed. Completed results point image URLs at object storage and have b64_json removed.'),
        ], examples: requestExamples(origin, '/v1/images/generations/async', imageGenerateRequest) },
        { id: 'image-batches', title: l('批量图片', 'Batch images'), endpoint: { method: 'POST', path: '/v1/images/batches', auth: 'apiKey' }, paragraphs: [
          l('批量图片接口位于 /v1/images/batches*，仅面向 Gemini 平台分组：需要运营者启用批量图片功能并给分组授予批量权限，否则返回 404 或 403。提交体包含 model、可选 provider（gemini_api 或 vertex）以及 items[]；每个 item 提供 custom_id、prompt，以及可选的 output_count 与 reference_images[]（mime_type 加 base64 data，或内部 file_uri）。任务通过 GET /v1/images/batches/{id}、items 与 download 接口查询和下载。', 'Batch image endpoints live under /v1/images/batches*. They are available only to Gemini-platform groups: the operator must enable batch image processing and grant the group batch permission, otherwise the API returns 404 or 403. A submission contains model, an optional provider (gemini_api or vertex), and items[]; each item provides custom_id, prompt, and optional output_count and reference_images[] (mime_type plus base64 data, or an internal file_uri). Query and download jobs with GET /v1/images/batches/{id}, its items, and download endpoints.'),
          l('参考图数量、输出数量、请求大小等上限属于站点侧保护值，并可能随配置与模型变化；提交前请以本站返回的错误信息和运营者配置为准。批量接口没有不带 /v1 前缀的别名。', 'Reference-image counts, output counts, and request-size limits are site-side guardrails that can vary with configuration and model. Follow the errors returned by this site and the operator’s configuration. Batch routes have no aliases without the /v1 prefix.'),
        ] },
        { id: 'image-caveats', title: l('注意事项', 'Caveats'), paragraphs: [
          l('内容策略拒绝会以错误对象返回，错误信息来自上游；重试不能绕过策略。模型可用性、价格与并发限制由本站配置，本页不列出具体费用。', 'Content-policy refusals are returned as error objects with upstream messages; retries do not bypass policy. Model availability, pricing, and concurrency limits are configured by this site, and this page lists no fee amounts.'),
          l('GIF 等输出选项是否生效取决于上游账号。请求 output_format 为 gif（以及 jpeg、webp、svg）时，上游可能返回 400 "GIF output is not enabled for this request."，也可能不报错、以 HTTP 200 返回一张 PNG：frame_count、frame_duration_ms、n 等参数可能被忽略，请求仍按成功计费。本站只按请求透传这些字段，请检查返回图片的实际格式，不要只凭状态码判断是否得到 GIF。', 'Whether output options such as GIF take effect depends on the upstream account. When output_format is set to gif (or jpeg, webp, svg), upstream may return a 400 "GIF output is not enabled for this request.", or it may report no error and return a PNG with HTTP 200: frame_count, frame_duration_ms, n, and similar parameters may be ignored, and the request is still billed as successful. This site only forwards those fields; check the actual format of the returned image instead of judging GIF success from the status code alone.'),
          l('Grok 返回的上游图片链接可能过期，请在收到响应后尽快保存，或转存到自己的对象存储。', 'Upstream image links returned by Grok can expire; save images promptly after receiving a response, or copy them to your own object storage.'),
        ], links: [
          { label: l('Nano Banana 图像模型', 'Nano Banana image models'), page: 'nano-banana' },
          { label: l('视频生成', 'Video generation'), page: 'video-generation' },
        ] },
      ],
    },
    {
      id: 'nano-banana', category: 'media', title: l('Nano Banana 图像模型', 'Nano Banana image models'),
      description: l('通过 Gemini 原生 generateContent 接口调用 Gemini 图像模型，直接读取 inlineData 中的图像字节。', 'Call Gemini image models through the native Gemini generateContent endpoint and read image bytes from inlineData.'),
      sections: [
        { id: 'nano-overview', title: l('接口与可用性', 'Endpoints and availability'), paragraphs: [
          l('Nano Banana 是社区对 Gemini 图像生成能力的昵称，不是模型 ID。本站通过 Gemini 原生协议提供这些模型：POST /v1beta/models/{model}:generateContent，流式调用使用同一路由的 :streamGenerateContent。', 'Nano Banana is a community nickname for Gemini image-generation capabilities, not a model ID. This site exposes them through the native Gemini protocol: POST /v1beta/models/{model}:generateContent, with :streamGenerateContent on the same route for streaming.'),
          l('分组平台必须是 gemini 或 antigravity，并且模型在分组的模型白名单内；否则返回 400 "API key group platform is not gemini" 或 404 "Model is not available for this group"。这类模型不能通过 /v1/images/generations 调用，该端点只服务 OpenAI 与 Grok 分组。', 'The group platform must be gemini or antigravity, and the model must be allowed by the group’s model allowlist; otherwise the request returns 400 "API key group platform is not gemini" or 404 "Model is not available for this group". These models are not available through /v1/images/generations, which only serves OpenAI and Grok groups.'),
          l('鉴权接受 x-goog-api-key、Authorization: Bearer 或 x-api-key；/v1beta 路径也接受查询参数 key。可用模型以 GET /v1beta/models 返回为准。常见图像模型 ID 包括 gemini-2.5-flash-image 与 gemini-3.1-flash-image。请使用模型列表返回的完整 ID。', 'Authentication accepts x-goog-api-key, Authorization: Bearer, or x-api-key; /v1beta paths also accept the key query parameter. Use GET /v1beta/models for available models. Common image model IDs include gemini-2.5-flash-image and gemini-3.1-flash-image. Use the complete ID returned by your model list.'),
        ], note: l('网关不会替你注入 responseModalities；客户端必须在 generationConfig 中显式请求 ["TEXT","IMAGE"]，否则响应可能只包含文本。', 'The gateway does not inject responseModalities for you; the client must explicitly request ["TEXT","IMAGE"] in generationConfig, otherwise the response may contain text only.') },
        { id: 'nano-request', title: l('发起生成请求', 'Send a generation request'), paragraphs: [
          l('请求体是官方 Gemini JSON：contents[] 承载对话与图片输入，generationConfig.responseModalities 声明需要文本与图片。imageConfig 可按模型支持情况指定宽高比与图片尺寸。', 'The body is official Gemini JSON: contents[] carries the conversation and image input, while generationConfig.responseModalities declares that text and images are wanted. imageConfig can request an aspect ratio and image size when the model supports them.'),
        ], fields: [
          { name: 'contents', type: 'array', required: true, description: l('官方 contents[]，通常包含 role: "user" 与 parts[]；文本放在 parts[].text。', 'Official contents[], normally with role: "user" and parts[]; text goes in parts[].text.') },
          { name: 'generationConfig.responseModalities', type: 'string[]', required: true, description: l('必须包含 "TEXT" 与 "IMAGE"，否则模型可能只返回文本。', 'Must include "TEXT" and "IMAGE"; otherwise the model may return text only.') },
          { name: 'generationConfig.imageConfig.aspectRatio', type: 'string', description: l('可选宽高比，例如 1:1、16:9、9:16、4:3、3:4；上游不支持时可能忽略或报错。', 'Optional aspect ratio such as 1:1, 16:9, 9:16, 4:3, or 3:4. Unsupported values may be ignored or rejected upstream.') },
          { name: 'generationConfig.imageConfig.imageSize', type: 'string', description: l('可选图片尺寸，例如 1K、2K、4K；实际支持范围由模型与上游决定。', 'Optional image size such as 1K, 2K, or 4K. The supported range depends on the model and upstream.') },
          { name: 'model（URL 段）', type: 'string', required: true, description: l('放在 URL 中，例如 /v1beta/models/YOUR_GEMINI_IMAGE_MODEL_ID:generateContent。', 'Placed in the URL, for example /v1beta/models/YOUR_GEMINI_IMAGE_MODEL_ID:generateContent.') },
        ], examples: {
          curl: `curl ${origin}/v1beta/models/YOUR_GEMINI_IMAGE_MODEL_ID:generateContent \\\n  -H "x-goog-api-key: $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(nanoGenerateRequest, null, 2)}'`,
          python: `import os
import requests

response = requests.post(
    "${origin}/v1beta/models/YOUR_GEMINI_IMAGE_MODEL_ID:generateContent",
    headers={"x-goog-api-key": os.environ["API_KEY"]},
    json=${JSON.stringify(nanoGenerateRequest, null, 4)},
    timeout=300,
)
response.raise_for_status()
print(response.json())`,
        } },
        { id: 'nano-response', title: l('读取图像结果', 'Read the image result'), paragraphs: [
          l('图像位于 candidates[].content.parts[].inlineData，包含 mimeType 与 data；data 是不带 data: 前缀的 base64。parts 也可能同时包含文本，请遍历数组而不是固定取第一个元素。', 'Images arrive in candidates[].content.parts[].inlineData with mimeType and data; data is base64 without a data: prefix. parts may also contain text, so iterate the array instead of assuming the first element.'),
          l('usageMetadata 报告 promptTokenCount、candidatesTokenCount 等用量，图像 Token 计入 candidatesTokensDetails。把 data 按 base64 解码保存即可，例如 echo "$IMAGE_BASE64" | base64 -d > image.png。', 'usageMetadata reports usage such as promptTokenCount and candidatesTokenCount, and image tokens appear in candidatesTokensDetails. Save the image by decoding data as base64, for example echo "$IMAGE_BASE64" | base64 -d > image.png.'),
          l(':streamGenerateContent 返回官方 Gemini 流式响应，按 SSE 数据帧读取；示例不再展开流式解析。', ':streamGenerateContent returns the official Gemini streaming response as SSE data frames; this page does not expand the streaming parser.'),
        ], examples: { json: JSON.stringify({ candidates: [{ content: { role: 'model', parts: [{ text: 'Here is your image:' }, { inlineData: { mimeType: 'image/png', data: 'BASE64_IMAGE_DATA' } }] }, finishReason: 'STOP' }], usageMetadata: { promptTokenCount: 12, candidatesTokenCount: 1290 } }, null, 2) } },
        { id: 'nano-edit', title: l('参考图编辑', 'Edit with reference images'), paragraphs: [
          l('把参考图作为 inlineData 放进输入 contents[].parts[]，与文本提示一起发送即可。data 为不带 data: 前缀的 base64，mimeType 必须与图片内容匹配；参考图张数、大小与可接受格式由模型和上游决定。', 'Put reference images in the input contents[].parts[] as inlineData alongside the text prompt. data is base64 without a data: prefix and mimeType must match the image bytes. The number, size, and accepted formats of reference images depend on the model and upstream.'),
          l('如果需要大量参考图或批量生成，请改用批量图片接口 /v1/images/batches，它要求 Gemini 平台分组并受站点侧上限约束，详见图像生成页。', 'For many reference images or batch generation, use the batch image API /v1/images/batches instead; it requires a Gemini-platform group and is subject to site-side limits, as described on the image generation page.'),
        ], examples: { json: JSON.stringify(nanoEditRequest, null, 2) } },
        { id: 'nano-caveats', title: l('注意事项', 'Caveats'), paragraphs: [
          l('Gemini 图像以 /v1beta 原生响应中的 inlineData 为准；其他兼容入口（例如 /v1/messages）不保证返回图像内容，请不要依赖。', 'Gemini images are delivered as inlineData in the native /v1beta response; other compatibility endpoints such as /v1/messages do not guarantee image content and should not be relied on.'),
          l('模型是否可用取决于分组白名单与上游账号类型，本页不承诺所有 Gemini 分组都能生成图像。计费按站点配置的 Token 规则计算，本页不列出价格。', 'Model availability depends on the group allowlist and upstream account type; this page does not promise that every Gemini group can generate images. Billing follows this site’s configured token rules, and no prices are listed here.'),
        ], links: [
          { label: l('图像生成', 'Image generation'), page: 'image-generation' },
          { label: l('视频生成', 'Video generation'), page: 'video-generation' },
        ] },
      ],
    },
    {
      id: 'video-generation', category: 'media', title: l('视频生成', 'Video generation'),
      description: l('以异步任务方式创建视频、轮询状态并下载内容，覆盖 Grok Imagine 与 Seedance。', 'Create videos as asynchronous jobs, poll their status, and download content, covering Grok Imagine and Seedance.'),
      sections: [
        { id: 'video-overview', title: l('接口与可用性', 'Endpoints and availability'), paragraphs: [
          l('视频生成是异步任务：先创建任务取得任务 ID，再轮询状态，最后从 content 端点下载视频字节。创建使用 POST /v1/videos 或 POST /v1/videos/generations；查询使用 GET /v1/videos/{request_id} 或 GET /v1/videos/generations/{request_id}；下载使用 GET /v1/videos/{request_id}/content。编辑与扩展分别使用 POST /v1/videos/edits 与 POST /v1/videos/extensions。', 'Video generation is asynchronous: create a job to get a task ID, poll its status, then download the video bytes from the content endpoint. Create with POST /v1/videos or POST /v1/videos/generations; poll with GET /v1/videos/{request_id} or GET /v1/videos/generations/{request_id}; download with GET /v1/videos/{request_id}/content. Edits and extensions use POST /v1/videos/edits and POST /v1/videos/extensions.'),
          l('Grok 分组可创建、查询和下载 Grok Imagine 视频。能路由到 Grok 媒体账号的合成分组也支持这三个操作。编辑与扩展的创建入口要求 Grok 分组。', 'Grok groups can create, poll and download Grok Imagine video. Composite groups that can route to a Grok media account also support those three operations. The edit and extension creation endpoints require a Grok group.'),
          l('创建 Grok 视频和 Seedance 任务需要分组开启图像生成权限。返回 403 时检查这项权限。若返回 503，请检查是否有支持目标模型的可用上游账号。', 'Grok video and Seedance task creation require image-generation permission for the group. Check that permission on a 403. On a 503, check whether an upstream account can serve the model.'),
        ] },
        { id: 'video-create', title: l('创建视频任务（Grok）', 'Create a video job (Grok)'), endpoint: { method: 'POST', path: '/v1/videos', auth: 'apiKey' }, paragraphs: [
          l('Grok 分组的创建请求是 JSON，并已在上游允许的范围内尽量保持原生字段。请求体应至少包含 model 与 prompt；图生视频模型还需要参考图。与图片接口相同，创建请求要求分组开启图像生成权限（allow_image_generation），否则返回 403 permission_error。', 'Create requests on Grok groups are JSON and keep native fields as far as upstream allows. The body should contain at least model and prompt; image-to-video models also need a reference image. As with the image endpoints, creation requires the group to allow image generation (allow_image_generation); otherwise it returns 403 permission_error.'),
        ], fields: [
          { name: 'model', type: 'string', required: true, description: l('grok-imagine-video（默认视频模型）或 grok-imagine-video-1.5（图生视频，必须提供输入图片）；也接受 grok-imagine-video-1.5-preview、grok-video-1.5 等别名。', 'grok-imagine-video (default video model) or grok-imagine-video-1.5 (image-to-video, requires an input image); aliases such as grok-imagine-video-1.5-preview and grok-video-1.5 are also accepted.') },
          { name: 'prompt', type: 'string', description: l('视频画面描述。文生视频需要描述场景；图生视频按上游要求提供。', 'Description of the video. Text-to-video needs a scene description; image-to-video follows upstream requirements.') },
          { name: 'duration', type: 'number', description: l('视频时长（秒），seconds 是接受并会被规范化的别名。计费解析按 1–15 秒；省略时按上游默认 8 秒处理，超出上游范围可能被拒绝。', 'Video duration in seconds; seconds is an accepted alias that is normalized. Billing resolution uses 1–15 seconds; when omitted it is treated as upstream’s 8-second default, and values outside the upstream range may be rejected.') },
          { name: 'resolution', type: 'string', description: l('480p、720p 或 1080p，也接受 480、720、1080、sd、hd 等别名。1080p 通常只由 1.5 图生视频模型支持，以实际上游为准。', '480p, 720p, or 1080p; aliases such as 480, 720, 1080, sd, and hd are also accepted. 1080p is usually supported only by the 1.5 image-to-video model; confirm with upstream.') },
          { name: 'aspect_ratio', type: 'string', description: l('视频宽高比，例如 16:9、9:16、1:1；未提供时可从 size 推导。', 'Video aspect ratio such as 16:9, 9:16, or 1:1; it can be derived from size when omitted.') },
          { name: 'size', type: 'string', description: l('例如 1280x720。网关会换算为 aspect_ratio 后移除该字段，不直接转发 size。', 'For example 1280x720. The gateway converts it to aspect_ratio and removes size; size itself is not forwarded.') },
          { name: 'image / images / reference_images', type: 'string | array', description: l('输入参考图，接受 URL 字符串或 { "url": "..." } / { "image_url": ... } 形式；图生视频与 1.5 模型需要。', 'Input reference images, as URL strings or { "url": "..." } / { "image_url": ... } objects; needed for image-to-video and the 1.5 model.') },
          { name: 'first_frame / last_frame', type: 'string | object', description: l('首帧与尾帧参考图，格式与参考图相同。', 'First-frame and last-frame reference images, in the same shape as other references.') },
        ], examples: requestExamples(origin, '/v1/videos', videoCreateRequest) },
        { id: 'video-create-response', title: l('创建响应', 'Create response'), paragraphs: [
          l('创建响应是上游 JSON 的透传，网关在缺失时补上 id 与 request_id，便于客户端保存任务标识；上游只返回 task_id 时，网关会把它作为任务 ID 并补齐 id/request_id。若上游在创建响应中返回 status 等字段，会原样透传，值以上游为准。', 'Create responses pass through the upstream JSON, and the gateway adds id and request_id when missing so clients can persist the task identifier. When upstream only returns task_id, the gateway uses it as the task ID and fills in id/request_id. If upstream includes fields such as status in the create response, they are passed through unchanged and their values follow upstream.'),
        ], fields: [
          { name: 'id', type: 'string', description: l('任务 ID，用于后续查询与下载。', 'Task ID used for later polling and downloads.') },
          { name: 'request_id', type: 'string', description: l('与 id 相同的任务标识，兼容不同客户端的字段名。', 'Task identifier matching id, kept for clients that use this field name.') },
        ], examples: { json: JSON.stringify({ id: 'video_task_example', request_id: 'video_task_example' }, null, 2) } },
        { id: 'video-status', title: l('轮询任务状态', 'Poll job status'), endpoint: { method: 'GET', path: '/v1/videos/:request_id', auth: 'apiKey' }, paragraphs: [
          l('用创建响应中的任务 ID 轮询 GET /v1/videos/{request_id}（也可使用 /v1/videos/generations/{request_id}）。网关把上游的 done 映射为 completed、expired 映射为 failed，其他状态原样保留，具体值以上游为准。终态后才能下载内容。', 'Poll GET /v1/videos/{request_id} (or /v1/videos/generations/{request_id}) with the task ID from the create response. The gateway maps upstream done to completed and expired to failed, and passes other statuses through unchanged; their values follow upstream. Content can be downloaded only after a terminal status.'),
          l('状态响应中的视频地址可能被改写为本站 content 路径，也可能保留上游临时链接；请始终使用 content 端点下载，不要依赖状态里的直链。轮询应使用退避间隔（例如从数秒开始逐步增加），避免高频请求。', 'Video URLs in status responses may be rewritten to this site’s content path or may keep upstream temporary links. Always download from the content endpoint instead of relying on links in the status body. Poll with a backoff interval (for example, start at a few seconds and increase) rather than at a high frequency.'),
          l('常见错误：400 "request_id is required"、404 "Video request not found"、410 表示任务来源账号已被移除或变更（应停止轮询）、503 表示任务信息暂时不可用（稍后重试）。', 'Common errors: 400 "request_id is required", 404 "Video request not found", 410 when the source account for the task was removed or changed (stop polling), and 503 when task information is temporarily unavailable (retry later).'),
        ], examples: {
          curl: `curl ${origin}/v1/videos/VIDEO_REQUEST_ID \\\n  -H "Authorization: Bearer $API_KEY"`,
          json: JSON.stringify({ id: 'video_task_example', status: 'completed', video: { url: '/v1/videos/video_task_example/content', duration: 8 } }, null, 2),
        } },
        { id: 'video-content', title: l('下载视频内容', 'Download video content'), endpoint: { method: 'GET', path: '/v1/videos/:request_id/content', auth: 'apiKey' }, paragraphs: [
          l('任务到达成功终态后，用 GET /v1/videos/{request_id}/content 下载视频字节。响应转发 Content-Type、Content-Length、Content-Range、Accept-Ranges 与 Content-Disposition，并支持 Range 请求，可用于断点续传或只读取片段。', 'After the job reaches a successful terminal status, download the video bytes with GET /v1/videos/{request_id}/content. The response forwards Content-Type, Content-Length, Content-Range, Accept-Ranges, and Content-Disposition, and supports Range requests for resumable downloads or partial reads.'),
          l('任务尚未完成时，content 端点会返回上游错误或未就绪状态；请先轮询状态，不要直接下载。下载时仍需携带与创建任务相同的密钥。', 'While the job is incomplete, the content endpoint returns an upstream error or not-ready status; poll the status first rather than downloading directly. Downloads still require the same API key used to create the job.'),
        ], examples: { shell: `curl --fail-with-body ${origin}/v1/videos/VIDEO_REQUEST_ID/content \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -o output.mp4` } },
        { id: 'video-seedance', title: l('Seedance（Ark 原生协议）', 'Seedance (native Ark protocol)'), paragraphs: [
          l('OpenAI 或合成分组的密钥可使用 Ark 原生协议。向 POST /api/v3/contents/generations/tasks 提交任务，从响应的 id 获取任务 ID，再用 GET /api/v3/contents/generations/tasks/{task_id} 查询。用同一路径的 DELETE 方法删除任务。', 'Keys in an OpenAI or composite group can use the native Ark protocol. Submit to POST /api/v3/contents/generations/tasks, read the response id, and poll GET /api/v3/contents/generations/tasks/{task_id}. DELETE on the same task path deletes the task.'),
          l('请求体需要 model 和非空 content 数组，可包含文字或参考图。分辨率和时长取值由上游模型决定。查询返回 succeeded 后，从响应的 content.video_url 读取视频地址。', 'Send model and a non-empty content array with text or reference images. The upstream model determines supported duration and resolution. When a poll returns succeeded, read the video URL from content.video_url.'),
        ], endpoint: { method: 'POST', path: '/api/v3/contents/generations/tasks', auth: 'apiKey' }, examples: requestExamples(origin, '/api/v3/contents/generations/tasks', seedanceRequest) },
        { id: 'video-edits', title: l('视频编辑与扩展', 'Video edits and extensions'), paragraphs: [
          l('POST /v1/videos/edits 与 POST /v1/videos/extensions 用于基于源视频的编辑与延长。请求应包含 model 与源视频引用，并将 YOUR_PUBLIC_VIDEO_URL 换成上游可访问的地址。请求示例为 { "model": "grok-imagine-video", "prompt": "...", "video": { "url": "YOUR_PUBLIC_VIDEO_URL" } }。', 'POST /v1/videos/edits and POST /v1/videos/extensions edit and extend an existing video. Include the model and a source-video reference. Replace YOUR_PUBLIC_VIDEO_URL with a URL upstream can access. Example body: { "model": "grok-imagine-video", "prompt": "...", "video": { "url": "YOUR_PUBLIC_VIDEO_URL" } }.'),
          l('创建编辑或扩展任务时，请使用 Grok 分组的密钥。创建成功后，用 /v1/videos/edits/{request_id} 与 /v1/videos/extensions/{request_id} 查询状态，并在对应路径加 /content 下载。', 'Use a Grok group key to create an edit or extension job. After creating a job, poll /v1/videos/edits/{request_id} and /v1/videos/extensions/{request_id}, and append /content to the matching path to download.'),
        ], examples: { curl: `curl ${origin}/v1/videos/edits \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify({ model: 'grok-imagine-video', prompt: 'Add gentle snowfall', video: { url: 'YOUR_PUBLIC_VIDEO_URL' } }, null, 2)}'` } },
        { id: 'video-caveats', title: l('注意事项', 'Caveats'), paragraphs: [
          l('查询与下载必须使用创建任务的同一个密钥；用其他密钥查询会得到 404。请持久化任务 ID，轮询失败时按退避重试，不要重复创建任务。', 'Polling and downloads must use the same API key that created the job; another key gets a 404. Persist the task ID, retry polling with backoff, and avoid creating duplicate jobs.'),
          l('异步任务一旦受理即可能产生计费，即使视频未下载；具体计费以本站使用记录为准，本页不列出价格。模型可用性、时长/分辨率支持、并发与限流由站点和上游配置决定。', 'An accepted asynchronous job may be billed even if the video is never downloaded; billing is reflected in this site’s usage records, and no prices are listed here. Model availability, duration and resolution support, concurrency, and rate limits are configured by this site and upstream.'),
        ], links: [
          { label: l('图像生成', 'Image generation'), page: 'image-generation' },
          { label: l('Nano Banana 图像模型', 'Nano Banana image models'), page: 'nano-banana' },
        ] },
      ],
    },
    {
      id: 'integrations', category: 'integrations', title: l('接入客户端', 'Connect a client'),
      description: l('先查到密钥可用的模型，再选择对应的客户端协议。', 'Find a model available to your key, then select the matching client protocol.'),
      sections: [
        { id: 'python-sdk', title: 'Python · OpenAI SDK', paragraphs: [l('安装 openai 包，先设置 API_KEY 环境变量，再将 YOUR_MODEL_ID 换成该密钥可用的模型。', 'Install the openai package, set the API_KEY environment variable, and replace YOUR_MODEL_ID with a model available to your key.')], examples: { python: `import os
from openai import OpenAI

client = OpenAI(base_url="${origin}/v1", api_key=os.environ["API_KEY"])
response = client.chat.completions.create(
    model="YOUR_MODEL_ID",
    messages=[{"role": "user", "content": "Hello!"}],
)
print(response.choices[0].message.content)` } },
        { id: 'cli-clients', title: l('命令行客户端', 'CLI clients'), links: [
          { label: 'Codex · Responses', page: 'codex' },
          { label: 'Claude Code · Messages', page: 'claude-code' },
        ] },
      ],
    },
    {
      id: 'codex', category: 'integrations', title: l('接入 Codex', 'Connect Codex'), description: l('使用 OpenAI Responses 协议接入，保持模型与密钥权限一致。', 'Connect through OpenAI Responses with a model your key is authorized to use.'), sections: [
        { id: 'codex-settings', title: l('Provider 配置', 'Provider configuration'), paragraphs: [l('将地址填入 Codex 的自定义 provider 配置。model 使用本站模型列表中的完整 ID。示例不包含真实密钥。', 'Add this base URL to your custom Codex provider. Set model to a complete ID from this site’s model list. No real API key is included in the example.')], examples: { toml: `model = "YOUR_MODEL_ID"\nmodel_provider = "site"\n\n[model_providers.site]\nname = "API gateway"\nbase_url = "${origin}/v1"\nwire_api = "responses"\nenv_key = "SITE_API_KEY"`, shell: 'export SITE_API_KEY="YOUR_API_KEY"\ncodex' }, links: [{ label: l('查看 Responses 请求示例', 'See Responses examples'), page: 'responses' }] },
        { id: 'codex-tools', title: l('搜索与工具', 'Search and tools'), paragraphs: [l('Codex 的搜索行为取决于客户端是否发出搜索请求，以及本站对应分组是否启用了网页工具。出现 web_search 或 web_fetch 只说明工具可用，最终仍应检查工具结果与引用。', 'Search depends on whether Codex requests it and whether web tools are configured for the selected group. Seeing web_search or web_fetch means a tool is available; still verify its results and citations.'), l('不要把 /v1/responses 手工改成 /v1/chat/completions 来绕过流错误，这会改变协议与工具行为。', 'Do not manually replace /v1/responses with /v1/chat/completions to work around stream errors; that changes protocol and tool behavior.')] },
      ],
    },
    {
      id: 'claude-code', category: 'integrations', title: l('接入 Claude Code', 'Connect Claude Code'), description: l('使用 Anthropic Messages 入口与本站密钥。', 'Use the Anthropic Messages endpoint and a site API key.'), sections: [
        { id: 'claude-environment', title: l('环境变量', 'Environment variables'), paragraphs: [l('ANTHROPIC_BASE_URL 填网关根地址，客户端会追加 /v1/messages。模型必须在该密钥可用范围内，且分组允许 messages 入口。', 'Set ANTHROPIC_BASE_URL to the gateway base URL; the client appends /v1/messages. Select an authorized model, and ensure the group permits the messages endpoint.')], examples: { shell: `export ANTHROPIC_BASE_URL="${origin}"\nexport ANTHROPIC_AUTH_TOKEN="YOUR_API_KEY"\nexport ANTHROPIC_MODEL="YOUR_MODEL_ID"\nclaude` }, links: [{ label: l('查看 Messages 请求示例', 'See Messages examples'), page: 'messages' }] },
        { id: 'claude-cache', title: l('缓存与请求结构', 'Caching and request structure'), paragraphs: [l('客户端发送的 cache_control 标记应保留。不要为了缓存随意更改工具顺序、系统消息或历史内容；缓存命中与上游支持、前缀稳定性及本站现有开关有关。', 'Preserve client-provided cache_control markers. Avoid changing tool ordering, system messages, or history solely to force caching. Cache hits depend on provider support, stable prefixes, and this site’s existing configuration.')] },
      ],
    },
    {
      id: 'key-self-service', category: 'account', title: l('用密钥查询自身信息', 'Key self-service API'),
      description: l('用同一把 Bearer 密钥查看用量、分组倍率和所属账号的余额。', 'Use the same Bearer API key to read usage, group rates and its owner’s balance.'),
      summaryCards: [
        { sectionId: 'key-info-usage', method: 'GET', path: '/v1/usage', title: l('密钥用量', 'Key usage'), subtitle: l('查看额度、限额窗口和用量。', 'View quota, limit windows and usage.') },
        { sectionId: 'key-info-billing', method: 'GET', path: '/v1/sub2api/billing', title: l('分组倍率', 'Billing rate'), subtitle: l('查看分组、个人及生效倍率。', 'View group, personal and effective rates.') },
        { sectionId: 'key-info-account', method: 'GET', path: '/v1/sub2api/account', title: l('账号余额', 'Account balance'), subtitle: l('查看余额、有效订阅和今日用量。', 'View balance, active subscriptions and today’s usage.') },
      ],
      sections: [
        {
          id: 'key-info-usage', title: l('密钥用量与额度', 'Key usage and quota'),
          endpoint: { method: 'GET', path: '/v1/usage', auth: 'apiKey' },
          paragraphs: [l('响应按当前密钥汇总用量。设置了总额度或用量限额的密钥返回 quota_limited，其他密钥返回 unrestricted。可用字段随密钥和分组配置变化。', 'The response summarizes usage for this API key. Keys with a quota or usage limits return quota_limited. Other keys return unrestricted. Available fields depend on the key and group.')],
          fields: [
            { name: 'days', type: 'integer', description: l('请求最近 1–90 天的 daily_usage 序列。', 'Request daily_usage for the last 1–90 days.') },
            { name: 'start_date / end_date', type: 'YYYY-MM-DD', description: l('限制 model_stats 的日期范围，默认最近 30 天。', 'Limit the date range for model_stats. Defaults to the last 30 days.') },
          ],
          examples: getExamples(origin, '/v1/usage?days=7'),
        },
        {
          id: 'key-info-billing', title: l('分组与计费倍率', 'Group and billing rates'),
          endpoint: { method: 'GET', path: '/v1/sub2api/billing', auth: 'apiKey' },
          paragraphs: [l('查询当前密钥绑定分组的倍率。include=group 可附带分组名称和描述。', 'Read the rates for the group bound to the key. Add include=group for the group’s display name and description.')],
          fields: [
            { name: 'group_rate_multiplier', type: 'number', description: l('分组的基础倍率。', 'Base group rate.') },
            { name: 'user_rate_multiplier', type: 'number', description: l('如果配置了个人倍率，返回该值。', 'Personal rate, when configured.') },
            { name: 'effective_rate_multiplier', type: 'number', description: l('查询时的有效倍率，包含当时适用的高峰倍率。', 'Rate at the time of the lookup, including any applicable peak multiplier.') },
          ],
          examples: getExamples(origin, '/v1/sub2api/billing?include=group'),
        },
        {
          id: 'key-info-account', title: l('账号余额、订阅与今日用量', 'Account balance, subscriptions and today’s usage'),
          endpoint: { method: 'GET', path: '/v1/sub2api/account', auth: 'apiKey' },
          paragraphs: [l('该接口按密钥所属账号汇总。用 timezone 指定统计日，例如 Asia/Shanghai。某一项暂时不可用时，响应的 partial 会列出缺少的字段。', 'This endpoint summarizes the key owner’s account. Set timezone to choose the reporting day, for example Asia/Shanghai. When a section is unavailable, partial lists the omitted fields.')],
          fields: [
            { name: 'balance', type: 'object', description: l('钱包余额 wallet、冻结金额 frozen 和货币单位 unit。', 'Wallet balance, frozen amount and currency unit.') },
            { name: 'subscriptions', type: 'array', description: l('有效订阅及其分组、到期时间和剩余额度。', 'Active subscriptions with group, expiration and remaining quota.') },
            { name: 'today', type: 'object', description: l('指定时区中的账号当日用量。', 'Account usage for the current day in the selected timezone.') },
          ],
          examples: getExamples(origin, '/v1/sub2api/account?timezone=Asia%2FShanghai'),
        },
      ],
    },
    {
      id: 'manage-keys', category: 'account', title: l('管理 API 密钥（控制台接口）', 'Manage API keys (console API)'),
      description: l('用登录令牌列出、创建、更新和删除自己账号的密钥。', 'Use a login token to list, create, update and delete keys in your account.'),
      quickActions: [
        { kind: 'manageKeys', variant: 'primary', label: l('打开 API 密钥', 'Open API keys'), unauthenticatedLabel: l('登录后管理密钥', 'Sign in to manage keys') },
        { kind: 'doc', variant: 'secondary', page: 'key-self-service', label: l('用密钥自助查询', 'Key self-service API') },
      ],
      sections: [
        {
          id: 'console-auth', title: l('登录令牌与响应格式', 'Login token and response format'),
          paragraphs: [l('控制台接口使用登录返回的 access_token，放入 Authorization: Bearer 请求头。用 refresh_token 调用 POST /api/v1/auth/refresh 可续期。请像保护账号密码一样保护登录令牌。', 'Send the access_token returned by sign-in in the Authorization: Bearer header. Use the refresh_token with POST /api/v1/auth/refresh to renew it. Protect login tokens as you would account credentials.'), l('成功响应包含 code: 0、message 与 data；出错时结合 HTTP 状态、message 和可选的 reason 字段处理。列表的 data 包含 items、total、page、page_size、pages。', 'A successful response has code: 0, message and data. On errors, read the HTTP status, message and optional reason. List data contains items, total, page, page_size and pages.')],
          examples: {
            shell: `# ${l('用 refresh_token 续期', 'Renew with the refresh token')}
curl "${consoleBase}/auth/refresh" \\
  -H "Content-Type: application/json" \\
  -d '{"refresh_token":"YOUR_REFRESH_TOKEN"}'`,
          },
        },
        {
          id: 'console-list', title: l('查看密钥', 'List and read keys'),
          endpoint: { method: 'GET', path: '/api/v1/keys', auth: 'session' },
          fields: [
            { name: 'GET /api/v1/keys', type: l('列表', 'list'), description: l('支持 page、page_size、sort_by、sort_order、search、status 和 group_id。', 'Supports page, page_size, sort_by, sort_order, search, status and group_id.') },
            { name: 'GET /api/v1/keys/:id', type: l('单个', 'one'), description: l('查询当前账号的单把密钥。返回对象的 key 字段是敏感值。', 'Read a single key owned by the account. The returned key field is sensitive.') },
            { name: 'GET /api/v1/user/api-keys/:id/usage', type: l('用量', 'usage'), description: l('查询单把密钥的用量。路径末尾加 /daily 可取按日统计。', 'Read usage for a single key. Append /daily for the daily series.') },
          ],
          examples: {
            curl: `curl "${consoleBase}/keys?page=1&page_size=20&status=active" \\
  -H "Authorization: Bearer $ACCESS_TOKEN"`,
            json: JSON.stringify({ code: 0, message: 'success', data: { items: [{ id: 12, name: 'ci-bot', key: 'YOUR_API_KEY', group_id: 3, status: 'active', quota: 20, quota_used: 3.2, expires_at: null }], total: 1, page: 1, page_size: 20, pages: 1 } }, null, 2),
          },
        },
        {
          id: 'console-create', title: l('创建密钥', 'Create a key'),
          endpoint: { method: 'POST', path: '/api/v1/keys', auth: 'session' },
          paragraphs: [l('先查询可用分组，把示例中的 group_id 换成可绑定的分组 ID。创建成功后妥善保存 data.key。重试同一次创建时，复用原 Idempotency-Key 和请求体。', 'List available groups and replace the example group_id with one you can use. Store data.key securely after creation. When retrying the same create request, reuse its Idempotency-Key and body.')],
          fields: [
            { name: 'name', type: 'string', required: true, description: l('便于识别用途的名称。', 'A name that identifies what the key is for.') },
            { name: 'group_id', type: 'integer', description: l('选用的分组 ID。', 'ID of the selected group.') },
            { name: 'routing_group_ids', type: 'integer[]', description: l('配置路由时所选分组的 ID。', 'Group IDs selected for routing.') },
            { name: 'quota', type: 'number', description: l('总额上限（美元），0 表示不限。', 'Total spend cap in USD. Zero means unlimited.') },
            { name: 'expires_in_days', type: 'integer', description: l('可选有效天数，必须为正整数。', 'Optional lifetime in days, as a positive integer.') },
            { name: 'rate_limit_5h / rate_limit_1d / rate_limit_7d', type: 'number', description: l('各时间窗口内的用量金额上限，0 表示不限。', 'Spend caps for each window. Zero means unlimited.') },
          ],
          examples: sessionCreateExamples(consoleBase, '/keys', { name: 'ci-bot', group_id: 3, quota: 20 }),
        },
        {
          id: 'console-update', title: l('更新、停用与删除', 'Update, disable and delete'),
          endpoint: { method: 'PUT', path: '/api/v1/keys/:id', auth: 'session' },
          paragraphs: [l('PUT 可调整分组、用量上限及 IP 白名单或黑名单。要停用密钥可设置 status: inactive。更换密钥时，先创建新密钥并切换客户端，再删除旧密钥。', 'PUT can change the group, spend caps and IP allowlist or denylist. Set status to inactive to disable a key. To replace a key, create a new one, switch clients over, then delete the old one.')],
          fields: [
            { name: 'expires_at', type: 'RFC 3339', description: l('设置到期时间。发送空字符串可清除到期时间。', 'Set an expiration timestamp. Send an empty string to clear it.') },
            { name: 'DELETE /api/v1/keys/:id', type: l('删除', 'delete'), description: l('删除当前账号的指定密钥。', 'Delete the specified key owned by this account.') },
          ],
          examples: { curl: `curl -X PUT "${consoleBase}/keys/42" \\
  -H "Authorization: Bearer $ACCESS_TOKEN" \\
  -H "Content-Type: application/json" \\
  -d '{"quota":50}'` },
        },
        {
          id: 'console-groups', title: l('可用分组与倍率', 'Groups and rates'),
          endpoint: { method: 'GET', path: '/api/v1/groups/available', auth: 'session' },
          fields: [
            { name: 'GET /api/v1/groups/available', type: l('分组', 'groups'), description: l('列出当前账号可以绑定的分组。', 'List groups the current account can use.') },
            { name: 'GET /api/v1/groups/rates', type: l('个人倍率', 'personal rates'), description: l('按分组 ID 返回已配置的个人倍率。', 'Return configured personal rates by group ID.') },
          ],
          examples: { curl: `curl "${consoleBase}/groups/available" \\
  -H "Authorization: Bearer $ACCESS_TOKEN"` },
        },
      ],
    },
    {
      id: 'chat-completions', category: 'reference', title: 'Chat Completions', description: 'POST /v1/chat/completions', sections: [
        { id: 'chat-request', title: l('请求参数', 'Request parameters'), endpoint: { method: 'POST', path: '/v1/chat/completions', auth: 'apiKey' }, fields: [commonModel, { name: 'messages', type: 'array', required: true, description: l('按顺序提供 role 与 content；多轮请求携带应用需要保留的历史。', 'Provide ordered role/content messages, including the history your application needs.') }, streamField, { name: 'tools', type: 'array', description: l('模型支持的函数工具定义；实际支持范围由模型与上游决定。', 'Function tool definitions supported by the model and upstream.') }], examples: requestExamples(origin, '/v1/chat/completions', textRequest) },
        { id: 'chat-result', title: l('返回结构', 'Response structure'), paragraphs: [l('非流式读取 choices[].message；函数调用读取 tool_calls。流式读取 choices[].delta，并处理错误帧与结束标记。支持的可选字段以对应模型和上游协议为准。', 'Read choices[].message for non-streaming results and tool_calls for functions. For streams, consume choices[].delta, error frames, and completion markers. Optional fields depend on the model and provider protocol.')] },
      ],
    },
    {
      id: 'responses', category: 'reference', title: 'Responses', description: 'POST /v1/responses', sections: [
        { id: 'responses-request', title: l('请求参数', 'Request parameters'), endpoint: { method: 'POST', path: '/v1/responses', auth: 'apiKey' }, fields: [commonModel, { name: 'input', type: 'string | array', required: true, description: l('文本输入或 Responses 输入项目。', 'Text input or Responses input items.') }, streamField, { name: 'previous_response_id', type: 'string', description: l('仅在对应上游支持并保留同一上下文时使用；切换上游账号可能无法继续旧响应。', 'Use only when the provider supports continuing that context. Switching provider accounts can make an older response unavailable.') }], examples: requestExamples(origin, '/v1/responses', responseRequest) },
        { id: 'responses-result', title: l('返回结构', 'Response structure'), paragraphs: [l('非流式结果读取 output 项目及其中的 content。流式关注 response.output_text.delta、工具事件及 response.completed / response.failed 终态。', 'Read output items and their content in non-streaming responses. In streams, handle response.output_text.delta, tool events, and response.completed / response.failed terminal states.')] },
      ],
    },
    {
      id: 'messages', category: 'reference', title: 'Anthropic Messages', description: 'POST /v1/messages', sections: [
        { id: 'messages-request', title: l('请求参数', 'Request parameters'), endpoint: { method: 'POST', path: '/v1/messages', auth: 'apiKey' }, fields: [commonModel, { name: 'max_tokens', type: 'integer', required: true, description: l('输出 Token 上限，范围由模型和上游决定。', 'Output token limit, subject to model and provider limits.') }, { name: 'messages', type: 'array', required: true, description: l('按 Anthropic 格式提供 user / assistant 消息及内容块。', 'Anthropic-format user / assistant messages and content blocks.') }, { name: 'system', type: 'string | array', description: l('顶层系统提示；缓存控制可附在受支持的内容块中。', 'Top-level system prompt; supported content blocks may carry cache controls.') }, streamField], examples: requestExamples(origin, '/v1/messages', messageRequest, true) },
        { id: 'messages-result', title: l('返回结构', 'Response structure'), paragraphs: [l('非流式结果读取 content 数组。流式依序处理 message_start、content_block_*、message_delta 和 message_stop，并始终处理 error 事件。usage 的输入与缓存分类应按原始字段读取。', 'Read the content array for non-streaming responses. Stream consumers handle message_start, content_block_*, message_delta, message_stop, and error events. Preserve input and cache usage categories as returned.')] },
      ],
    },
    {
      id: 'deepseek-search', category: 'reference', title: l('网页搜索 Search', 'Web search'), description: 'POST /v1/tools/search', sections: [
        { id: 'search-access', title: l('直接调用', 'Direct access'), endpoint: { method: 'POST', path: '/v1/tools/search', auth: 'apiKey' }, note: deepseekToolAccess, paragraphs: [l('无需 model、messages、tools 或 stream。使用本站 Bearer 密钥，官方 JSON 字段直接透传；仍受余额、密钥权限、并发和上游限制。', 'No model, messages, tools, or stream field is required. Use a site Bearer key; official JSON fields are forwarded. Balance, key permissions, concurrency, and upstream limits still apply.')], examples: requestExamples(origin, '/v1/tools/search', { query: 'DeepSeek search API', count: 5, need_content: false }) },
        { id: 'search-parameters', title: l('官方参数', 'Official parameters'), fields: [
          { name: 'query', type: 'string', required: true, description: l('1–128 个 Unicode 字符，不能全为空白。支持 site:、-site:、精确短语、lang:、after:、before: 等官方搜索语法。', '1–128 Unicode characters, not all whitespace. Supports official syntax such as site:, -site:, exact phrases, lang:, after:, and before:.') },
          { name: 'count', type: 'integer', description: l('1–50，默认 10。', '1–50, default 10.') },
          { name: 'ori_question', type: 'string | null', description: l('可选原始问题，1–128 字符；null 视为未提供。', 'Optional original question, 1–128 characters; null is treated as absent.') },
          { name: 'localization', type: 'string', description: l('用于本地化的 IP 字符串，默认空字符串。', 'IP string for localization; defaults to an empty string.') },
          { name: 'need_content', type: 'boolean', description: l('默认 false；true 时请求网页正文。', 'Defaults to false; true requests webpage content.') },
        ] },
        { id: 'search-response', title: l('结果与计费', 'Results and billing'), paragraphs: [l('响应 results 数组保留官方字段：rerank_score、title、url、snippet、summary、content、site_name、site_icon、date、authority。具体可空字段和结果数量由官方返回决定。', 'The results array preserves official fields: rerank_score, title, url, snippet, summary, content, site_name, site_icon, date, and authority. Nullable fields and actual result counts follow the provider response.'), l('HTTP 200 且 results 非空才计一次成功工具费，无模型 Token 消费；失败或空结果不收费。实际单价为本站配置的基准价乘以分组或用户生效倍率（分组开启工具独立倍率时按独立倍率计算，不含高峰倍率），最终扣费可在控制台的用量记录里查看。', 'A successful tool fee is counted only for HTTP 200 with nonempty results, with no model tokens; failed or empty results are not billed. The effective unit price is the site-configured base price multiplied by the effective group or user multiplier (or the group’s independent tool multiplier when enabled, excluding peak rate); check Usage for finalized charges.')], links: [{ label: l('DeepSeek 官方搜索文档', 'Official DeepSeek search guide'), href: l('https://api-docs.deepseek.com/zh-cn/guides/search/', 'https://api-docs.deepseek.com/guides/search/') }] },
      ],
    },
    {
      id: 'deepseek-fetch', category: 'reference', title: l('网页抓取 Fetch', 'Web fetch'), description: 'POST /v1/tools/fetch', sections: [
        { id: 'fetch-access', title: l('直接抓取正文', 'Fetch page content directly'), endpoint: { method: 'POST', path: '/v1/tools/fetch', auth: 'apiKey' }, paragraphs: [l('入口分组与鉴权要求和 Search 相同。发送网页 URL 即可，不需要让模型先生成 web_fetch 工具调用。', 'Entry-group and authentication requirements match Search. Send a webpage URL directly; a model-generated web_fetch call is unnecessary.')], examples: requestExamples(origin, '/v1/tools/fetch', { url: 'https://api-docs.deepseek.com/zh-cn/guides/search/' }) },
        { id: 'fetch-parameters', title: l('官方参数', 'Official parameters'), fields: [{ name: 'url', type: 'string', required: true, description: l('非空，最长 8192 字符；必须是带主机名的 HTTP / HTTPS URL，不能包含用户名和密码。', 'Nonempty, at most 8192 characters. Must be an HTTP/HTTPS URL with a host and without username/password credentials.') }] },
        { id: 'fetch-response', title: l('结果与计费', 'Results and billing'), examples: { json: JSON.stringify({ title: 'Example page', content: '# Example\n\nPage content in Markdown.' }, null, 2) }, paragraphs: [l('官方响应为 title 与 Markdown content，不保证包含 url 字段。HTTP 200 且 content 非空才计一次成功工具费，无模型 Token 消费。Fetch 支持按分组单独配置基准价（留空默认继承 Search 基准价），并叠加分组或用户生效倍率（或工具独立倍率，不含高峰倍率）。', 'The official response contains title and Markdown content; it does not promise a url field. A successful call fee is counted only for HTTP 200 and nonempty content, with no model tokens. Fetch supports an independent per-group base price (inheriting the Search base price when unset) multiplied by the effective group or user multiplier (or the independent tool multiplier, excluding peak rate).'), l('独立 API 返回的正文与模型内工具的结果长度限制不同。网页可达性与反爬限制由上游和目标站点决定；工具可用不保证每个 URL 都能抓取。', 'The direct API and the model-hosted tool have different content-length handling. Provider reachability and target-site restrictions still apply; tool availability does not guarantee every URL can be fetched.')], links: [{ label: l('DeepSeek 官方 Fetch API', 'Official DeepSeek Fetch API'), href: l('https://api-docs.deepseek.com/zh-cn/api/fetch/', 'https://api-docs.deepseek.com/api/fetch/') }] },
      ],
    },
    {
      id: 'deepseek-asr', category: 'reference', title: l('语音识别 ASR', 'Speech recognition ASR'), description: 'POST /v1/tools/asr', sections: [
        { id: 'asr-access', title: l('接入条件', 'Access requirements'), endpoint: { method: 'POST', path: '/v1/tools/asr', auth: 'apiKey' }, note: deepseekToolAccess, paragraphs: [l('使用本站 Authorization: Bearer 密钥发送 multipart/form-data。无需 model、messages 或语种参数；本接口不支持流式识别。余额、密钥权限、并发和上游限制仍然适用。', 'Send multipart/form-data with your site Authorization: Bearer key. No model, messages, or language parameter is needed; streaming recognition is not supported. Balance, key permissions, concurrency, and upstream limits still apply.')] },
        { id: 'asr-parameters', title: l('请求参数', 'Request parameters'), fields: [
          { name: 'file', type: 'file (multipart/form-data)', required: true, description: l('音频文件，只接受 16 位 PCM WAV 或 Ogg Opus；最大 8 MiB，最长 120 秒，上传须在 10 分钟内完成。双声道只识别左声道。', 'Audio file: 16-bit PCM WAV or Ogg Opus only. Maximum 8 MiB and 120 seconds; complete the upload within 10 minutes. Only the left channel of stereo audio is recognized.') },
        ], examples: multipartToolExamples(origin, '/v1/tools/asr', 'audio.wav', 'audio/wav') },
        { id: 'asr-response', title: l('响应结构', 'Response structure'), paragraphs: [l('成功后一次返回 JSON：request_id 用于关联请求，text 是识别文本，duration_ms 是音频时长（毫秒）。', 'A successful request returns one JSON object: request_id identifies the request, text is the transcript, and duration_ms is audio duration in milliseconds.')], examples: { json: JSON.stringify({ request_id: 'asr-example', text: l('上海今天天气怎么样？', 'What is the weather in Shanghai today?'), duration_ms: 3200 }, null, 2) } },
        { id: 'asr-errors', title: l('常见错误', 'Common errors'), fields: [
          { name: '400', type: 'HTTP', description: l('缺少 file、音频格式不对或请求无效；先核对编码，不要仅修改扩展名。', 'Missing file, unsupported audio format, or invalid request. Check the encoding rather than just changing the extension.') },
          { name: '408 / 413', type: 'HTTP', description: l('上传超时 / 文件超过 8 MiB；压缩或切分后重新上传。', 'Upload timed out / file exceeds 8 MiB. Compress or split the audio before uploading again.') },
          { name: '429', type: 'HTTP', description: l('并发超限；官方每账号最多同时 50 个请求，本站还受用户与密钥并发限制。', 'Concurrency limit reached. The provider allows up to 50 simultaneous requests per account; site user and key limits also apply.') },
          { name: '503 / 504', type: 'HTTP', description: l('上游暂不可用 / 处理超时；适当退避后重试。', 'Provider temporarily unavailable / processing timed out. Back off before retrying.') },
        ] },
        { id: 'asr-billing', title: l('计费与限制', 'Billing and limits'), paragraphs: [l('按音频时长计费，精确到秒，向上取整；不足 1 秒按 1 秒，例如 duration_ms=3200 按 4 秒计。每小时基准价以本站及分组配置为准，实际扣费默认叠加分组或用户生效倍率（开启工具独立倍率时按独立倍率计算，不含高峰倍率）。', 'Billing uses audio duration rounded up to whole seconds, with a minimum of one second; duration_ms=3200 is billed as 4 seconds. The hourly base price follows this site’s and group’s configuration, multiplied by the effective group or user multiplier by default (or the independent tool multiplier when enabled, excluding peak rate).'), l('不要发送 stream 或语种参数。长音频先切分，双声道中右声道的内容不会被识别。', 'Do not send stream or a language parameter. Split long audio first; speech in the right stereo channel is not recognized.')], links: [{ label: l('DeepSeek 官方 ASR 文档', 'Official DeepSeek ASR guide'), href: l('https://api-docs.deepseek.com/zh-cn/guides/asr/', 'https://api-docs.deepseek.com/guides/asr/') }] },
      ],
    },
    {
      id: 'deepseek-tts', category: 'reference', title: l('语音合成 TTS', 'Speech synthesis TTS'), description: 'POST /v1/tools/tts', sections: [
        { id: 'tts-access', title: l('接入条件', 'Access requirements'), endpoint: { method: 'POST', path: '/v1/tools/tts', auth: 'apiKey' }, note: deepseekToolAccess, paragraphs: [l('使用本站 Authorization: Bearer 密钥发送 JSON，文本一次提交，音频边合成边返回。这是 HTTP 整段合成，不是 SSE，也不需要 model。', 'Send JSON with your site Authorization: Bearer key. Submit the full text once; audio is returned as it is synthesized. This is whole-text HTTP synthesis, not SSE, and needs no model.')] },
        { id: 'tts-parameters', title: l('请求参数', 'Request parameters'), fields: [
          { name: 'text', type: 'string', required: true, description: l('非空、可朗读的文本，最多 10,000 个计费字符；整个 JSON 请求体最大 64 KiB。', 'Nonempty, speakable text, at most 10,000 billable characters. The entire JSON body must not exceed 64 KiB.') },
          { name: 'voice_id', type: 'string', description: l('stella：默认女声；tide：男声。', 'stella: default female voice; tide: male voice.') },
          { name: 'format', type: 'string', description: l('wav（默认）或 pcm；单次最多输出 30 分钟音频。', 'wav (default) or pcm; up to 30 minutes of output audio per request.') },
          { name: 'filter_markdown', type: 'boolean', description: l('默认 true，过滤 Markdown 标记以便朗读。', 'Defaults to true; filters Markdown markup for speech.') },
        ], examples: {
          curl: `curl --fail-with-body --no-buffer ${origin}/v1/tools/tts \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(ttsRequest)}' \\\n  --output speech.wav`,
          python: `import os\nimport requests\n\nwith requests.post(\n    "${origin}/v1/tools/tts",\n    headers={"Authorization": "Bearer " + os.environ["API_KEY"]},\n    json=${JSON.stringify(ttsRequest).replace(/\btrue\b/g, 'True')},\n    stream=True,\n    timeout=1800,\n) as response:\n    response.raise_for_status()\n    with open("speech.wav", "wb") as audio:\n        for chunk in response.iter_content(chunk_size=8192):\n            audio.write(chunk)`,
          node: `import { createWriteStream } from "node:fs";\nimport { Readable } from "node:stream";\nimport { pipeline } from "node:stream/promises";\n\nconst response = await fetch("${origin}/v1/tools/tts", {\n  method: "POST",\n  headers: {\n    Authorization: \x60Bearer \x24{process.env.API_KEY}\x60,\n    "Content-Type": "application/json",\n  },\n  body: JSON.stringify(${JSON.stringify(ttsRequest, null, 2)}),\n});\nif (!response.ok) throw new Error(\x60HTTP \x24{response.status}\x60);\nif (!response.body) throw new Error("Missing audio body");\nawait pipeline(Readable.fromWeb(response.body), createWriteStream("speech.wav"));`,
        } },
        { id: 'tts-response', title: l('音频响应', 'Audio response'), paragraphs: [l('响应体直接是音频，不是 JSON，也不包含音频 URL。wav 的 Content-Type 为 audio/wav；pcm 是 24 kHz、16 位、单声道原始 PCM，播放时要显式设置这些参数。', 'The response body is audio, not JSON or an audio URL. wav uses Content-Type: audio/wav; pcm is raw 24 kHz, 16-bit, mono PCM, so set those parameters explicitly for playback.'), l('持续读取响应并写入文件，不要等整段生成完才开始接收。音频开始返回后合成仍可能失败并中途断开，响应提前中断必须当作失败；丢弃不完整文件，不要仅凭 HTTP 200 判断成功。示例让下载错误继续抛出，请在应用中处理并清理半成品。', 'Keep reading the response and writing it to a file without waiting for synthesis to finish. Synthesis may fail after audio starts and terminate the response early. Treat an interrupted response as a failure, discard the partial file, and do not assume HTTP 200 means success. The examples let download errors propagate; handle them and clean up partial files in your application.')], note: l('本站暂不支持 WebSocket 流式合成，请用上述 HTTP 整段合成。', 'This site does not support WebSocket streaming synthesis yet. Use the whole-text HTTP synthesis above.') },
        { id: 'tts-errors', title: l('常见错误', 'Common errors'), fields: [
          { name: '400', type: 'HTTP', description: l('没有可朗读文本、参数无效或内容审核不通过（Content Exists Risk）；调整文本后再提交。', 'No speakable text, invalid parameters, or content moderation rejection (Content Exists Risk). Adjust the text before resubmitting.') },
          { name: '429', type: 'HTTP', description: l('并发超限，降低并发并退避重试。', 'Concurrency limit reached. Reduce concurrency and back off before retrying.') },
          { name: '503 / 504', type: 'HTTP', description: l('上游暂不可用 / 合成超时。音频返回后的失败也可能表现为连接中断。', 'Provider unavailable / synthesis timed out. Failures after audio starts may appear as a disconnected response.') },
        ] },
        { id: 'tts-billing', title: l('计费与限制', 'Billing and limits'), paragraphs: [l('按请求 text 的计费字符数计费：汉字算 2 个字符，其余字符（英文字母、数字、空格等）算 1 个。例如“你好 A”计 6 个字符。即使过滤 Markdown，也按请求文本计。每百万字符基准价以本站及分组配置为准，实际扣费默认叠加分组或用户生效倍率（开启工具独立倍率时按独立倍率计算，不含高峰倍率）。', 'Billing counts characters in the request text: each Chinese character counts as 2; every other character (letters, digits, spaces, etc.) counts as 1. For example, “你好 A” counts as 6. Billing uses the request text even when Markdown filtering is enabled. The base price per million characters follows this site’s and group’s configuration, multiplied by the effective group or user multiplier by default (or the independent tool multiplier when enabled, excluding peak rate).'), l('单次请求须同时满足 10,000 个计费字符、64 KiB 请求体与 30 分钟输出音频限制。需要分段发送文本时，可在分组启用对应功能后连接同一路径的 WebSocket。', 'Each request must fit all three limits: 10,000 billable characters, a 64 KiB request body, and 30 minutes of output audio. For text sent in chunks, connect to the same path over WebSocket when that capability is enabled for the group.')], links: [{ label: l('DeepSeek 官方 TTS 文档', 'Official DeepSeek TTS guide'), href: l('https://api-docs.deepseek.com/zh-cn/guides/tts/', 'https://api-docs.deepseek.com/guides/tts/') }] },
      ],
    },
    {
      id: 'deepseek-ocr', category: 'reference', title: l('文档识别 OCR', 'Document recognition OCR'), description: 'POST /v1/tools/ocr', sections: [
        { id: 'ocr-access', title: l('接入条件', 'Access requirements'), endpoint: { method: 'POST', path: '/v1/tools/ocr', auth: 'apiKey' }, note: deepseekToolAccess, paragraphs: [l('使用本站 Authorization: Bearer 密钥发送 multipart/form-data。只发送 file 与 purpose 两个字段，不需要 model、messages 或 stream，也不能附带其他字段。', 'Send multipart/form-data with your site Authorization: Bearer key. Send only file and purpose: no model, messages, stream, or other fields.')] },
        { id: 'ocr-parameters', title: l('请求参数', 'Request parameters'), fields: [
          { name: 'file', type: 'file (multipart/form-data)', required: true, description: l('PDF、Word、PowerPoint 最大 100 MiB，图片最大 64 MiB。上游还会限制页数与文件格式。', 'PDF, Word or PowerPoint up to 100 MiB, or images up to 64 MiB. Upstream applies its own page and format limits.') },
          { name: 'purpose', type: 'string', required: true, description: l('text_recognition：文本识别；rich_layout_recognition：包含版面与坐标的识别。两个字段都必填；额外字段会返回 400。', 'text_recognition for text; rich_layout_recognition for layout and coordinates. Both fields are required; extra fields return 400.') },
        ], examples: multipartToolExamples(origin, '/v1/tools/ocr', 'document.pdf', 'application/pdf', { purpose: 'text_recognition' }) },
        { id: 'ocr-response', title: l('读取识别结果', 'Read the recognition result'), paragraphs: [l('网关读取完整的上游响应后返回 JSON。解析时检查 HTTP 状态和响应体的 error 字段。', 'The gateway buffers the upstream response before returning JSON. Check both the HTTP status and the error field in the body.'), l('成功结果的 page_count 是识别成功的页数，pages[] 按 index 返回内容，finish_reason 描述该页结束原因。usage 保留上游用量字段，最终扣费以本站使用记录为准。', 'On success, page_count is the number of successfully recognized pages; pages[] contains indexed content and a finish_reason per page. usage preserves provider usage fields; finalized charges appear in this site’s usage records.')], examples: { json: JSON.stringify({ id: 'ocr-example', object: 'ocr.result', created: 1700000000, purpose: 'text_recognition', page_count: 2, pages: [{ index: 0, text: l('第一页内容', 'First page'), finish_reason: 'stop' }, { index: 1, text: l('第二页内容', 'Second page'), finish_reason: 'stop' }], usage: {} }, null, 2) } },
        { id: 'ocr-layout', title: l('版面坐标标记', 'Layout coordinate markers'), paragraphs: [l('rich_layout_recognition 的文本可能带有 <｜ref｜> 与 <｜box｜> 标记，用来关联文字与边界框。坐标按 0–1000 归一化，不是原图像素；映射回原图时按图片宽高换算。纯文本用途请选择 text_recognition。', 'rich_layout_recognition text may contain <｜ref｜> and <｜box｜> markers linking text to bounding boxes. Coordinates are normalized to 0–1000 rather than source pixels; scale them by the image width and height. Choose text_recognition when you only need text.')] },
        { id: 'ocr-errors', title: l('错误响应', 'Error responses'), note: l('如果响应体包含 error，请读取其中的 message 并按实际返回值处理。', 'If the response body contains error, read its message and handle the returned error.'), examples: { json: JSON.stringify({ error: { message: 'Recognition timed out', type: 'UPSTREAM_ERROR_TYPE', param: null, code: 'UPSTREAM_ERROR_CODE' } }, null, 2) }, fields: [
          { name: '400 / 413', type: 'HTTP (upload)', description: l('参数缺失、格式不支持或带了额外字段 / 文件过大。', 'Missing fields, unsupported format, or extra fields / file too large.') },
          { name: '402', type: 'HTTP (upload)', description: l('余额不足；核对本站余额与上游返回的错误信息。', 'Insufficient balance. Check your site balance and the returned error message.') },
          { name: '408 / 504', type: 'HTTP (upload)', description: l('上传或处理超时，结合错误正文排查。', 'Upload or processing timeout. Read the error body for details.') },
          { name: '429', type: 'HTTP (upload)', description: l('并发超限；官方每账号最多同时 15 个识别，本站并发限制也适用。', 'Concurrency limit reached. The provider allows up to 15 recognitions per account; site limits also apply.') },
          { name: '500 / 503', type: 'HTTP (upload)', description: l('上游内部错误 / 暂不可用，退避后重试。', 'Provider internal error / temporary unavailability. Back off before retrying.') },
        ] },
        { id: 'ocr-billing', title: l('计费与限制', 'Billing and limits'), paragraphs: [l('按上游报告的成功识别页数计量，最终扣费见用量记录。每千页基准价以本站及分组配置为准，实际扣费默认叠加分组或用户生效倍率（开启工具独立倍率时按独立倍率计算，不含高峰倍率）。', 'Metering uses the recognized page count reported by upstream. Check Usage records for the final charge. The base price per 1,000 pages follows this site’s and group’s configuration, multiplied by the effective group or user multiplier by default (or the independent tool multiplier when enabled, excluding peak rate).'), l('客户端断开不会取消识别：文件接收完成后识别继续执行，完成的照常计费。上传后不要把关闭页面当作取消，也不要盲目重试同一文件以免重复识别。', 'A client disconnect does not cancel recognition: once the file has been received, recognition continues and completed work remains billable. Closing the page is not cancellation; do not blindly retry the same file and create duplicate recognition work.')], links: [{ label: l('DeepSeek 官方 OCR 文档', 'Official DeepSeek OCR guide'), href: l('https://api-docs.deepseek.com/zh-cn/guides/ocr/', 'https://api-docs.deepseek.com/guides/ocr/') }] },
      ],
    },
  ]
}
