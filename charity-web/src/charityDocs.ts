import type { DocsPage } from '@docs/types'
import { buildIntegrationSnippet, personalKeyPlaceholder as exampleKey } from './utils'

export const legacySections = {
  scope: 'quick-start#scope',
  quickstart: 'quick-start#quickstart',
  chat: 'chat-completions#chat',
  responses: 'responses#responses',
  protocols: 'protocols#protocols',
  models: 'models#models',
  limits: 'limits#limits'
}

const modelId = 'YOUR_MODEL_ID'
const chooseModel = '将 YOUR_MODEL_ID 替换为用本组专属 Key 查到的模型 ID，并确认该模型支持此接口。'
const modelApiLocation = '模型 API 仅限公网出口 IP 归属地为陕西省西安市或咸阳市的请求。'
const modelApiEgress = '使用代理、VPN 或服务器时，以实际发出请求的公网出口 IP 为准。'

export const personalKeyInstructions = [
  `${modelApiLocation}${modelApiEgress} 在外地仍可阅读使用说明。`,
  '每个 GitHub 账号在每组可领取一把专属 Key。所有分组的 Key 共用账号日额度、并发和每分钟请求上限。',
  '请保管好专属 Key，仅用于公益和技术学习。用本组 Key 请求 GET /v1/models，确认可用模型。',
  '如需换 Key，可在公益首页重置。重置后，旧 Key 立即失效。'
]

export const responsesOnlyInstructions =
  '标为「仅 Responses」的分组请使用 POST /v1/responses，并选用 Codex 或支持 OpenAI Responses 的 SDK／客户端。'

export const responsesRequestInstructions =
  '正文填写 model 和 input。函数工具把 name、description 和 parameters 写在 tools 的条目内。工具执行后，把结果作为 function_call_output 传回，并使用对应的 call_id。'

export const codexContextInstructions =
  '公益 GPT 的上下文上限为 272,000 token，推荐在 240,000 token 时自动压缩。此示例仅适用于支持 v2 远程压缩的 Codex。'

