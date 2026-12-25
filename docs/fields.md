# 字段参考 / Field reference

每个文件是一个 JSON 对象，**字段顺序固定**（按下表顺序；`go run ./cmd/check --fix` 会自动排好）。除标注「可省略」的字段外都必须出现；官方没有给出的值写 `null` 或 `[]`，不推算、不填 0。

格式的权威定义是 Go 包 [`model`](../model/model.go)（结构体字段顺序即标准顺序）与 [`model/validate.go`](../model/validate.go)（取值规则），套餐与词条分别在 `model/plan*.go` 与 [`model/term.go`](../model/term.go)；编辑器提示用的 [JSON Schema](../schema/) 由测试保证与之一致。

- [模型 `models/<id>.json`](#模型-modelsidjson)
- [模型厂商 `vendors/<id>.json`](#模型厂商-vendorsidjson)
- [供应商 `providers/<id>.json`](#供应商-providersidjson)
- [套餐 `plans/<id>.json`](#套餐-plansidjson)
- [词条 `terms/<id>.json`](#词条-termsidjson)
- [跨文件规则](#跨文件规则)
- [标准格式](#标准格式)

## 模型 `models/<id>.json`

公开接口 [`/v1/models`](https://modelinfo.dev/v1/models) 按应用的字段白名单输出（前四个与 OpenAI Models API 一致）；`providers`、`translations`、`sources` 是维护字段，不进入 `/v1/models`。`category`、`weights`、`price_details`、`info.lifecycle`、`snapshot_lifecycle` 在格式上可省略；其中 `category`、`weights` 本仓库的每个模型都要写（测试会检查），其余没有时省略。读取本仓库数据需要数据格式 v0.11.0 或更新的版本（`weights` 从该版本起支持）。这些可省略字段都会输出（`info.lifecycle` 随 `info`），文件里没有写的不出现在接口里。

| 字段 | 类型 | 含义与规则 |
|---|---|---|
| `id` | string | 调用接口时传的模型 ID，用模型厂商的稳定 ID。`[a-z0-9][a-z0-9._-]*`，**必须与文件名一致** |
| `object` | `"model"` | 固定值 |
| `created` | integer \| null | 发布时间，Unix 秒（发布日 UTC 0 点）。必须与 `info.release_date` 一致；未知为 `null` |
| `owned_by` | string | 模型厂商 ID，必须存在于 `vendors/`。转售平台、云托管的第三方模型不算该平台的模型 |
| `name` | string | 显示名称，按官方写法，不能为空 |
| `category` | string | 用途分类，一个模型只有一个，见 [Category](#category)。格式上可省略，本仓库的模型都要写；不写 `null` |
| `weights` | Weights | 权重是否公开及开源协议，见 [Weights](#weights)。格式上可省略，本仓库的每个模型都要写（测试会检查）；不写 `null` |
| `api.types` | string[] | 支持的接口类型，至少一项，取值见下表 |
| `api.sdk` | string[] | 可调用该模型的 SDK 包名（npm 或 PyPI，可含子路径），不重复；没有时 `[]`。同一厂商的 Python 与 Node 包名不同时两个都写，如阿里云百炼的 `dashscope`（PyPI）与 `dashscope-sdk-official`（npm）；某个包不支持该接口时不写 |
| `limits.context` | integer \| null | 上下文窗口（Token），正整数 |
| `limits.input` | integer \| null | 最大输入 Token，不能大于 `context` |
| `limits.output` | integer \| null | 最大输出 Token，不能大于 `context` |
| `modalities.input` | string[] | 输入模态，至少一项，取值见下表 |
| `modalities.output` | string[] | 输出模态，至少一项 |
| `reasoning.supported` | boolean \| null | 官方明确说明支持 / 不支持时才写 `true` / `false`，否则 `null` |
| `reasoning.efforts` | string[] | API 可传的推理强度取值（按官方写法）；只有开关或 Token 预算时 `[]` |
| `prices` | Price[] | 官方标价，见 [Price](#price)；没有公开价时 `[]` |
| `price_details` | PriceDetail[] | **可省略**。结构化详细价格，见 [PriceDetail](#pricedetail)；没有时省略，不写空数组亦可。`prices` 为 `[]` 时仍可使用 |
| `features` | string[] | 文档明确支持的功能，取值见下表；没有时 `[]` |
| `info.status` | string | `preview` 预览 · `active` 可用 · `deprecated` 已弃用：已宣布下线但仍可调用（厂商自家接口已停、但 Amazon Bedrock、Microsoft Foundry 等官方云仍可调用的也算）；没有下线公告、但官方现行模型列表和价格页都已不列；或只对新用户停用、老用户仍可调用 · `retired` 已下线：官方写明已停用，或官方接口明确返回已下线（官方云上也已停用） |
| `info.release_date` | string \| null | 发布日期 `YYYY-MM-DD`，取模型首次公开发布日（含公开预览、开放权重；只向获批客户开放的不算），只用官方明确写出的日期；只有月份时写 `null` |
| `info.knowledge_cutoff` | string \| null | 训练数据截止，按官方写法（如 `2026-06`） |
| `info.description` | string \| null | 模型简介，照录模型详情页的完整描述（多为英文），不缩写、不改写、不翻译 |
| `info.docs` | string \| null | 模型详情页网址：厂商官网专门介绍该模型的页面；没有专属页时用官网的模型列表或系列页。必须与 `sources` 第一条的 `url` 相同 |
| `info.verified_at` | string \| null | 最近一次对照官方页面核实的日期 `YYYY-MM-DD` |
| `info.lifecycle` | Lifecycle | **可省略**。弃用与下线计划，见 [Lifecycle](#lifecycle)。`status` 为 `active` 时也可以填写 `shutdown_date`（已宣布但尚未停用） |
| `providers` | Provider[] | 能调用该模型的官方接入点，见 [Provider](#provider)；没有时 `[]` |
| `aliases` | string[] | 旧 ID、带日期的快照 ID、`-latest` 等其他叫法；没有时 `[]` |
| `snapshot_lifecycle` | SnapshotLifecycle[] | **可省略**。各快照或别名的生命周期，见 [SnapshotLifecycle](#snapshotlifecycle)；不改动 `aliases` |
| `translations` | object | **可省略**。简介的译文：`{"zh": {"description": "…"}}`，语言只能是 `zh`、`en`；原文是哪种语言就不写该语言；`info.description` 为 `null` 时不能有 |
| `sources` | Source[] | 官方来源，至少一条，见 [Source](#source) |

### 枚举取值

| 字段 | 取值 |
|---|---|
| `api.types`、`providers[].endpoints` 的键 | `chat`（OpenAI Chat Completions 兼容）· `messages`（Anthropic Messages 兼容）· `responses`（OpenAI Responses 兼容）· `interactions`（Google Interactions）· `completions` · `generate` · `batch` · `realtime` · `embeddings` · `images` · `video` · `audio` · `3d` · `rerank` · `ocr` · `moderation` · `systemone`（System One 接口，不生成文本：决策模型传 `state` + 类型化 `questions`，返回各选项概率；抽取模型传 `state` + 类型化 `fields`，返回类型化取值与置信度） |
| `modalities.*` | `text` · `image` · `audio` · `video` · `document` · `embedding` · `score` · `3d` |
| `category` | `text` · `multimodal` · `image` · `video` · `speech` · `music` · `ocr` · `embedding` · `rerank` · `translation` · `moderation` · `decision` · `3d` · `world` · `embodied` |
| `weights.status` | `open` · `closed` · `unknown` |
| `features` | `tools` · `structured_output` · `streaming` · `caching` · `batch` · `web_search` · `code_execution` · `computer_use` · `fine_tuning` · `editing` · `voice_cloning` · `diarization` · `timestamps`（含义见 [Features](#features)） |
| `prices[].unit`、`price_details[].unit` | `1M_tokens` · `1M_characters` · `1M_bytes` · `image` · `second` · `minute` · `hour` · `request` · `page` |
| `price_details[].charge` | `input` · `output` · `cache_read` · `cache_write` · `session` · `request` |
| `price_details[].modality` | `text` · `audio` · `image` · `video` · `file` |
| `price_details[].service_tier` | `standard` · `batch` · `priority` · `flex` · `fast` · `ultrafast` · `realtime` · `scale` |
| `price_details[].billing_granularity` | `token` · `character` · `byte` · `second` · `minute` · `request` · `image` · `page` |

### 视频模型的音频输出

`modalities.output` 含 `video` 时，只有官方文档写明模型会**生成**声音（对白、音效、环境声、配乐，或配音译制的新语音），才同时写 `audio`；声音可以开关，或只在部分规格提供，也写。以下情况不写：

- 只保留、复制或去除原视频的声音，如放大、换人、动作迁移。
- 只把调用方提供的音频合进视频，如对口型、音频驱动的数字人。
- 声音由单独的语音合成产生，模型只负责画面，如先合成讲稿语音、再驱动数字人。
- 官方文档没有说明有无声音，或只写了可用音频作参考。

### Weights

`weights` 记录厂商官方是否公开发布过这个模型的权重，以及权重所用的协议。整个对象在格式上可省略，本仓库的每个模型都要写（测试会检查）；写出时 `status` 与 `license` 都必须出现。

| 字段 | 类型 | 含义 |
|---|---|---|
| `status` | string | `open` 开源：厂商官方发布过可下载权重 · `closed` 闭源：查过官方页面，没有对应权重 · `unknown` 未知：无法确定 |
| `license` | string \| null | 权重的协议名，写法见下文。`status` 为 `closed` 或 `unknown` 时必须为 `null`。`status` 为 `open` 但官方没有写明协议时也写 `null`，不编造协议名 |

#### 判定规则

按顺序判断，命中即停：

| 顺序 | 情况 | `status` | `license` |
|---|---|---|---|
| 1 | 厂商官方发布过可下载权重，且能对应到这个模型 | `open` | 官方协议名；没写明时 `null` |
| 2 | 有相近的官方权重，但官方没说明与这个 API 模型是否相同；或官方页面互相矛盾 | `unknown` | `null` |
| 3 | 查过官方模型页和厂商官方权重组织（没有组织也算查过），没有对应权重 | `closed` | `null` |
| 4 | 官方页面与存档都打不开，无法做第 3 步的检查 | `unknown` | `null` |

「能对应」指：官方文档或模型卡点名这个 API 模型 ID，或两边的模型名、版本、规格一致且官方没有说明两者不同。官方明确说两者是不同模型时，按没有对应权重处理。

不得从模型名、同系列其他模型或第三方页面推断。闭源不要求官方写出「闭源」二字。

以下情况按此认定：

- 自拟协议、限制商用的权重也算开源。这个字段记录的是权重能否下载，使用限制由协议名体现。
- 需要登录或同意条款才能下载的算开源；只向个别获批客户开放的不算公开发布。
- 曾经公开、后来撤下的权重仍算开源，来源用存档。

例子：

- `glm-5.4`：Z.ai 官方组织发布了 `zai-org/GLM-5.4`，记 `open`，协议名从模型卡取。
- `qwen3.8-flash`：开源的是 Flash-Next，两者规格不同，官方没说权重相同，按第 2 条记 `unknown`。
- 只提供 API、官方组织里也没有权重的模型，记 `closed`。

#### 协议名写法

- 通用协议统一写全称，大小写固定，如 `Apache License 2.0`、`MIT License`、`Creative Commons Attribution 4.0 International`；模型卡上的 `apache-2.0`、`mit` 标签换成对应全称。遇到其他通用协议，用 SPDX 列出的全称。
- 厂商自拟协议照 LICENSE 标题原文写。
- 模型卡与仓库 LICENSE 文件写的协议不一致时，以 LICENSE 文件为准。
- 一个模型有多份协议时，写约束权重的那一份，不写代码的协议。

#### 来源

- `open`：`sources` 必须有权重页或写明协议的官方页，`retrieved_at` 写核对当天；已有同一网址时只更新日期。
- `closed`、`unknown`：不强制加来源，避免塞入无关页面。
- 只为填写 `weights` 做核对时不改 `info.verified_at`，这不是整份复核。

来源写入已有的 `sources`，不另设字段，也不为此放宽第三方来源规则：第三方转载、量化版、聚合站不算。Hugging Face、ModelScope 上厂商官方组织的模型卡或 LICENSE，仍按现有来源规则：官网没有写明时可用。官方页面已撤下时可用存档，见 [Source](#source)。

```json
"weights": {
  "status": "open",
  "license": "Apache License 2.0"
}
```

```json
"weights": {
  "status": "closed",
  "license": null
}
```

### Category

`category` 说明模型的主要用途。本仓库的模型都要写，只能取下表之一（表中顺序即展示顺序），并满足对应的模态要求（按模型级 `modalities` 检查，错误定位到 `category`）。

| 取值 | 中文 | 判定 | 模态要求 |
|---|---|---|---|
| `text` | 文本与代码 | 只收文本、只出文本的通用或专业语言模型 | 输入、输出都只有 `text` |
| `multimodal` | 多模态理解 | 收非文本输入、输出含文本的通用模型；含可经 chat 类接口调用的全模态模型 | 输入含非 `text`，输出含 `text` |
| `image` | 图像 | 生成或编辑图像 | 输出含 `image` |
| `video` | 视频 | 生成或编辑视频 | 输出含 `video` |
| `speech` | 语音 | 语音识别、语音合成、语音对话与实时语音；人声分离、只收音频的描述模型 | 输入或输出含 `audio` |
| `music` | 音频与音乐 | 音乐、音效与非语音音频 | 输入或输出含 `audio` |
| `ocr` | 文档与 OCR | 文档解析、文字识别、文档抽取与分类 | 不限 |
| `embedding` | 向量 | 输出向量 | 输出含 `embedding` |
| `rerank` | 重排 | 对候选文档按相关性排序 | 不限 |
| `translation` | 翻译 | 专用翻译，含语音与图片翻译 | 不限 |
| `moderation` | 内容审核 | 审核、护栏、安全分类 | 不限 |
| `decision` | 决策与抽取 | 返回类型化选项、概率或字段，不生成自由文本 | 输出含 `score` 或 `text` |
| `3d` | 3D | 输出 3D 资产 | 输出含 `3d` |
| `world` | 世界模型 | 可交互或可持续演化的世界/场景生成 | 不限 |
| `embodied` | 具身智能 | 面向机器人的推理与控制 | 不限 |

判定按**专用优先**：先看是否落入专用类，再按输出模态，最后才是通用类。依次判断：

`world` → `embodied` → `3d` → `embedding` → `rerank` → `moderation` → `ocr` → `translation` → `decision` → `music` → `video` → `image` → `speech` → `multimodal` → `text`

- 「专用」指官方把该用途作为模型的主要定位；通用模型顺带支持 OCR 或翻译不算。
- `speech` 与 `multimodal` 的界线：输入只有文本/音频，或接口只有 `realtime` / `audio` → `speech`；能看图或视频且有 chat 类接口 → `multimodal`。
- `image`、`video` 与 `multimodal` 的界线：官方主要定位是生成或编辑图像、视频 → `image` / `video`；通用对话或研究模型附带输出图像 → `multimodal`。

### Features

只标官方文档明确写出的能力。没有标签表示「官方文档未确认」，不表示「不支持」。「主要适用」只是说明，校验不要求标签与分类对应。

| 取值 | 中文 | 含义 | 主要适用 |
|---|---|---|---|
| `tools` | 工具调用 | 自定义函数/工具调用 | 语言、实时语音 |
| `structured_output` | 结构化输出 | JSON 模式或 JSON Schema | 语言 |
| `streaming` | 流式输出 | 增量返回结果 | 语言、语音 |
| `caching` | 提示缓存 | 自动或显式的输入缓存 | 语言 |
| `batch` | 批量处理 | 异步批量接口 | 全部 |
| `web_search` | 联网搜索 | 厂商托管的搜索工具或内置联网 | 语言 |
| `code_execution` | 代码执行 | 厂商托管的代码沙箱 | 语言 |
| `computer_use` | 电脑操作 | 官方支持的屏幕操作工具，或官方文档为该模型给出调用方法的 GUI 操作能力 | 语言 |
| `fine_tuning` | 微调 | 厂商 API 可对该模型做微调 | 全部 |
| `editing` | 编辑 | 按指令修改已有图像或视频 | 图像、视频 |
| `voice_cloning` | 声音克隆 | 用样本音频复刻音色 | 语音 |
| `diarization` | 说话人分离 | 区分不同说话人 | 语音 |
| `timestamps` | 时间戳 | 返回词级或句级时间 | 语音 |

判定从严：

- 官方要点名该模型，或写明所有模型都支持；接口文档在同一页列出该模型和对应参数、又没有排除它的，也算点名。只写在另一个 ID（如带日期的快照）上的，不标给本 ID。
- 要能通过 API 自助使用。要联系销售、由厂商代做或只能在网页端操作的不标。
- 官方页面说法互相冲突时不标。
- `editing`：擦除、扩图、放大这类不按文字指令改动原有画面的处理不算。
- `voice_cloning`：声音要由该模型自己生成；由外接语音服务合成的不算。
- `timestamps`：只到片段、说话轮次，或没写明粒度的不算。
- 识别、检测类模型的官方输出把置信度列为结果字段时，`modalities.output` 加 `score`。

### Price

`prices` 列出模型厂商官方公布的**全部币种**，每个币种一项，**有 USD 时 USD 必须排第一**，其余币种按厂商主推的顺序跟在后面（没有 USD 时主币种在前）。模型级 `prices` 与 `providers[].prices` 都适用；`go run ./cmd/check --fix` 会自动把 USD 移到第一位。同一币种只出现一次。**不换算汇率**。

| 字段 | 类型 | 含义 |
|---|---|---|
| `currency` | string | ISO 4217 币种代码，三位大写，如 `USD`、`CNY` |
| `unit` | string | 计价单位（见上表） |
| `input` | number \| null | 输入单价；未公布为 `null`，官方写明免费为 `0` |
| `output` | number \| null | 输出单价 |
| `cache_read` | number \| null | 缓存命中单价 |
| `cache_write` | number \| null | 缓存写入单价 |

- 只记标准价：按输入长度、分辨率、时长分档时取**最低一档**；促销价、夜间折扣、套餐价不用。
- 单位只做精确换算（每千 Token × 1000 得每百万），不跨单位推算（不把按秒折算成按次）。
- 多种单位混合计费、无法用一个单位表达时，`prices` 写 `[]`，细节写入 `price_details`（应用升级并开始收录该字段之后）。

### PriceDetail

`price_details` 用结构化行表达 `prices` 无法单独说清的计价：`gpt-live` 一类会话状态分价、多模态分 token、长上下文阶梯、Batch / Priority / Flex 档、视频或图像的分辨率与质量分档、混合单位等。字段顺序固定。`currency`、`unit`、`amount`、`charge` 必须出现；`amount` 未公布为 `null`，不能为负。除 `amount` 与 `note` 外其余字段都相同的两行不能并存。

| 字段 | 类型 | 含义 |
|---|---|---|
| `currency` | string | ISO 4217 币种代码，三位大写。`prices` 为 `[]` 时仍可填写 |
| `unit` | string | 计价单位，取值同 `prices[].unit`（含 `1M_bytes`） |
| `amount` | number \| null | 单价，≥ 0；未公布为 `null` |
| `charge` | string | `input` · `output` · `cache_read` · `cache_write` · `session` · `request` |
| `modality` | string | **可省略**。`text` · `audio` · `image` · `video` · `file` |
| `condition` | string | **可省略**。简短 snake_case 标签，如 `active`、`active_with_video`、`standby`、`long_context`、`batch`、`priority`、`flex`、`fast`、`ultrafast`、`realtime`、`with_watermark`、`no_watermark`、`cache_30m`、`cache_12h`、`global`、`regional` |
| `dimensions` | object | **可省略**。分档维度，值为标量或嵌套值，如 `resolution`、`quality`、`min_input_tokens`、`max_input_tokens`、`region`、`ttl`、`duration` |
| `service_tier` | string | **可省略**。`standard` · `batch` · `priority` · `flex` · `fast` · `ultrafast` · `realtime` · `scale` |
| `billing_granularity` | string | **可省略**。`token` · `character` · `byte` · `second` · `minute` · `request` · `image` · `page` |
| `list` | boolean | **可省略**。标准价为 `true` 或省略；促销价或首发价为 `false` |
| `valid_from` | string | **可省略**。生效日期 `YYYY-MM-DD` |
| `valid_until` | string | **可省略**。截止日期 `YYYY-MM-DD`；与 `valid_from` 同时存在时前者不得晚于后者 |
| `note` | string | **可省略**。备注 |

示例：

```json
"price_details": [
  {
    "currency": "USD",
    "unit": "1M_tokens",
    "amount": 2.5,
    "charge": "input",
    "modality": "text",
    "condition": "long_context",
    "dimensions": { "min_input_tokens": 128000 },
    "service_tier": "standard",
    "billing_granularity": "token"
  },
  {
    "currency": "USD",
    "unit": "minute",
    "amount": 0.06,
    "charge": "session",
    "condition": "active_with_video"
  }
]
```

### Lifecycle

`info.lifecycle` 记录官方弃用与下线计划。整个对象可省略；写出时各字段也可省略。日期为 `YYYY-MM-DD`。`deprecation_notice_date` 与 `shutdown_date` 同时存在时，前者不得晚于后者。`source` 须为 `http://` 或 `https://` 网址，且不能是第三方聚合站。整个对象不能为空，没有内容时省略。允许 `status: "active"` 且已填写 `shutdown_date`（已宣布、尚未停用）。`shutdown_date` 早于今天且 `status` 仍为 `active` 或 `deprecated` 时，普通 `go run ./cmd/check` **不报错**，由 `--stale` 提示。

| 字段 | 类型 | 含义 |
|---|---|---|
| `deprecation_notice_date` | string | **可省略**。官方发出弃用或下线通知的日期 |
| `shutdown_date` | string | **可省略**。计划或实际停用日期 |
| `replacement` | string[] | **可省略**。官方推荐的替代模型 ID 或说明，不重复 |
| `source` | string | **可省略**。官方公告或弃用页 URL |

```json
"lifecycle": {
  "deprecation_notice_date": "2026-11-01",
  "shutdown_date": "2027-02-01",
  "replacement": ["example-next"],
  "source": "https://example.com/deprecation"
}
```

### SnapshotLifecycle

`snapshot_lifecycle` 为各快照或别名 ID 单独记录生命周期，不改动 `aliases`。`id` 必填且不重复；其余字段与 [Lifecycle](#lifecycle) 相同，日期与 `source` 规则相同。快照没有自己的状态字段，停用日期过后不需要改动，因此 `--stale` 不检查快照。

| 字段 | 类型 | 含义 |
|---|---|---|
| `id` | string | 快照或别名 ID，必填 |
| `deprecation_notice_date` | string | **可省略**。同 `info.lifecycle` |
| `shutdown_date` | string | **可省略**。同 `info.lifecycle` |
| `replacement` | string[] | **可省略**。同 `info.lifecycle` |
| `source` | string | **可省略**。同 `info.lifecycle` |

### Provider

| 字段 | 类型 | 含义 |
|---|---|---|
| `id` | string | 供应商 ID，必须存在于 `providers/` |
| `model` | string | 在该供应商处调用时传的模型 ID |
| `base_url` | string | `https://…`（HTTP）或 `wss://…`（WebSocket）；路径中的占位符（如 `{WorkspaceId}`）照官方原样 |
| `endpoints` | object | 接口类型 → `"GET\|POST\|WS /路径"`。键必须在 `api.types` 中；HTTP 端点配 `https://`，WS 端点配 `wss://`，协议不同就拆成两个 provider；Chat Completions 路径不能标成 `messages`；文档没给路径时写 `{}` |
| `reasoning_param` | string \| null | 开启或调节推理的请求参数名（如 `reasoning.effort`、`enable_thinking`）；没有为 `null` |
| `reasoning_params` | object | **可省略**。按接口类型区分的推理参数（键必须是已登记的端点），值为参数名或 `null` |
| `reasoning_efforts` | string[] | **可省略**。与模型不同时才写 |
| `limits` | Limits | **可省略**。与模型不同时才写 |
| `modalities` | Modalities | **可省略**。与模型不同时才写 |
| `features` | string[] | **可省略**。与模型不同时才写 |
| `prices` | Price[] | **可省略**。与模型不同时才写；`[]` 表示该供应商没有公开价 |

### Source

| 字段 | 类型 | 含义 |
|---|---|---|
| `title` | string | 页面标题 |
| `url` | string | `https://` 网址，必须是模型厂商或供应商的**官方页面**（文档、模型页、价格页、官方公告、官方博客；官网没有写明时可用厂商官方 Hugging Face 模型卡）。官方页面已撤下时可用该网址在 web.archive.org 的存档，`title` 注明「存档」 |
| `retrieved_at` | string | 查阅日期 `YYYY-MM-DD` |

第三方聚合站（OpenRouter、models.dev、Artificial Analysis、LLM Stats、LMArena、维基百科等）、代码托管站（github.com 等）、SDK 目录（ai-sdk.dev）与社交媒体（x.com 等）不能作来源，`go run ./cmd/check` 会拒绝这些域名。

模型文件的第一条来源必须是模型详情页，与 `info.docs` 相同（`info.docs` 为 `null` 时不检查）。

## 模型厂商 `vendors/<id>.json`

| 字段 | 类型 | 含义 |
|---|---|---|
| `id` | string | 厂商 ID，`[a-z0-9-]+`，与文件名一致；模型的 `owned_by` 引用它 |
| `name` | string | 显示名称 |
| `url` | string | 官网 `https://` 网址 |
| `icon` | string | **可省略**。[@lobehub/icons](https://github.com/lobehub/lobe-icons) 的单色图标名 |
| `country` | string | **可省略**。开发该模型的机构的**运营总部**所在国家/地区，ISO 3166-1 alpha-2 两位大写（如 `US`、`CN`、`FR`），必须是已分配的代码。子品牌取自身运营总部；注册地、机房不算；查不到官方依据就省略。模型不重复存国家，由 `owned_by` 推出 |

## 供应商 `providers/<id>.json`

| 字段 | 类型 | 含义 |
|---|---|---|
| `id` | string | 供应商 ID，`[a-z0-9-]+`，与文件名一致；模型的 `providers[].id` 引用它 |
| `name` | string | 显示名称 |
| `url` | string \| null | 官网 `https://` 网址 |
| `owned_by` | string \| null | 所属模型厂商 ID，必须存在于 `vendors/` |
| `api_key_url` | string | **可省略**。创建或获取 API Key 的官方页面（`https://`，可以是需要登录的控制台页），前台模型页的「获取 API Key」按钮跳到这里 |
| `docs_url` | string | **可省略**。官方 API 文档首页（`https://`），前台的「API 文档」按钮跳到这里 |
| `sites` | Site[] | **可省略**。同一供应商有国内站/国际站或不同区域、入口不同时使用，见 [Site](#site)；没有时省略，不写 `[]` |

### Site

模型 `providers[].base_url` 的主机属于某个站点的 `hosts` 时，用该站点的入口代替供应商默认的 `api_key_url`、`docs_url`；都不匹配时用默认值。

| 字段 | 类型 | 含义 |
|---|---|---|
| `hosts` | string[] | `base_url` 的主机名，至少一项，不重复；照模型中的写法（小写，不含 `https://` 与路径，可含占位符，如 `{workspaceid}.cn-beijing.maas.aliyuncs.com`）。每个主机都必须有模型以它为 `base_url` 调用该供应商 |
| `api_key_url` | string \| null | 该站点获取 API Key 的官方页面 |
| `docs_url` | string \| null | 该站点的官方 API 文档首页；与 `api_key_url` 至少写一项 |

示例（Moonshot：默认国际站，`api.moonshot.cn` 用国内站入口）：

```json
{
  "id": "moonshot",
  "name": "Moonshot AI",
  "url": "https://platform.moonshot.ai",
  "owned_by": "moonshot",
  "api_key_url": "https://platform.moonshot.ai/console/api-keys",
  "docs_url": "https://platform.moonshot.ai/docs",
  "sites": [
    {
      "hosts": ["api.moonshot.cn"],
      "api_key_url": "https://platform.moonshot.cn/console/api-keys",
      "docs_url": "https://platform.moonshot.cn/docs"
    }
  ]
}
```

## 套餐 `plans/<id>.json`

一个文件一个**套餐产品**（Token Plan、Coding Plan、编程工具会员、加量包）。同一产品的各档位只在「多少钱、多少额度」上不同，所以模型表、扣费表、接入地址、规则、来源都放在产品级，档位只带价格与额度。字段顺序固定（即下表顺序），除标注外都必须出现，未知写 `null` 或 `[]`。

套餐数据分两层：

- **目录层**（`name`、`access`、`tiers`、`models`、`deductions`、`rules`、`sources` 等）：与模型数据同一套规则，每个数值都能在 `sources` 里的官方页面找到。外部贡献者改这一层。
- **实测层与推算层**（`measurements[]`、`estimates[]`）：团队按 [docs/plan-quota.md](plan-quota.md) 的公开方法测得的汇总结果，是「每个数值都能在官方页面找到」的明确例外。实测由团队的评测库导出，不接受手改；推算由 `--fix` 从实测生成。贡献者不新增、不删除。

### 文件与 ID

- 产品 `id`：`[a-z0-9-]+`，与文件名一致，写法 `<出售方简称>-<产品简称>`，如 `volcengine-ark-coding-plan`。
- 档位 `tiers[].id`：`<产品 id>-<档位简称>`，**全仓库唯一**，也不能等于任何产品 `id`。
- **ID 一经合并不再改**（产品与档位都是）：前台地址、实测与推算的引用、外部链接都靠它。档位变成仅续订或停售时只改 `status`，ID 原样保留。
- `-legacy` 后缀只用来区分同名的新旧档位，不表示状态：旧档位首次入库时就已不在售、而官方有同名的在售新档位时，旧档位用 `…-andante-legacy`；旧档位早已用 `…-andante` 入库、之后官方才推出同名新档位时，旧 ID 不动，新档位在简称后加区分（`…-andante-2027`）。
- 官方把它当作独立套餐、有自己的套餐页或额度池的就是一个产品；个人版与团队版、国内版与国际版、主套餐与加量包是不同产品。
- 出售方 `owned_by` 引用 `vendors/`，没有就先单独开 PR 加。

### 产品

| 字段 | 类型 | 含义 |
|---|---|---|
| `id` | string | 产品 ID，等于文件名 |
| `object` | `"plan"` | 固定值 |
| `name` | string | 产品显示名，按官方写法 |
| `owned_by` | string | 出售方的厂商 ID，必须存在于 `vendors/` |
| `provider` | string \| null | `providers/` 中专为该套餐端点建的供应商 ID；没有为 `null`，见下文[与 `providers/` 的关系](#与-providers-的关系) |
| `kind` | string | `personal` 个人订阅 · `team` 团队与企业 · `addon` 加量包与资源包 · `tool_membership` 编程工具会员（额度只能在自家 IDE 或客户端里用）· `app_membership` 应用会员（办公、工作类应用，额度只能在自家应用里用，没有 API） |
| `market` | string | `cn` 国内站（中国大陆，通常人民币计价）· `global` 国际站（通常美元计价）。同一品牌的国内站与国际站是两个产品 |
| `use` | string | `coding` 编程（Coding Plan、Token Plan、编程工具会员，额度主要用于写代码）· `office` 办公（办公、工作类应用与智能体）。一个产品只属一类，按官方定位与主要用法填；与 `kind` 正交：`kind` 说怎么买、额度在哪用，`use` 说买来做什么；前台在站点之下再按它分「编程 / 办公」两区 |
| `url` | string \| null | 官方套餐页（购买页或套餐概览文档） |
| `access` | Access | 接入方式，见 [Access](#access) |
| `tiers` | Tier[] | 档位，至少一项；按 `on_sale`、`renewal_only`、`discontinued` 分段，段内按标价从低到高 |
| `models` | PlanModel[] \| null | 可用模型，见 [PlanModel](#planmodel)。整份未核实为 `null`；官方明确不含模型调用为 `[]` |
| `deductions` | Deduction[] | 扣费单价，见 [Deduction](#deduction)；官方没有扣费表时 `[]` |
| `rules` | string[] | 规则与例外，每条一句，由你对照官方页面自己写：重置时间、额度共享范围、哪些模型不受短窗口限制、叠加与有效期。不复制第三方整理的文字，不写数值以外的评价；官方只给计算规则（「按原厂价 8.5 折」）或估算值时写在这里，不算成数值。没有为 `[]` |
| `measurements` | Measurement[] | 实测层，见 [Measurement](#measurement)；没有为 `[]` |
| `estimates` | Estimate[] | 推算层，见 [Estimate](#estimate)；没有为 `[]` |
| `verified_at` | string | 目录层最近一次**整份**对照官方页面核实的日期 `YYYY-MM-DD`。只改了一部分（如只按价格页更新了价格）时不动它，只更新所用页面的 `sources[].retrieved_at`。校验拒绝 `null`；超过 45 天会被 `go run ./cmd/check --stale` 提醒 |
| `sources` | Source[] | 目录层的官方来源，至少一条；格式同模型的 [Source](#source) |

### Tier

| 字段 | 类型 | 含义 |
|---|---|---|
| `tiers[].id` | string | 档位 ID，规则见上 |
| `tiers[].name` | string | 档位名，按官方写法；同一文件内不重复（旧档位与新档位同名时旧的写「Lite（旧版）」） |
| `tiers[].status` | string | `on_sale` 在售 · `renewal_only` 仅老用户续订（新用户买不到，已订阅的可以续费；来源里要有写明这一点的官方页面）· `discontinued` 已停止新购且不能续订（不删除，保留停售前的官方值，来源里要有写明停售的官方页面或存档） |
| `tiers[].prices` | PlanPrice[] | 全部官方价格形态；没有公开价时 `[]` |
| `tiers[].quota` | Quota \| null | 额度；官方未公布、或只有文字描述时 `null` |

### PlanPrice

一种价格形态一项，官方页面上有几种就列几种。

| 字段 | 类型 | 含义 |
|---|---|---|
| `kind` | string | `list` 标价（不带任何资格条件、单次购买该周期的价格）· `auto_renew` 连续包月或自动续费价 · `first_month` 首月价 · `first_purchase` 首购价 · `new_customer` 新客价 · `campaign` 限时活动价（含「活动续费」） |
| `currency` | string | ISO 4217，三位大写；官方有几个币种就各列一项，不换汇 |
| `amount` | number | **该付款周期一次支付的总额**：月付写月价，季付写季度总额，年付写全年总额，不折成每月。官方写明免费为 `0` |
| `period` | string | `month` · `quarter` · `year` · `once`（一次性：加量包、资源包） |
| `per_seat` | boolean | 是否按席位计价（团队版多为 `true`，`amount` 是每席价） |
| `condition` | string \| null | 资格或适用条件，按官方说明概括；`list` 必为 `null` |
| `until` | string \| null | 截止日 `YYYY-MM-DD`（含当日，北京时间）；长期有效或官方未写为 `null`；`list` 必为 `null`。过了截止日不算校验错误，由 `--stale` 提醒去官方页面确认后删除或改期 |

规则：同一 `(kind, currency, period, per_seat, condition)` 只出现一次；`list` 排在最前（`--fix` 会自动调整）；同一 `(currency, period, per_seat)` 至多一个 `list`；`campaign` 的 `condition` 与 `until` 不能同时为 `null`（官方两者都没写时，`condition` 写「官方未写明条件与期限」）。没有「月费」字段：不要自己折算月价。

### Quota

| 字段 | 类型 | 含义 |
|---|---|---|
| `unit` | string | `credit` 平台自有积分（积分、Credits、AFP…）· `token` · `request` 请求或调用次数 · `currency` 按金额计的额度（币种同标价）· `relative` 官方只给相对另一档位的倍数 |
| `label` | string | 官方对该单位的叫法，原样照录 |
| `approximate` | boolean | 官方是否标注为约数（「约」「最多」） |
| `windows` | `{window, amount}`[] | 各限制窗口的额度，至少一项，`window` 不重复，按下面的顺序排（`--fix` 会排好） |
| `windows[].window` | string | `5h` 每 5 小时 · `day` · `week` · `month` 每月（或每个付款月）· `quarter` · `year` · `total` 整包有效期内的总量 |
| `windows[].amount` | number | 额度，≥ 0；`relative` 时是倍数 |

只收官方写出的数：官方只说「Pro 是 Lite 的 5 倍」时用 `relative`，不乘出绝对值；第三方估算的请求数不收。额度不由别的档位乘倍数得到。

### Access

| 字段 | 类型 | 含义 |
|---|---|---|
| `endpoints` | Endpoint[] | 套餐专用的接入点；不提供 API（只能在自家客户端里用）或未核实时 `[]` |
| `endpoints[].region` | string \| null | `cn` 国内站 · `global` 国际站（须与产品 `market` 一致）；更细的用官方区域代号（`ap-southeast-1`）；不分区为 `null` |
| `endpoints[].protocol` | string \| null | 接口协议，取值同模型的 `api.types`：`chat`（OpenAI Chat Completions 兼容）· `messages`（Anthropic Messages 兼容）· `responses` …；官方未说明为 `null` |
| `endpoints[].base_url` | string | `https://` 或 `wss://`，照官方原样 |
| `api_key_url` | string \| null | 获取套餐 API Key 的官方页面（可以是需登录的控制台页） |
| `docs_url` | string \| null | 套餐的官方文档首页 |
| `usage_url` | string \| null | 查询用量或剩余额度的官方页面 |
| `tools` | `{name, url}`[] | 官方给出接入说明的编程工具：`name` 为工具名（Claude Code、Codex、Cline、OpenCode…），`url` 为该工具的**官方接入说明页**；没有为 `[]`。`tools[].name` 不重复 |

控制台页面（需登录）只能作 `api_key_url`、`usage_url`，不能作价格或额度的来源。同一 `(region, protocol, base_url)` 只出现一次。

#### 与 `providers/` 的关系

套餐的接入信息以 `access` 为准，写全，不依赖 `provider`。`provider` 是指向 `providers/` 的可选链接，只在那个供应商**专为这个套餐的端点**存在时填（如 `alibaba-token-plan`）；出售方的普通按量付费供应商（`alibaba`、`zhipu`）不填，也不为每个套餐新建供应商。`provider` 非空时校验：该供应商存在、其 `owned_by` 与套餐相同、以它为 `providers[].id` 的模型的 `base_url` 都出现在引用它的套餐的 `access.endpoints` 里。`api_key_url`、`docs_url` 两边允许不同。国内站与国际站通常是两个产品，各自的 `access` 只写自己的端点。

### PlanModel

| 字段 | 类型 | 含义 |
|---|---|---|
| `model` | string \| null | modelinfo 模型 ID（规范 ID，不用别名），必须存在于 `models/`；对不上或是路由别名时 `null` |
| `label` | string | 套餐文档或客户端里显示的名字，原样照录 |
| `call_ids` | string[] | 在该套餐端点调用时传的模型名，可有多个；未知为 `[]` |
| `tiers` | string[] \| null | 适用档位的 ID；`[]` = 全部档位；`null` = 适用档位未核实 |
| `capabilities` | string[] | **套餐文档**对该模型标注的能力：`text` · `reasoning` · `vision` · `image_generation` · `video_generation` · `audio` · `3d` · `embedding`；未标注为 `[]`。描述的是「在这个套餐里能用来做什么」，不替代模型自身的 `modalities` |
| `evidence` | string | 这条记录怎么取得的：`official_doc` · `official_api` · `client` · `measured`，见下文 |
| `source` | string \| null | 来源网址，必须出现在本文件 `sources` 中；`measured` 时为 `null`，其余不可为 `null` |

同一 `(label, call_ids, tiers)` 不重复。档位差异用 `tiers` 表达，不在每个档位下重复整张表。

#### 可用模型怎么取

录入时从上往下试，用到哪一种就在 `evidence` 里写哪一种；同一个模型多种办法都能确认时写最靠前的。

| 顺序 | `evidence` | 办法 | 记录什么 | `source` | 多久复核 |
|---|---|---|---|---|---|
| 1 | `official_doc` | 官方套餐文档里的模型表（套餐概览、支持模型、扣费表） | `label` 照表里的名字；表里有调用名就填 `call_ids`；表里分档位就填 `tiers`；表里标了能力就填 `capabilities` | 那张表所在的官方页面 | 随 `verified_at`，至少每 45 天；官方发模型上下线公告时立即 |
| 2 | `official_api` | 用套餐的 API Key 调套餐端点的模型列表接口（`GET {base_url}/models` 或官方文档写明的同类接口） | 返回的每个模型 ID 记入 `call_ids`，`label` 用同一个 ID；`tiers` 只填实际用来调用的档位，`capabilities` 为 `[]` | 写明该接口的官方文档页（没有文档页就不能用这种证据） | 每 45 天 |
| 3 | `client` | 官方 CLI 或客户端的模型菜单里可见 | `label` 照菜单文字；`tiers` 只填当时登录的档位；菜单里显示「锁定」的不算可用 | 该客户端的官方下载页或模型说明页 | 每 45 天；客户端大版本更新后 |
| 4 | `measured` | 团队实测调用成功（`measurements[]` 里有这一行） | `model` 必须非空；`tiers` 只填被测档位 | `null` | 随实测；由维护团队维护 |

补充规则：

- 第 2–4 种只能证明「这个档位、这一天能用」，不外推到 `tiers: []`。
- 官方文档只给系列名（「GLM 系列」「全部 Qwen 模型」）时不展开成具体模型；整份写 `null`，把这句话写进 `rules`。
- 下线：官方公告某模型在套餐内下线后，从 `models` 删除该项；公告了日期但尚未下线的保留，并在 `rules` 写明日期。

**与 modelinfo 模型 ID 的映射**（按顺序判断；同样用于 `deductions[].model`）：

1. `call_ids` 或 `label`（不区分大小写）等于某个模型的 `id` → 填该 `id`。
2. 等于某个模型的 `aliases` 之一 → 填该模型的规范 `id`，不填别名。
3. 是已有模型的带日期快照或渠道写法 → 先去模型厂商的官方页面确认它确实是那个模型的快照，在 `models/<id>.json` 的 `aliases` 补上快照 ID 并加来源（另开 PR），然后按第 2 条处理；确认不了就按第 5 条。带中文后缀的显示名不进 `aliases`，只留在 `label`。
4. 是 modelinfo 还没收录、但符合收录范围的模型 → 先按 CONTRIBUTING 新增模型文件，再引用。
5. 其余——路由别名（`Auto`、`ark-code-latest`、`kimi-for-coding`）、平台自定义的档名、出售方不公开底层版本的名字——`model: null`，保留 `label` 与 `call_ids`，**不丢弃**。

`model: null` 的行不参与任何换算与比较，只在产品页按 `label` 显示，所以「先 `null` 后补」不会产生错误数据。`measurements[].entries[].model` 不允许 `null`。

**各家已知的取法**（「待核」= 还没找到可用的官方模型表；核实后在这里更新）：

| 出售方 | 产品 | 已知取法 | 备注 |
|---|---|---|---|
| 阿里云百炼 | Token Plan（个人、团队）、Coding Plan、加量包 | 1：套餐概览文档的模型表 | 表内含 `auto` 与带日期的 DeepSeek 快照，按映射规则 3、5 处理 |
| 火山方舟 | Coding Plan、Agent Plan（个人、企业） | 1：各套餐概览文档；企业版另有 Claude Code 配置页列出模型 | `ark-code-latest` 为路由别名 |
| 腾讯云 | 通用、Hy、Coding、轻享、专业 | 1：积分价格文档的模型列（带调用名） | `Auto` 对应 `tc-code-latest`；同一模型有多个调用名 |
| 百度千帆 | Token Plan（个人、企业）、Token 制 | 1：个人与企业的模型和计费文档 | |
| 讯飞星辰 | Astron Coding Plan、MaaS Token Plan | 1：套餐文档的计次或积分表 | 调用名为平台自编 ID |
| 京东云 | Token Plan（个人、企业） | 1：支持模型与下线文档 | 多为带日期的快照名 |
| 国家超算互联网 | Token Plan、Coding Plan | 1：套餐文档的模型与倍率表 | 倍率为估算值，不进 `deductions` |
| 小米 | MiMo Token Plan、团队 | 1：Token Plan 价格文档 | |
| 网易有道 | Token Plan | 1：模型与计价文档 | |
| 优云智算 | Coding Plan | 1：Coding FAQ 的模型倍率表 | |
| 团结引擎 | Codely Plan | 1：积分说明文档 | 多为平台档名与生成类计费项，`model` 多为 `null` |
| 华为云 | MaaS Token Plan、码道 CodeArts | 1：套餐文档；码道为积分系数表 | 码道的模型表来自工具文档，适用档位未核实（`tiers: null`） |
| 天翼云 | 编程 Token Plan、资源包 | 1：产品文档 | |
| 七牛云 | 企业订阅 | 1：定价页的模型名单 | 个人版只核到系列，待核 |
| 月之暗面 | Kimi Code | 1：文档的模型 ID 表；4：旧版实测 | `kimi-for-coding` 为路由别名 |
| MiniMax | M Plan（国内） | 1：套餐页；4：实测 | 套餐页用短名，需映射 |
| MiniMax | M Plan（国际） | 4：实测 | 官方模型表待核 |
| 阶跃星辰 | Step Plan | 1：套餐概览文档 | |
| 摩尔线程、TaoToken | 各自的 Coding Plan | 1：套餐页 | |
| TRAE | 国内个人 | 1：内置模型文档（适用档位未核实）；3：桌面端模型菜单；4：实测 | 免费版菜单里部分模型显示锁定 |
| Qoder | 国内个人 | 1：模型选择器文档（适用档位未核实） | |
| Qoder | 国际个人 | 3：CLI 模型列表；4：实测 | 官方模型表待核 |
| 腾讯 | CodeBuddy | 1：选模文档（是否等同 IDE 待核） | |
| 腾讯 | WorkBuddy | 3：CLI；4：实测 | 官方模型表待核 |
| 阿里巴巴 | 千问办公 | 3：桌面版手动选模；4：实测 | 官方模型表待核 |
| 字节跳动 | 豆包工作 | 3：CLI 可选模型 | 官方模型表待核 |
| 智谱 | GLM Coding Plan、团队 | 待核 | |
| 联通云、商汤、移动云、无问芯穹 | — | 待核 | |

第 2 种取法（模型列表接口）目前没有任何一家核实过：各家套餐端点是否提供、返回的是否就是套餐可用范围，录入时逐家确认并更新上表。

### Deduction

一条 = 用某个模型（或计费项）时，每单位用量从额度里扣多少。数值的单位是本产品的额度单位（`tiers[].quota.label`）。

| 字段 | 类型 | 含义 |
|---|---|---|
| `model` | string \| null | modelinfo 模型 ID；对不上为 `null` |
| `label` | string | 官方扣费表里的模型名或计费项名 |
| `per` | string | 用量单位，取值同 `prices[].unit`：`1M_tokens` · `1M_characters` · `1M_bytes` · `request`（每次调用）· `image` · `second` · `minute` · `hour` · `page` |
| `tiers` | string[] | 适用档位的 ID；`[]` = 全部档位。官方按档位给不同扣费时用它，不写进 `condition` |
| `role` | string | 这一行在换算里的角色：`standard` 标准扣费（官方换算取这一行）· `promo` 限时优惠扣费 · `variant` 其他条件下的扣费（别的区域、闲时、更高的长度或分辨率档…），只展示、不参与换算 |
| `condition` | string \| null | 其余适用条件的文字说明：区域、时段、输入长度档、分辨率、活动名；无条件为 `null`。只给人看，程序不解析 |
| `until` | string \| null | `promo` 的截止日 `YYYY-MM-DD`（含当日，北京时间），官方未写为 `null`；其余角色必为 `null` |
| `input` | number \| null | 输入（未命中缓存）单价；`image` 时是每张输入图 |
| `output` | number \| null | 输出单价 |
| `cache_read` | number \| null | 缓存命中单价 |
| `cache_write` | number \| null | 缓存写入单价；官方按有效期分档时每档一条，`condition` 写有效期 |
| `amount` | number \| null | 不分输入输出时的单价（每次、每秒、每张…） |

五个数值至少一个非 `null`；`per` 为 `1M_tokens` 时不用 `amount`；同一 `(label, per, tiers, role, condition)` 不重复。

**哪一行是 `standard`**（与模型价格「只记标准价」同一口径）：

- 不带限时条件的那一行（刊例价、原系数）；限时的是 `promo`。
- 分时段：常规或高峰时段是 `standard`，闲时折扣是 `variant`。
- 按输入长度或分辨率分档：最低一档是 `standard`，其余 `variant`。
- 按区域：与产品 `market` 对应的区域是 `standard`（`cn` 取境内区域；有多个时取官方表里排第一的），其余 `variant`。
- 同一 `(label, per)` 下，每个档位至多被一条 `standard` 覆盖（`tiers: []` 覆盖全部档位）；`promo`、`variant` 不限。官方没有可称为「标准」的行时可以一条 `standard` 都没有。

**官方计价写法 → 字段**：

| 官方写法 | `per` | 填哪几项 | 换算 |
|---|---|---|---|
| 积分 / 百万 Token | `1M_tokens` | `input` `output` `cache_read` | 无 |
| Credits（或 AFP）/ 万 Token、/ 千 Token、/ Token | `1M_tokens` | 同上 | × 100、× 1000、× 1,000,000（只做精确换算） |
| AFP / 万字符 | `1M_characters` | `amount` | × 100 |
| 积分 / 次；一次模型调用计 N 次 | `request` | `amount` | 无 |
| 积分 / 秒、/ 小时 | `second`、`hour` | `amount` | 不跨单位（按小时的不折成秒） |
| 积分 / 张（分输入图与输出图） | `image` | `input` `output` 或 `amount` | 无 |
| 「按原厂价 × 折扣」「综合倍率」「1 积分约合多少 Token」 | 不收 | — | 官方只给计算规则或估算值时不入库，写进 `rules` |

### Measurement

实测层，依据是 [docs/plan-quota.md](plan-quota.md) 的公开方法。一项 = 某个档位的一轮实测；每个档位只保留最近一轮（历史在 git）。

**实测是导出件，不接受手改。** `measurements[]` 由维护团队用导出工具从团队的评测库生成，本仓库只是发布目标：要改一个数，回评测库改、复核后重新导出。外部 PR 修改这一段的不合并；`go run ./cmd/check --fix` 也不碰它。

| 字段 | 类型 | 含义 |
|---|---|---|
| `tier` | string | 被测档位的 ID，必须在本文件 `tiers` 中；本文件内不重复 |
| `measured_at` | string | 测量日期 `YYYY-MM-DD`（北京时间）：该档位全部样本里最晚的那一天，只到日；超过 45 天会被 `--stale` 列为待复测 |
| `suite` | string | 题库版本（日期），不晚于 `measured_at` |
| `method` | string | 方法版本，必须是 `docs/plan-quota.md` 版本记录里的一个 |
| `entries` | Entry[] | 各行，至少一项，`(model, state, period)` 不重复；顺序同评测库，`--fix` 不重排。各行假设独占额度，不能相加 |
| `usage` | Usage[] | 这一轮折算金额所用的原厂基准跑完一套（三题）的 Token 用量，见下文 Usage；没有需要用量的模型时为 `[]` |

Entry：一行是一个（模型, 计费状态, 适用时段）。

| 字段 | 类型 | 含义 |
|---|---|---|
| `model` | string | modelinfo 模型 ID，必须存在于 `models/`（规范 ID，不允许 `null`，不能是别名） |
| `comparison` | string | 与原厂基准怎么比：`matched` 型号一致，同题同版本 · `proxy` 借用另一版本的原厂成本，金额带这个假设 · `sets_only` 没有匹配的原厂基准，只报套数 · `partial` 题目不全，不外推 |
| `state` | string | 计费状态，评测库原文（`常规`、`限时三折`、`含赠`、`无活动`…），只给人看，程序不解析 |
| `period` | string | 适用的计费时段，评测库原文（`全天`、`高峰`、`非峰`、`夜间 22–08`…，北京时间）。是计费时段，不是测量时刻：不能出现带分钟的钟点（如 `14:05`） |
| `basis` | string | 这一行的依据：`policy` 官方规则 · `observed` 账单观察 · `conditional` 有条件的推算 · `comparison` 无活动时的对照 · `announced` 已预告、尚未生效 · `pending` 待核 |
| `starts` | string \| null | 该状态的开始，`YYYY-MM-DD` 或 `YYYY-MM-DDTHH:MM`（北京时间）；`null` 表示未登记，不代表一直有效；`basis` 为 `announced` 时必填 |
| `ends` | string \| null | 该状态的截止，写法同上；只有日期时含当天，精确到分钟时不含该分钟；`null` 不代表永久 |
| `gift` | boolean | 是否计入限时加赠的额度（每月随订阅固定发放的赠分已并入基础额度，不算） |
| `caveat` | string \| null | 不据此排高低的原因，只写类别、不写细节：`version_unverified` 模型版本未核实 · `env_diff` 测量环境与原厂基准不同 · `small_sample` 有效样本有限；`null` 表示没有 |
| `currency` | string | 金额的币种（按哪个币种的原厂 API 价折算）；同一轮各行相同 |
| `sets_30d` | number \| null | 30 天可跑的套数（一套 = 三道同题），大于 0，最多两位小数 |

API 等价金额不在数据里，由使用方按 `usage` 与模型的登记价现算（见 [docs/plan-quota.md](plan-quota.md)）。

行内约束（校验逐行检查）：

| `comparison` | `basis` | `sets_30d` |
|---|---|---|
| `matched`、`proxy` | 非 `pending` | 有 |
| `matched`、`proxy` | `pending` | `null` |
| `sets_only` | 非 `pending` | 有 |
| `partial` | 只能是 `pending` | `null` |

此外：`starts`、`ends` 都有时 `starts` 不晚于 `ends`（只有日期的 `starts` 从当天 00:00 算，只有日期的 `ends` 到当天结束）；`suite ≤ measured_at`。

Usage：一项是一个模型的原厂基准跑完一套（三题）的用量。它只取决于（题库版本, 基准模型），与档位、计费状态、时段无关。

| 字段 | 类型 | 含义 |
|---|---|---|
| `model` | string | 规范模型 ID，等于这一轮某些行的 `entries[].model` |
| `input` | integer | 一套未命中缓存的输入 Token，正整数；缓存写入不单列，计入这一项 |
| `cache_read` | integer | 一套的缓存读 Token，非负整数 |
| `output` | integer | 一套的输出 Token，正整数 |

- 哪些模型有：这一轮至少有一行 `comparison` 为 `matched` 或 `proxy` 且 `basis` 不是 `pending` 的模型，各恰好一项，顺序为该模型在 `entries` 里首次出现的顺序；只有 `sets_only`、`partial` 或 `pending` 行的模型没有。
- `proxy` 行：用量是被借用版本的基准用量，记在该行自己的 `model` 下。
- 校验：`model` 不重复；三项为上述整数；模型集合必须等于第一条的模型集合；同一（`suite`, `model`）在全部套餐文件里的三项相同（跨文件）。
- 推算（`estimates[]`）不带 `usage`：推算行的用量取锚档位那一轮的 `usage`。

全部行都公开，包括对照、预告、待核与含赠的行；哪一行参与比较由应用后端按 `basis`、`gift`、起止日期决定，不靠删行。除基准的每套三项 Token 用量（`usage`）外，实测层不含月费倍率、套餐侧的 Token 数量、请求数、任务指令、逐请求或逐窗口读数、缓存命中率等用量质检、客户端与版本、测量起止的时分、备注。

### Estimate

推算层。一项 = 一个没有实测的档位，以同产品一个已实测档位为锚，按两档 30 天有效额度之比把锚的行放大或缩小。例：Pro（200,000 Credits）以 Lite（20,000 Credits）为锚，`factor = 10`；Lite 实测里某模型有一行「常规 · 全天，35.8 套」，Pro 的推算就有同样的一行「常规 · 全天，358 套」。它不引入新数值，校验逐项复算。

| 字段 | 类型 | 含义 |
|---|---|---|
| `tier` | string | 被推算的档位 ID，在本文件 `tiers` 中；不得出现在 `measurements[].tier` 里；本文件内不重复 |
| `anchor` | string | 锚档位 ID，必须是 `measurements[].tier` 之一 |
| `basis` | string | 目前只有 `quota_ratio`（30 天有效额度之比） |
| `factor` | number | `有效额度(tier) ÷ 有效额度(anchor)`，最多四位小数 |
| `note` | string \| null | 备注 |
| `entries` | Entry[] | 由锚生成，至少一项；与实测行同形（同一组字段、同一个顺序） |

`entries` 整体由工具生成，规则只有三句：

1. **镜像哪些行**：锚那一轮里 `basis` 为 `policy`、`observed`、`conditional` 且 `gift` 为 `false` 的行，按原顺序，一行对一行。对照、预告、待核与含赠的行不镜像（赠分随档位变，不随额度比例变；对照与预告不是当前口径）。这条规则不看日期。
2. **哪些字段照抄**：`model`、`comparison`、`state`、`period`、`basis`、`starts`、`ends`、`gift`、`caveat`、`currency`。
3. **哪些字段乘比值**：`sets_30d = round(锚行 sets_30d × factor, 2)`。

可以推算的条件（不满足就不建这一项）：两档在同一产品、都不是 `discontinued`、`quota.unit` 与 `quota.label` 相同、`windows` 的窗口种类相同、标价币种相同、两档都能算出 30 天有效额度，且锚那一轮至少有一行可镜像。

**谁写、谁算**：建不建一项、`anchor`、`note` 由维护团队决定；`factor` 与整个 `entries` 永远由 `go run ./cmd/check --fix` 生成（`factor` 用 `model.PlanQuota30` 算），不手填（新建时写 `"factor": 0, "entries": []`，跑一次 `--fix`）。锚的实测重新导出、或你改了某档的 `quota` 后，运行 `--fix` 会重新生成受影响的推算，这个机械重算的改动可以随你的 PR 提交；忘了跑时校验会报「与复算不符」。`--fix` 不改 `tier`、`anchor`、`basis`、`note`，不新增、不删除推算项；推算条件不再成立（被推算的档位有了实测、单位变了、锚没有可镜像的行）时由校验报错，维护团队删除这一项。

## 词条 `terms/<id>.json`

一个文件一条大模型圈的黑话或术语，供 modelinfo.dev 的「知识速览」页使用。字段顺序固定（即下表顺序），全部字段都必须出现，没有写 `null` 或 `[]`。长度按 Unicode 字符计，汉字、字母、标点、空格各算一个。怎么写见 [CONTRIBUTING.md](../CONTRIBUTING.md#新增或修改词条)。

| 字段 | 类型 | 含义与规则 |
|---|---|---|
| `id` | string | 词条 ID，`[a-z0-9-]+`，与文件名一致；用英文义，如 `distillation`。**发布后不改**：分享链接用它 |
| `term` | string | 中文界面显示的词，如「蒸馏」；圈内直接用英文的就写英文，如「Vibe Coding」。不能为空 |
| `aliases` | string[] | 其他叫法，中英文都放这里，供搜索与「也叫」一行；不重复，也不等于 `term`；没有写 `[]` |
| `category` | string | 分类，只选一个，见 [TermCategory](#termcategory) |
| `summary` | string | 一句话解释，不超过 60 个字符，不换行 |
| `body` | string[] | 1–3 段纯文本，每段不超过 200 个字符；不含 Markdown（粗体、反引号、链接、行首的标题、列表与引用）与 HTML 标签 |
| `example` | string \| null | 一句圈内的实际说法；没有自然的例子写 `null`，不写空串 |
| `related` | string[] | 相关词条的 `id`；必须存在于 `terms/`，不能是自己，不重复；没有写 `[]` |
| `sources` | TermSource[] | 来源 `{title, url}`，`title` 为页面标题，`url` 为 `https://` 网址；没有写 `[]`。写到谁提出、哪篇论文、官方怎么定义时必须列。与模型的 [Source](#source) 不同：不写 `retrieved_at`，`check` 也不限制域名 |
| `updated_at` | string | 内容最近一次修改的日期 `YYYY-MM-DD` |
| `translations` | object | 必填，只有 `en` 一个键，见下表 |

`translations.en`：

| 字段 | 类型 | 含义与规则 |
|---|---|---|
| `term` | string | 英文界面显示的词，不能为空 |
| `summary` | string | 一句话解释，不超过 160 个字符，不换行 |
| `body` | string[] | 1–3 段纯文本，每段不超过 500 个字符；不含 Markdown 与 HTML |
| `example` | string \| null | 与中文 `example` 同为 `null` 或同不为 `null` |

### TermCategory

表中顺序就是页面顺序（Go 变量 `model.TermCategories`）。

| `category` | 中文 | 英文 |
|---|---|---|
| `behavior` | 模型表现 | Model behavior |
| `training` | 训练与架构 | Training & architecture |
| `evaluation` | 评测与榜单 | Benchmarks |
| `prompting` | 提示与玩法 | Prompting |
| `agent` | 智能体与编程 | Agents & coding |
| `access` | 渠道与计费 | Access & billing |
| `industry` | 行业与外号 | Industry & nicknames |

`industry` 收公司与模型的外号、行业角色、创业方式、立场与阵营。讲技术、用法或计费的词仍放前面的分类。

示例（内容仅示意格式）：

```json
{
  "id": "distillation",
  "term": "蒸馏",
  "aliases": ["知识蒸馏", "distillation"],
  "category": "training",
  "summary": "用大模型的输出去训练小模型，让小模型学到接近的本事。",
  "body": ["大模型当老师，小模型当学生：……", "圈里说某模型「是蒸出来的」，常带贬义，指……"],
  "example": "这模型一开口就自称是别家的，八成是蒸的。",
  "related": ["fine-tuning"],
  "sources": [{ "title": "Distilling the Knowledge in a Neural Network", "url": "https://arxiv.org/abs/1503.02531" }],
  "updated_at": "2026-12-24",
  "translations": { "en": { "term": "Distillation", "summary": "…", "body": ["…", "…"], "example": "…" } }
}
```

## 跨文件规则

- 文件名等于 `id`：`models/gpt-5.json` 的 `id` 必须是 `gpt-5`。
- 引用必须存在：模型的 `owned_by` → `vendors/`，`providers[].id` → `providers/`，供应商的 `owned_by` → `vendors/`。新厂商、新供应商先建文件再加模型（可在同一个 PR 里）。
- 模型 ID 与别名共用一个命名空间：别名不能等于其他模型的 ID，也不能同时挂在两个模型下（`-latest` 这类会漂移的别名只挂在当前指向的模型上）。
- 套餐：产品的 `owned_by` → `vendors/`，`provider`（非空时）→ `providers/` 且其 `owned_by` 与套餐相同；`models[].model`、`deductions[].model`、`measurements[].entries[].model` 非空时必须是 `models/` 里的规范 ID（写成别名会报错并提示规范 ID）；档位 ID 全仓库唯一且不等于任何产品 ID；以套餐供应商为 `providers[].id` 的模型，其 `base_url` 必须出现在引用该供应商的套餐的 `access.endpoints` 里；同一（`suite`, `model`）的 `measurements[].usage` 在全部套餐文件里三项相同。没有 `plans/` 目录不是错误。
- 词条：`related` 指向的词条存在。没有 `terms/` 目录不是错误。
- 随日期变化的事（活动价过期、实测或核实超过 45 天、引用的模型已下线、模型 `shutdown_date` 已过但状态仍为 `active` 或 `deprecated`）不是校验错误，由 `go run ./cmd/check --stale` 报告。

## 标准格式

两空格缩进、LF 换行、文件末尾一个换行；字段按上表顺序；数值与字符串按 JavaScript `JSON.stringify` 的写法（`2` 而不是 `2.0`，`1e-7` 而不是 `0.0000001`，中文与 `<>&` 原样不转义）。手写时不必在意，提交前运行 `go run ./cmd/check --fix` 即可。

套餐文件的键顺序同样以 Go 结构体声明顺序为准（即上文各表的顺序）。`--fix` 除重排键外，只把 `prices` 里的 `list` 移到最前、把 `quota.windows` 按窗口顺序排序，并重算已有 `estimates[]` 的 `factor`、整体重新生成它们的 `entries`；不碰 `measurements[]`；档位、模型、扣费、实测行的顺序保持原样，由校验报告。
