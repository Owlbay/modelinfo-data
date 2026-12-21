package model

// 套餐（plans/*.json）：一个文件一个套餐产品，档位在 tiers[]。
// 产品级与档位级的字段属于目录层（官方来源）；measurements[] 是团队实测、estimates[] 是按额度比例的推算，
// 两者是对「每个数值都能在官方页面找到」的明确例外。字段含义见仓库的 docs/fields.md。
//
// 与其他种类相同：结构体字段的声明顺序就是键的标准顺序；带 omitempty 的字段可以省略，其余字段都必须出现
// （未知写 null 或空数组）。
// 需要区分 null 与空数组的字段用指向切片的指针（null = 未核实，[] = 没有或全部）。

// Plan 是一个套餐产品的完整数据。
type Plan struct {
	ID           string            `json:"id"`
	Object       string            `json:"object"`
	Name         string            `json:"name"`
	OwnedBy      string            `json:"owned_by"`
	Provider     *string           `json:"provider"`
	Kind         string            `json:"kind"`
	Market       string            `json:"market"`
	Use          string            `json:"use"`
	URL          *string           `json:"url"`
	Access       PlanAccess        `json:"access"`
	Tiers        []PlanTier        `json:"tiers"`
	Models       *[]PlanModel      `json:"models"` // null = 整份未核实；[] = 官方明确不含模型调用
	Deductions   []PlanDeduction   `json:"deductions"`
	Rules        []string          `json:"rules"`
	Measurements []PlanMeasurement `json:"measurements"`
	Estimates    []PlanEstimate    `json:"estimates"`
	VerifiedAt   *string           `json:"verified_at"`
	Sources      []Source          `json:"sources"`
}

// PlanAccess 是套餐的接入方式。
type PlanAccess struct {
	Endpoints []PlanEndpoint `json:"endpoints"`
	APIKeyURL *string        `json:"api_key_url"`
	DocsURL   *string        `json:"docs_url"`
	UsageURL  *string        `json:"usage_url"`
	Tools     []PlanTool     `json:"tools"`
}

// PlanEndpoint 是套餐专用的一个接入点。
type PlanEndpoint struct {
	Region   *string `json:"region"`
	Protocol *string `json:"protocol"`
	BaseURL  string  `json:"base_url"`
}

// PlanTool 是官方给出接入说明的一个编程工具。
type PlanTool struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// PlanTier 是一个档位：各自的价格形态与额度。
type PlanTier struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Status string      `json:"status"`
	Prices []PlanPrice `json:"prices"`
	Quota  *PlanQuota  `json:"quota"`
}

// PlanPrice 是档位的一种官方价格形态；amount 是该付款周期一次支付的总额。
type PlanPrice struct {
	Kind      string  `json:"kind"`
	Currency  string  `json:"currency"`
	Amount    float64 `json:"amount"`
	Period    string  `json:"period"`
	PerSeat   bool    `json:"per_seat"`
	Condition *string `json:"condition"`
	Until     *string `json:"until"`
}

// PlanQuota 是档位的额度。
type PlanQuota struct {
	Unit        string       `json:"unit"`
	Label       string       `json:"label"`
	Approximate bool         `json:"approximate"`
	Windows     []PlanWindow `json:"windows"`
}

// PlanWindow 是一个限制窗口的额度。
type PlanWindow struct {
	Window string  `json:"window"`
	Amount float64 `json:"amount"`
}

// PlanModel 是套餐里的一个可用模型。
type PlanModel struct {
	Model        *string   `json:"model"`
	Label        string    `json:"label"`
	CallIDs      []string  `json:"call_ids"`
	Tiers        *[]string `json:"tiers"` // [] = 全部档位；null = 适用档位未核实
	Capabilities []string  `json:"capabilities"`
	Evidence     string    `json:"evidence"`
	Source       *string   `json:"source"`
}

// PlanDeduction 是一条扣费单价：每单位用量从额度里扣多少（单位为本产品的额度单位）。
type PlanDeduction struct {
	Model      *string  `json:"model"`
	Label      string   `json:"label"`
	Per        string   `json:"per"`
	Tiers      []string `json:"tiers"` // [] = 全部档位
	Role       string   `json:"role"`
	Condition  *string  `json:"condition"`
	Until      *string  `json:"until"`
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
	Amount     *float64 `json:"amount"`
}