export function createCharityDocs(origin: string): DocsPage[] {
  return [
    {
      id: 'quick-start',
      category: 'start',
      title: '快速开始',
      description: '使用 GitHub 登录，按分组领取专属 Key，再调用公益模型 API。',
      stepped: true,
      sections: [
        {
          id: 'quickstart',
          title: '领取专属 Key 并查询模型',
          endpoint: { method: 'GET', path: '/v1/models', auth: 'apiKey' },
          paragraphs: [
            `在公益首页使用 GitHub 登录，选择分组并确认使用说明后领取专属 Key。将示例中的 ${exampleKey} 替换为该 Key，再运行下面的命令。`,
            '从返回的 data 列表中复制模型的 id，填入后续示例的 YOUR_MODEL_ID。切换分组时，请用该组的 Key 重新查询可用模型。',
            ...personalKeyInstructions
          ],
          examples: {
            curl: `curl "${origin}/v1/models" \\
  -H "Authorization: Bearer ${exampleKey}"`
          },
          links: [
            { label: '选择公益分组', href: '/#groups' },
            { label: 'Chat Completions 示例', page: 'chat-completions' },
            { label: 'Responses 示例', page: 'responses' }
          ]
        },
        {
          id: 'scope',
          title: '开放范围',
          paragraphs: [
            '可查询模型列表，并按分组和模型的能力使用 Chat Completions、Responses、Anthropic Messages、Gemini generateContent、Embeddings 和同步图片生成。'
          ],
          note: '账号、分组、共享总池和 IP 的额度与并发上限可在公益首页查看。',
          links: [{ label: '查看分组实时状态', href: '/#groups' }]
        }
      ]
    },
    {
      id: 'chat-completions',
      category: 'guides',
      title: 'Chat Completions',
      description: '使用 OpenAI 兼容的聊天接口发送一条消息。',
      sections: [
        {
          id: 'chat',
          title: '发送聊天请求',
          endpoint: { method: 'POST', path: '/v1/chat/completions', auth: 'apiKey' },
          paragraphs: [chooseModel],
          note: responsesOnlyInstructions,
          examples: {
            curl: `curl "${origin}/v1/chat/completions" \\
  -H "Authorization: Bearer ${exampleKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${modelId}","messages":[{"role":"user","content":"你好"}]}'`
          }
        }
      ]
    },
    {
      id: 'responses',
      category: 'guides',
      title: 'Responses',
      description: '使用 Responses 协议提交一段文本，接口是否可用取决于当前公益分组和模型。',
      sections: [
        {
          id: 'responses',
          title: '发送 Responses 请求',
          endpoint: { method: 'POST', path: '/v1/responses', auth: 'apiKey' },
          paragraphs: [
            chooseModel,
            responsesOnlyInstructions,
            responsesRequestInstructions,
            '公益 GPT 续聊时，请把本轮消息连同相关历史或压缩结果一起放入 input。'
          ],
          examples: {
            curl: buildIntegrationSnippet('curl', origin, exampleKey, modelId, true),
            python: buildIntegrationSnippet('python', origin, exampleKey, modelId, true)
          }
        },
        {
          id: 'codex',
          title: '用 Codex CLI 接入',
          paragraphs: [
            `将 ${exampleKey} 和 YOUR_MODEL_ID 替换为该分组的专属 Key 和可用模型 ID，再在 Bash 等兼容的终端运行。`,
            '命令为本次启动指定 Responses 供应商，并通过 HTTP 请求接收流式响应。使用 Cherry Studio 等其他客户端时，请选择支持 OpenAI Responses 的供应商配置。',
            codexContextInstructions
          ],
          examples: {
            shell: buildIntegrationSnippet('codex', origin, exampleKey, modelId, true)
          }
        }
      ]
    },
    {
      id: 'embeddings',
      category: 'guides',
      title: 'Embeddings',
      description: '将一段文本转换成向量。',
      sections: [
        {
          id: 'embeddings',
          title: '生成文本向量',
          endpoint: { method: 'POST', path: '/v1/embeddings', auth: 'apiKey' },
          paragraphs: [chooseModel],
          examples: {
            curl: `curl "${origin}/v1/embeddings" \\
  -H "Authorization: Bearer ${exampleKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${modelId}","input":"公益 API"}'`
          }
        }
      ]
    },
    {
      id: 'image-generation',
      category: 'media',
      title: '同步图片生成',
      description: '选择支持图片生成的公益分组和模型，提交提示词并在同一次请求中接收结果。',
      sections: [
        {
          id: 'image-generation',
          title: '生成一张图片',
          endpoint: { method: 'POST', path: '/v1/images/generations', auth: 'apiKey' },
          paragraphs: [chooseModel],
          note: '请求会等待本次生成的结果。公益入口不开放异步任务查询。',
          examples: {
            curl: `curl "${origin}/v1/images/generations" \\
  -H "Authorization: Bearer ${exampleKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${modelId}","prompt":"一朵蓝色的云"}'`
          }
        }
      ]
    },
    {
      id: 'protocols',
      category: 'integrations',
      title: 'Anthropic 与 Gemini',
      description: '按所选公益分组支持的协议，对接 Anthropic Messages 或 Gemini generateContent。',
      sections: [
        {
          id: 'protocols',
          title: '选择协议',
          paragraphs: [
            '先确认当前分组支持的接口，再用本组专属 Key 查询模型。示例需填入对应分组的 Key 和模型 ID。'
          ],
          links: [
            { label: '查看 Embeddings 示例', page: 'embeddings' },
            { label: '查看同步图片生成示例', page: 'image-generation' }
          ]
        },
        {
          id: 'anthropic-messages',
          title: 'Anthropic Messages',
          endpoint: { method: 'POST', path: '/v1/messages', auth: 'apiKey' },
          paragraphs: [chooseModel],
          examples: {
            curl: `curl "${origin}/v1/messages" \\
  -H "x-api-key: ${exampleKey}" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${modelId}","max_tokens":128,"messages":[{"role":"user","content":"你好"}]}'`
          }
        },
        {
          id: 'gemini-generate-content',
          title: 'Gemini generateContent',
          endpoint: { method: 'POST', path: '/v1beta/models/{model}:generateContent', auth: 'apiKey' },
          paragraphs: [chooseModel],
          examples: {
            curl: `curl "${origin}/v1beta/models/${modelId}:generateContent" \\
  -H "x-goog-api-key: ${exampleKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"contents":[{"parts":[{"text":"你好"}]}]}'`
          }
        }
      ]
    },
    {
      id: 'limits',
      category: 'account',
      title: '额度与排查',
      description: '查看共享额度、分组额度和 IP 限制，按错误提示恢复请求。',
      sections: [
        {
          id: 'limits',
          title: '429 额度已用完',
          paragraphs: [
            '共享额度用完时，全站各分组的累计用量已达到共享上限。共享额度组暂停接收新请求，独立额度组仍可使用各自的剩余额度。',
            '独立额度用完时，当前分组已达到自己的每日上限，该组暂停接收新请求。',
            '账号日额度用完时，该账号的所有分组 Key 都要等到额度重置后才能继续使用。',
            '如果仅当前分组用完，可到公益首页查看其他可用分组，并用该组专属 Key 重新查询模型。'
          ],
          links: [{ label: '查看公益分组与额度', href: '/#groups' }]
        },
        {
          id: 'troubleshooting',
          title: '其他常见问题',
          paragraphs: [
            '收到 400 且提示上下文过长时，先压缩历史或开一个新会话，再重试。',
            '收到 401 时，登录公益首页检查分组 Key 是否已被重置或吊销，再使用当前专属 Key。',
            `收到 403 且提示地区限制时，请检查请求的网络出口。${modelApiLocation}${modelApiEgress}`,
            '收到 403 且提示账号限制时，请在公益首页查看账号资格和封禁原因。',
            '收到其他 429 时，按错误提示查看首页的账号、分组、并发和 IP 状态。',
            '请使用文档列出的 HTTP 接入方式。异步任务、实时 API 和 WebSocket 通道的可用性不在公益服务承诺范围内。'
          ],
          links: [{ label: '查询当前 Key 的模型', page: 'quick-start', hash: 'quickstart' }]
        }
      ]
    },
    {
      id: 'models',
      category: 'reference',
      title: '模型与价格',
      description: '查看公益首页各分组当前展示的模型和额度单价。',
      sections: [
        {
          id: 'models',
          title: '分组模型价格',
          paragraphs: [
            '下表和首页均使用各分组的 Sub2API 折前 1× 单价。国产模型标人民币，Claude 和 GPT 标美元。每 ¥1 或 $1 都按 1 个额度单位累计。',
            '发送请求前，用所选分组的专属 Key 查询 GET /v1/models，确认当前可用的模型 ID。'
          ]
        }
      ]
    }
  ]
}
