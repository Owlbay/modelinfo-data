package model

// 套餐（plans/*.json）：一个文件一个套餐产品，档位在 tiers[]。
// 产品级与档位级的字段属于目录层（官方来源）；measurements[] 是团队实测、estimates[] 是按额度比例的推算，
// 两者是对「每个数值都能在官方页面找到」的明确例外。字段含义见仓库的 docs/fields.md。
//
// 与其他种类相同：结构体字段的声明顺序就是键的标准顺序；套餐的全部字段都必须出现（未知写 null 或空数组）。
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

// PlanMeasurement 是某个档位最近一轮的团队实测（实测层）。
type PlanMeasurement struct {
	Tier         string      `json:"tier"`
	MeasuredAt   string      `json:"measured_at"`
	Method       string      `json:"method"`
	Client       *string     `json:"client"`
	Period       *string     `json:"period"`
	Verification *string     `json:"verification"`
	Note         *string     `json:"note"`
	Entries      []PlanEntry `json:"entries"`
}

// PlanEntry 是一轮实测中一个模型的结果。
type PlanEntry struct {
	Model        string            `json:"model"`
	Condition    *string           `json:"condition"`
	Currency     string            `json:"currency"`
	Amount30d    *float64          `json:"amount_30d"`
	OtherStates  []PlanState       `json:"other_states"`
	Scenarios    []PlanScenario    `json:"scenarios"`
	Windows      []PlanEntryWindow `json:"windows"`
	Binding      *string           `json:"binding"`
	Intervals    *int64            `json:"intervals"`
	CacheHitRate *float64          `json:"cache_hit_rate"`
	MaxChange    *float64          `json:"max_change"`
	Flags        []string          `json:"flags"`
	Note         *string           `json:"note"`
}

// PlanState 是标准口径下的另一种计费状态的结果（不是优惠）。
type PlanState struct {
	Condition string   `json:"condition"`
	Amount30d *float64 `json:"amount_30d"`
}

// PlanScenario 是一个优惠情景的结果，不并入主值。
type PlanScenario struct {
	Kind      string   `json:"kind"`
	Label     *string  `json:"label"`
	Amount30d *float64 `json:"amount_30d"`
	Until     *string  `json:"until"`
}

// PlanEntryWindow 是一个适用窗口的等价金额与折成 30 天的金额。
type PlanEntryWindow struct {
	Window    string   `json:"window"`
	Amount    *float64 `json:"amount"`
	Amount30d *float64 `json:"amount_30d"`
}

// PlanEstimate 是一个没有实测的档位，以同产品一个已实测档位为锚、按 30 天有效额度之比推算（推算层）。
// factor 与各行金额由 go run ./cmd/check --fix 计算，不手填。
type PlanEstimate struct {
	Tier    string              `json:"tier"`
	Anchor  string              `json:"anchor"`
	Basis   string              `json:"basis"`
	Factor  float64             `json:"factor"`
	Note    *string             `json:"note"`
	Entries []PlanEstimateEntry `json:"entries"`
}

// PlanEstimateEntry 是推算的一行：锚行 amount_30d × factor。
type PlanEstimateEntry struct {
	Model     string  `json:"model"`
	Currency  string  `json:"currency"`
	Amount30d float64 `json:"amount_30d"`
}

// DecodePlan 严格解析一个套餐文档：未知字段、JSON 之后的多余内容都报错（重复键由 CheckPlan 的语法检查报告）。
// 只解码，不校验取值。
func DecodePlan(data []byte) (Plan, error) {
	var p Plan
	err := strict(data, &p)
	return p, err
}
