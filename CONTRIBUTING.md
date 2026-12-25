# 贡献指南

感谢你帮忙维护 ModelInfo 的数据！本仓库是 [modelinfo.dev](https://modelinfo.dev) 与 `https://modelinfo.dev/v1/models` 的**唯一数据来源**：PR 合并到 `main` 后会自动导入线上。

> **English summary** — This repo is the single source of truth for modelinfo.dev. One JSON file per model in `models/`, vendors in `vendors/`, API providers in `providers/`. Every value must be found on an **official vendor/provider page** listed in `sources`; third-party aggregators (OpenRouter, models.dev, Artificial Analysis, Wikipedia, …), code hosting (GitHub) and social media don't count. The first source must be the vendor's own model detail page and equal `info.docs`; `info.description` quotes that page's full description. If the official page doesn't say, write `null` (or `[]`) — never guess, never fill in 0. Prices are listed in every currency the vendor officially publishes, primary currency first, never converted. Plans (Token Plan, Coding Plan, subscriptions) live in `plans/`, one file per product, under the same official-source rule; third-party comparison tables are leads only. The `measurements[]` section is exported by the maintainers from an internal evaluation ledger and must not be hand-edited (open an issue if a measurement looks wrong); `estimates[]` is generated from it by `go run ./cmd/check --fix`. Glossary terms (LLM slang and jargon) live in `terms/`, one file per term, in both Chinese and English; `sources` may be empty there, but is required whenever the text says who coined a term, cites a paper or gives an official definition. Before opening a PR run `go run ./cmd/check --fix` (Go 1.23+) and keep one kind of change per PR. Field reference: [docs/fields.md](docs/fields.md). Issues and PRs in English are welcome.

## 目录

- [基本原则](#基本原则)
- [常见改动](#常见改动)：新增模型 · 更新价格 · 标记弃用或下线 · 新增厂商或供应商 · 新增或更新套餐 · 新增或修改词条
- [来源规则](#来源规则)
- [数据约定](#数据约定)
- [提交前检查](#提交前检查)
- [定期复核](#定期复核)
- [模型名对不上怎么办](#模型名对不上怎么办)
- [PR 审核标准](#pr-审核标准)

## 基本原则

1. **每个数值都能在 `sources` 列出的官方页面找到。** 来源必须是模型厂商或供应商的官方页面，第三方聚合站不算。
   - **例外（套餐）**：`plans/` 里的 `measurements[]`（团队实测）由维护团队从内部评测库导出，依据是公开的方法文档 [docs/plan-quota.md](docs/plan-quota.md)，数值在官方页面上找不到；它是导出件，不接受手改，实测有误请开 issue。`estimates[]`（按额度比例推算）由维护团队建项、`go run ./cmd/check --fix` 生成；你改了档位 `quota` 后 `--fix` 重算出的 `factor` 与各行可以随 PR 提交，但不新增、不删除推算项。套餐的其余部分（目录层）完全遵守本条。
   - **例外（词条）**：`terms/` 里的黑话是约定俗成的说法，没有官方页面，`sources` 可以为 `[]`；但写到「谁提出、哪篇论文、官方怎么定义」时必须列来源。
2. **未知写 `null` 或 `[]`，不推算、不填 0。** 不从模型名、相近模型、SDK 用法推断数值；官方只给计算规则时写 `null`。
3. **价格只列官方币种，不换算汇率。** 有 USD 时 USD 在前，其余主币种在前；分时段、阶梯价只记标准价（取最低一档）。结构化分档、分模态、会话状态、Batch/Priority/Flex 等细节写入可省略的 `price_details`（见 [docs/fields.md](docs/fields.md#pricedetail)）；本格式合并、发版并且应用升级之前，不要在数据文件中使用新字段。
4. **一个 PR 一类改动。** 例如「新增 3 个 Mistral 模型」或「按 OpenAI 价格页更新 5 个模型价格」，不要把新增、调价、改格式混在一起。

## 常见改动

字段的完整含义与取值见 [docs/fields.md](docs/fields.md)。在 VS Code 中打开本仓库会自动获得字段补全与提示（见 [README](README.md#编辑器支持)）。

### 新增模型

1. 确认厂商已在 `vendors/`、供应商已在 `providers/` 中；没有就先新建（见[下文](#新增厂商或供应商)）。
2. 复制同一厂商的一个相近模型文件为 `models/<id>.json`，**文件名与 `id` 一致**。`id` 用厂商的稳定模型 ID；带日期的快照 ID、`-latest` 等放进 `aliases`，不另建文件。
3. 逐个字段对照官方页面填写；查不到的写 `null` 或 `[]`，不要保留复制来的旧值。`category` 按 [docs/fields.md](docs/fields.md#category) 的「专用优先」顺序选一个；`features` 只标官方文档明确写出的能力（见 [Features](docs/fields.md#features)），依据页面列进 `sources`。`category` 每个模型都要写（测试会检查），拿不准时在 PR 中说明取舍。`weights` 每个模型也都要写（测试会检查），按官方页面判定 `open` / `closed` / `unknown`，规则见 [docs/fields.md](docs/fields.md#weights)。
4. `sources` 列出你用到的每个官方页面，模型详情页排第一并与 `info.docs` 相同；`retrieved_at` 与 `info.verified_at` 写今天的日期。
5. 运行 `go run ./cmd/check --fix`。

收录范围：在模型厂商自家官方 API 上可调用（或曾经可调用、已下线）的模型，所有类型都收（对话、推理、视觉、代码、向量、重排、OCR、审核、图像、视频、音频）。需要审批、邀请或加入特定计划才能调用的模型也收录，前提是官方公开了它的 API 模型 ID。

厂商官方发布、可公开下载的开源权重模型，没有官方 API 也收录：`prices` 与 `providers` 写 `[]`，不用第三方托管平台的接入点或价格代替；以后有了官方 API 再补。既没有公开 API 模型 ID、也没有公开权重的不收录。

### 更新价格

1. 打开厂商官方价格页，按页面修改 `prices`：每个币种一项，有 USD 时 USD 在前（`--fix` 会自动调整），其余主币种在前；单价单位与 `unit` 一致（Token 计价用每百万 Token：每千 Token 的价格 × 1000）。
2. 官方新增了币种就加一项，取消了就删掉；**不要**用汇率换算出其他币种。
3. 促销价、夜间折扣、套餐价不用；按长度或分辨率分档时取最低一档的标准价。
4. 现行价格页不再列价时，记官方最后公布的标准价，来源注明存档与日期；仅按企业合同定价的不记，写 `[]`。
5. 把价格页加入或更新到 `sources`（`retrieved_at` 为今天），更新 `info.verified_at`。
6. 若某个供应商（如云平台）的价格与模型不同，写在该 `providers[]` 项的 `prices` 中。

### 标记弃用或下线

- **已宣布下线但仍可调用**：`info.status` 改为 `deprecated`，把写明下线计划的官方公告或弃用页加入 `sources`。
- **没有下线公告**：官方现行模型列表和价格页都已不列该模型，或只对新用户停用、老用户仍可调用时，`info.status` 改为 `deprecated`，把能看出这一点的现行官方页面加入 `sources`；两处中仍有一处列出的，保持原状态。
- **已下线**：官方写明已停用，或官方接口明确返回该模型已下线时，`info.status` 改为 `retired`，把写明下线的官方页面加入 `sources`。**不要删除文件**，其余字段保留下线前的官方值。
- **生命周期日期**（格式 PR 合并、发版并且应用升级之后才填写）：可省略的 `info.lifecycle` 记录 `deprecation_notice_date`、`shutdown_date`、`replacement`、`source`；各快照另写可省略的 `snapshot_lifecycle`，不改 `aliases`。允许 `status: "active"` 且已填写 `shutdown_date`（已宣布但尚未停用）。`shutdown_date` 早于今天且状态仍为 `active` 或 `deprecated` 时，普通校验不报错，由 `go run ./cmd/check --stale` 提示。字段含义与示例见 [docs/fields.md](docs/fields.md#lifecycle)。
- 官方页面已撤下时，可用该网址在 [web.archive.org](https://web.archive.org) 的存档快照作来源，`title` 注明「存档」与原网址。

### 新增厂商或供应商

- 厂商：`vendors/<id>.json`，`{id, name, url, icon?, country?}`，`url` 为官网。`country` 是运营总部所在国家/地区的 ISO 3166-1 alpha-2 代码（如 `US`、`CN`），注册地、机房不算；依据网址写在 PR 中，查不到官方依据就省略。见 [docs/fields.md](docs/fields.md#模型厂商-vendorsidjson)。
- 供应商：`providers/<id>.json`，`{id, name, url, owned_by}`，`owned_by` 为所属厂商 ID（没有写 `null`）。可选 `api_key_url`（获取 API Key 的官方页面）、`docs_url`（官方 API 文档首页）；国内站/国际站入口不同时用 `sites` 按 `base_url` 主机区分，见 [docs/fields.md](docs/fields.md#site)。这些地址同样只用官方页面，并在 PR 中列出。
- ID 只用小写字母、数字与 `-`，与文件名一致。

### 新增或更新套餐

套餐（Token Plan、Coding Plan、编程工具会员、加量包）一个产品一个文件：`plans/<产品 id>.json`，字段见 [docs/fields.md](docs/fields.md#套餐-plansidjson)。**每个场景都先打开官方页面，再改文件。**

| 场景 | 怎么改 |
|---|---|
| 官方调价 | 改对应档位 `prices[]` 里那几项的 `amount`；月付、季付、年付各是一项，写该周期一次支付的总额，不折成每月。实测与推算不动 |
| 活动价上线 | 在档位 `prices[]` 加一项，`kind` 选 `campaign`（或 `first_month`、`first_purchase`、`new_customer`），必须写 `condition` 或 `until`。活动改的是扣费单价时，加一条 `role: promo` 的扣费行并写 `until` |
| 活动到期 | 打开官方页：已结束就删掉那一项；延期就改 `until`；变成常态价就改标价并删掉活动项。实测行里到期的状态（`entries[].ends` 已过）不在这里删，由维护团队在内部评测库更新计价规则后重新导出 |
| 新增档位 | 在 `tiers[]` 里按状态分段（在售、仅续订、停售）、标价从低到高插入一项，ID 为 `<产品 id>-<简称>`；模型或扣费按档位不同的，更新对应行的 `tiers`。不要自己加推算项 |
| 模型增减 | 增加：`models[]` 加一项（`evidence`、`source` 必填，取法与映射规则见 [docs/fields.md](docs/fields.md#可用模型怎么取)）；官方扣费表里有它就加 `deductions[]`；然后查同一出售方的兄弟产品是否也要加：`grep -l '"owned_by": "<出售方>"' plans/*.json`。下线：官方公告已下线就从 `models[]`、`deductions[]` 删除，只公告了日期就保留并在 `rules` 写明日期；该模型有实测行的，由维护团队处理后重新导出（不手改实测行）；查哪些套餐引用了某个模型：`grep -l '"model": "<模型 id>"' plans/*.json` |
| 额度或扣费调整 | 改 `tiers[].quota` 或 `deductions[]`。该产品已有的实测是在旧额度或旧扣费下测的，要在同一个 PR 里处理：在 PR 里说明，审核者在合并前重新导出，或整项删除该档位的实测及以它为锚的推算、等下一次导出恢复；你跑 `--fix` 重算出的推算（`factor` 与各行）照常提交 |
| 仅续订 | 把档位的 `status` 改为 `renewal_only`，挪到在售档位之后；`sources` 加写明「新用户不可购买、老用户可续订」的官方页面。ID 不变 |
| 停售 | `status` 改为 `discontinued`，挪到最后；`sources` 加写明停售的官方页面或其存档。ID 不变，不删档位，文件保留；其余字段保留停售前的官方值。该档位的实测与推算由维护团队删除 |
| 新增产品 | 确认出售方在 `vendors/`（没有就先单独开 PR 加）；复制一个同类产品文件改名为 `plans/<id>.json`，**清空全部数值**后逐字段对照官方页面填写，查不到的写 `null` 或 `[]`；`rules` 自己写；`market`、`use` 必填；`measurements`、`estimates` 写 `[]` |
| 整份复核 | 把 `sources` 里的页面逐个打开，逐字段过一遍；有改动照上面各行处理；全部看完后把 `verified_at` 与各 `sources[].retrieved_at` 改成当天。没有任何数值变化的复核也要提交（只改日期） |

每个场景的通用三步：

1. **更新 `sources`**：用到的官方页面都列进去，`retrieved_at` 写今天。**局部更新**（比如只按价格页调价）只改所用页面的 `sources[].retrieved_at`，不动 `verified_at`；只有**整份核对**才改 `verified_at`。
2. **运行 `go run ./cmd/check --fix`**：格式化并重算推算；再用 `go run ./cmd/check plans/<产品 id>.json` 只看这个文件的问题。
3. **一个 PR 一类改动**，描述里列出核对过的官方页面。

### 新增或修改词条

词条是大模型圈的黑话与术语，显示在 modelinfo.dev 的「知识速览」页。一条一个文件：`terms/<id>.json`，字段与长度上限见 [docs/fields.md](docs/fields.md#词条-termsidjson)。

1. 先搜一遍有没有收录：`grep -rl "<词>" terms/`。只是另一种叫法时，加进已有词条的 `aliases`，不另建文件。
2. 新建 `terms/<id>.json`，**文件名与 `id` 一致**。`id` 用英文义（如 `distillation`），只用小写字母、数字与 `-`；合并后不再改，分享链接用它。
3. 按下面的写法要求写中文，再写 `translations.en`。中英文都必填；英文按英文读者的习惯写，不逐字翻译。
4. `related` 只写已有词条的 `id`（可以是同一个 PR 里新增的）；没有写 `[]`。
5. `updated_at` 写今天。修改已有词条的内容时也要更新它。
6. 运行 `go run ./cmd/check --fix`；再用 `go run ./cmd/check terms/<id>.json` 只看这个文件的问题。

写法要求：

- 先说人话，再补原理；读者没有技术背景也能看懂 `summary`。
- 一个词有「本义」和「圈内用法」时，两个都写清楚（如「蒸馏」「开源」）。
- 灰色话题（越狱、逆向、号池、拼车、中转站）只解释含义与风险，不写做法，不列站点。
- 不点名贬损具体厂商或模型；「降智」这类没有定论的说法，写明是用户感受还是已证实的事实。
- 不写会过期的数值（价格、榜单名次、上下文长度）。
- `body` 是纯文本，不用 Markdown 与 HTML；要分段就在数组里多写一项。

来源：没有可查证的事实时写 `[]`。写到谁提出、哪篇论文、官方怎么定义时，打开原页面核实后列进 `sources`（`{title, url}`，`https://` 网址）；核实不了就不写这句话。

## 来源规则

本节针对模型、厂商、供应商与套餐；词条的来源见[新增或修改词条](#新增或修改词条)。

**算作官方来源：** 模型厂商或供应商的官方文档、模型页、价格页、更新日志、官方公告与博客、上述页面在 web.archive.org 的存档。厂商官方 Hugging Face 组织下的模型卡只在官网没有写明时使用。

**不算：** github.com、gitcode.com 等代码托管站（包括厂商自己的组织），models.dev、ai-sdk.dev 等 SDK 目录，x.com 等社交媒体（包括厂商自己的账号），OpenRouter、Artificial Analysis、LLM Stats、LMArena 等聚合站或榜单，维基百科，新闻报道，个人博客与社交媒体转述，第三方 API 网关的价格页。它们可以作为线索，但数值必须回到官方页面确认。`go run ./cmd/check` 会拒绝这些域名。`api.sdk` 也一样：可以拿包仓库、SDK 目录当线索，但不写进 `sources`。

**第一条来源是模型详情页**：厂商官网专门介绍这个模型的页面，例如 `https://console.volcengine.com/ark/region:cn-beijing/model/detail?Id=doubao-seed-character`。`info.docs` 写同一个网址，`check` 会核对两者一致。没有专属页时，用官网上介绍它的模型列表或系列页；价格页、弃用公告排在后面。

**套餐的官方来源**：出售方自己的套餐页、文档、价格页、活动页、公告，及其在 web.archive.org 的存档。需要登录的控制台页面只能作 `api_key_url`、`usage_url`，不能作数值的来源。第三方整理的表格、对照文章、社区帖子、媒体报道**不算，只能当线索**，数值必须回到官方页面确认，确认不了就写 `null`。`rules`、`condition` 这类文字对照官方页面自己写，不复制第三方整理的文字。活动价必须有 `condition` 或 `until`，否则读者分不清它和标价。

**没有官方来源的值写 `null`。** 宁缺毋滥：一个 `null` 比一个来路不明的数字有用。

## 数据约定

- **发布日期**：取模型首次公开发布日（含公开预览、开放权重；只向获批客户开放的不算），只用官方明确写出的日期（`info.release_date` 与 `created` 必须一致）；只有月份时都写 `null`。
- **上下文**：文档写了精确数字就照录；只写 "128K"、"1M" 这类缩写时，按该厂商的口径换算（例如 OpenAI、Anthropic 1K = 1000；Google、DeepSeek、Mistral、百度、字节 1K = 1024；同一条记录里的精确数字表明按 1000 计的按 1000，例如百度 `qianfan-correct` 写「8k … [2，8000]」），依据页面写进 `sources`。拿不准就写 `null` 并在 PR 中说明。
- **推理**：`reasoning.supported` 只有官方明确说明时才写 `true` / `false`；`reasoning.efforts` 只写 API 可传的确切取值。
- **功能与协议**：`features` 与 `api.types` 只列文档明确支持的；不能从同系列其他模型外推。
- **接口地址**：`providers[].endpoints` 只写文档给出的路径；HTTP 用 `https://`，WebSocket 用 `wss://` 与 `WS`，不同协议拆成两个 provider。
- **官方信息自相矛盾**（如输入上限大于上下文）：冲突值写 `null`，在 PR 中说明，不自行修正。
- **简介与译文**：`info.description` 照录模型详情页上的完整描述，不缩写、不改写；详情页没有描述时，才用其他官方页面的介绍；译文写在 `translations.zh` / `translations.en`，只翻译不增删。

## 提交前检查

需要 [Go 1.23+](https://go.dev/dl/)，不需要安装其他依赖：

```sh
go run ./cmd/check --fix   # 改写为标准格式（字段顺序、缩进、数值写法）并校验全部数据
go run ./cmd/check         # 只校验，不改文件（CI 跑的就是这个）
go test ./...              # 修改了 Go 代码或 schema 时
```

`check` 会检查：JSON 语法、缺少或多余的字段、字段顺序、取值（枚举、日期格式、正整数、价格非负……）、`created` 与发布日期一致、文件名等于 `id`、引用的厂商、供应商和词条存在、模型 ID 与别名不冲突、来源是官方页面、第一条来源与 `info.docs` 相同、文件为标准格式。错误会指出文件、行号与字段，例如：

```
models/grok-3.json:5: owned_by：厂商 x-ai 不存在
models/qwen3.8-max.json:1: 缺少字段 name
```

PR 上的 CI 会把同样的错误标注到对应文件的对应行。

没有 Go 环境也可以提 PR：CI 会告诉你哪里不对；格式问题维护者可以帮忙修。

## 定期复核

套餐的价格、活动、模型清单会随官方页面变化。维护者每周运行一次：

```sh
go run ./cmd/check --stale
```

它**不是校验**：有待处理项时退出码仍为 0，CI 的 `check` 也不带它；只是列出该回去看官方页面的条目（行格式与普通校验相同：`文件:行: 字段：原因`）。七类：

| 类别 | 条件 | 怎么处理 |
|---|---|---|
| 目录层待核对 | `verified_at` 距今超过 45 天 | 「新增或更新套餐」的整份复核 |
| 待复测 | `measurements[].measured_at` 距今超过 45 天 | 维护团队安排复测，结果从内部评测库重新导出 |
| 活动到期 | 价格、扣费的 `until` 早于今天；实测行 `basis` 为 `policy`、`conditional`、`announced` 且 `ends` 的日期早于今天（截止当天不报，带时分时只比日期）；实测行 `basis` 为 `announced` 且 `starts` 的日期不晚于今天（预告已到生效日） | 价格与扣费按「活动到期」：已结束就删、延期就改 `until`、变常态就改标价。实测行由维护团队在内部评测库更新后重新导出，不在这里手改 |
| 模型下线 | 套餐的模型清单、扣费或实测行引用的模型在 `models/` 里已是 `deprecated` 或 `retired` | 去套餐官方页确认是否仍可用，按「模型增减」处理；实测行由维护团队处理后重新导出 |
| 可补映射 | `model: null` 的行，其 `label` 或 `call_ids` 现在对上了某个模型的 ID 或别名 | 把 `model` 填成提示的规范 ID |
| 可补推算 | 非停售档位既无实测也无推算，而同产品有满足推算条件、且至少有一行可镜像的实测档位 | 维护团队决定是否加推算项 |
| 模型停用 | `info.lifecycle.shutdown_date` 早于今天，且 `info.status` 仍为 `active` 或 `deprecated` | 打开官方弃用页，确认后把状态改为 `deprecated` 或 `retired` |

可以加文件名只看某几个文件；`--days N` 改阈值，`--today YYYY-MM-DD` 用于复现。

## 模型名对不上怎么办

套餐文档里的模型名常常对不上 modelinfo 的模型 ID（带日期的快照、渠道写法、路由别名）。映射规则见 [docs/fields.md](docs/fields.md#可用模型怎么取)，流程是：

1. 先按那五条顺序判断，能对上规范 ID 就填；写成了别名时校验会报错并给出规范 ID，照着改。
2. 是已有模型的快照或渠道写法、但 `models/` 里还没有这个别名：**不要等**。套餐文件里先写 `model: null`，保留 `label` 与 `call_ids`，照常提交。
3. 别名另开一个只改 `models/<id>.json` 的 PR：补 `aliases` 并附模型厂商的官方来源。
4. 别名 PR 合并后，`--stale` 会把那一行列为「可补映射」；下次维护这个文件时把 `model` 填上。路由别名（`Auto`、`ark-code-latest`）、平台自定义档名永远是 `null`，不必处理。

## PR 审核标准

维护者会逐项确认：

- [ ] 每个新增或修改的数值都能在 PR 中给出的官方来源页面找到（审核者会打开链接核对）。
- [ ] 没有推算值：查不到的是 `null` / `[]`，而不是估计值或 0。
- [ ] 价格币种与官方一致，没有汇率换算；取的是标准价。
- [ ] `sources[].retrieved_at`、`info.verified_at` 已更新（套餐：局部更新只改所用页面的 `sources[].retrieved_at`，整份核对才改 `verified_at`）。
- [ ] 套餐：活动价都有 `condition` 或截止日 `until`。
- [ ] 套餐：模型清单的每一项都有 `evidence` 与 `source`（`measured` 除外）。
- [ ] 套餐：没有手改 `measurements[]`（实测是从内部评测库导出的，不接受手改）；改了额度或扣费表的 PR，已在说明里写明，由维护者处理该产品的实测与推算。
- [ ] 词条：符合[写法要求](#新增或修改词条)，中英文意思一致；写到出处、论文、官方定义的都有来源，链接能打开。
- [ ] CI 通过（`go run ./cmd/check`）。
- [ ] 一个 PR 只包含一类改动，标题说明改了什么，例如 `数据：收录 Mistral Medium 4` 或 `data: update GPT-5 prices`。

`main` 分支受保护：所有改动都要通过 PR，`check` 通过并经维护者（CODEOWNERS）批准后才能合并。合并后几秒内线上自动更新（webhook 触发；万一丢失，5 分钟内兜底同步）。发现线上数据有误但不方便改？请[提 Issue](https://github.com/Owlbay/modelinfo-data/issues/new/choose)。

## 许可

提交到本仓库的贡献以 [CC BY 4.0](LICENSE) 发布。

## 维护者：Go 包与工具

`model`、`jsonx` 两个包（`github.com/Owlbay/modelinfo-data/model`）是数据格式的权威定义，modelinfo 应用直接引用。修改格式时：

1. 改 `model/model.go`（套餐是 `model/plan.go`，词条的定义与校验都在 `model/term.go`；字段顺序即标准顺序）与 `model/validate.go`；
2. 同步 `schema/*.schema.json` 与 `docs/fields.md`；`go test ./schema` 会检查 schema 的字段、必填项与枚举是否与 Go 一致，并用 schema 校验全部数据；
3. 公开接口 `/v1/models` 的字段只增不改。
4. 给已有种类**加字段**时不能直接要求必填：线上应用用固定版本的 `model` 包严格解码，数据合并后几秒就同步。顺序是：先以**可省略**字段（Go 里带 `omitempty`）发格式 PR 与新版本，现有数据不动；应用升级依赖并发布；之后才合并使用新字段的数据。要改成必填时，等全部文件都有了它，再按同样的顺序走一遍。删字段或改字段含义反过来：先让数据不再使用它，再发版删除。给已有枚举**加取值**也按这个顺序。已按此加入的有 `info.lifecycle`、`snapshot_lifecycle`、`price_details`、`prices[].unit` 的 `1M_bytes`、模型的 `category`、厂商的 `country`、`features` 的 8 个新取值与模型的 `weights`；格式 PR 只改格式、校验、schema 与文档，不改任何现有数据文件。