// PlanMeasurement 是某个档位最近一轮的团队实测（实测层）。它是评测库的导出件，不手写：
// 由导出工具从评测库的 results 视图生成，--fix 也不改它的内容。
type PlanMeasurement struct {
	Tier       string      `json:"tier"`
	MeasuredAt string      `json:"measured_at"` // 该档位全部样本里最晚的测量日期，只到日
	Suite      string      `json:"suite"`       // 题库版本（日期），不晚于 measured_at
	Method     string      `json:"method"`      // 公开方法文档 docs/plan-quota.md 的版本
	Entries    []PlanEntry `json:"entries"`
	Usage      []PlanUsage `json:"usage,omitempty"` // 基准一套的 Token 用量；可省略（缺失时不校验与行的对应）
}

// PlanUsage 是一轮实测里一个模型的原厂基准跑完一套（三题）的 Token 用量，只取决于（题库版本, 基准模型）。
// 每个有 comparison 为 matched 或 proxy 且 basis 不是 pending 的行的模型恰好一项，顺序为该模型在 entries 里
// 首次出现的顺序；proxy 行记被借用版本的基准用量。缓存写入不单列，计入 input。
type PlanUsage struct {
	Model     string `json:"model"`      // 规范模型 ID，等于某些行的 entries[].model
	Input     int64  `json:"input"`      // 未命中缓存的输入 Token，正整数
	CacheRead int64  `json:"cache_read"` // 缓存读 Token，非负整数
	Output    int64  `json:"output"`     // 输出 Token，正整数
}

// PlanEntry 是一轮实测中的一行：一个（模型, 计费状态, 适用时段）的 30 天套数与等价金额。
// 各行假设独占额度，不能相加；哪一行参与比较由消费方按 basis、gift、起止日期决定。
type PlanEntry struct {
	Model      string   `json:"model"`
	Comparison string   `json:"comparison"` // 与原厂基准怎么比，见 PlanComparisons
	State      string   `json:"state"`      // 计费状态，评测库原文，只给人看
	Period     string   `json:"period"`     // 适用的计费时段，评测库原文（北京时间），不是测量时刻
	Basis      string   `json:"basis"`      // 这一行的依据，见 PlanBases
	Starts     *string  `json:"starts"`     // YYYY-MM-DD 或 YYYY-MM-DDTHH:MM（北京时间）；null 为未登记
	Ends       *string  `json:"ends"`       // 写法同上；只有日期时含当天，精确到分钟时不含该分钟
	Gift       bool     `json:"gift"`       // 是否计入限时加赠的额度
	Caveat     *string  `json:"caveat"`     // 不据此排高低的原因类别，见 PlanCaveats；null 为没有
	Currency   string   `json:"currency"`
	Sets30d    *float64 `json:"sets_30d"`             // 30 天套数；basis 为 pending 时为 null
	Amount30d  *float64 `json:"amount_30d,omitempty"` // 遗留字段：按测量时原厂成本的 30 天金额；可省略或为 null，有值时只能是 matched、proxy 且非 pending 的行
}

// PlanEstimate 是一个没有实测的档位，以同产品一个已实测档位为锚、按 30 天有效额度之比推算（推算层）。
// factor 与 entries 由 go run ./cmd/check --fix 生成，不手填；人只写 tier、anchor、basis、note。
type PlanEstimate struct {
	Tier    string              `json:"tier"`
	Anchor  string              `json:"anchor"`
	Basis   string              `json:"basis"`
	Factor  float64             `json:"factor"`
	Note    *string             `json:"note"`
	Entries []PlanEstimateEntry `json:"entries"`
}

// PlanEstimateEntry 是推算的一行，与实测行同形：镜像锚那一轮的一行，sets_30d 乘 factor；锚行有 amount_30d 时它也乘 factor。
type PlanEstimateEntry = PlanEntry

// DecodePlan 严格解析一个套餐文档：未知字段、JSON 之后的多余内容都报错（重复键由 CheckPlan 的语法检查报告）。
// 只解码，不校验取值。
func DecodePlan(data []byte) (Plan, error) {
	var p Plan
	err := strict(data, &p)
	return p, err
}
