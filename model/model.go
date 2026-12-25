// Package model 定义 ModelInfo 数据仓库（github.com/Owlbay/modelinfo-data）的数据格式与校验：
// 模型（models/*.json）、模型厂商（vendors/*.json）、供应商（providers/*.json）。
//
// 结构体字段的声明顺序就是数据文件中键的标准顺序；带 omitempty 的字段可以省略，其余字段必须出现
// （未知值写 null 或空数组）。字段含义见仓库的 docs/fields.md。
//
// 单个文档：Check（= 语法 + Shape + Decode + Validate）；整个目录：LoadDir / Load（另查文件名、
// 跨文件引用、别名冲突与标准格式）；标准格式：Format。只依赖标准库。
package model

// Price 是一种币种的官方标价。
type Price struct {
	Currency   string   `json:"currency"`
	Unit       string   `json:"unit"`
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

// Limits 是 Token 上限。
type Limits struct {
	Context *int64 `json:"context"`
	Input   *int64 `json:"input"`
	Output  *int64 `json:"output"`
}

// Modalities 是输入、输出模态。
type Modalities struct {
	Input  []string `json:"input"`
	Output []string `json:"output"`
}

// Weights 是模型权重的公开情况与开源协议。写出时 status 与 license 都必须出现。
// status 为 open 时 license 为官方协议名称，官方未写出协议名时为 null；
// status 为 closed 或 unknown 时 license 必须为 null。协议页写入已有 sources，不另设字段。
type Weights struct {
	Status  string  `json:"status"`  // open 开源 · closed 闭源 · unknown 未知
	License *string `json:"license"` // 开源协议的官方名称；闭源、未知或官方未写出协议名时为 null
}

// Lifecycle 是模型的弃用与下线计划。各字段均可省略；未知或官方未宣布时省略整个对象。
type Lifecycle struct {
	DeprecationNoticeDate *string  `json:"deprecation_notice_date,omitempty"` // 官方发出弃用/下线通知的日期 YYYY-MM-DD
	ShutdownDate          *string  `json:"shutdown_date,omitempty"`           // 计划或实际停用日期 YYYY-MM-DD
	Replacement           []string `json:"replacement,omitempty"`             // 官方推荐的替代模型 ID 或说明
	Source                *string  `json:"source,omitempty"`                  // 官方公告或弃用页 URL
}

// SnapshotLifecycle 是某个快照或别名 ID 的弃用与下线计划。id 必填，其余字段可省略。
type SnapshotLifecycle struct {
	ID                    string   `json:"id"`
	DeprecationNoticeDate *string  `json:"deprecation_notice_date,omitempty"`
	ShutdownDate          *string  `json:"shutdown_date,omitempty"`
	Replacement           []string `json:"replacement,omitempty"`
	Source                *string  `json:"source,omitempty"`
}

// PriceDetail 是一条结构化的详细价格，用于 prices 无法表达的分档、分模态、分会话状态等计价。
// currency、unit、amount、charge 必须出现（amount 未知时写 null）；其余字段可省略。
type PriceDetail struct {
	Currency           string         `json:"currency"`
	Unit               string         `json:"unit"`
	Amount             *float64       `json:"amount"`
	Charge             string         `json:"charge"`
	Modality           *string        `json:"modality,omitempty"`
	Condition          *string        `json:"condition,omitempty"`
	Dimensions         map[string]any `json:"dimensions,omitempty"`
	ServiceTier        *string        `json:"service_tier,omitempty"`
	BillingGranularity *string        `json:"billing_granularity,omitempty"`
	List               *bool          `json:"list,omitempty"`
	ValidFrom          *string        `json:"valid_from,omitempty"`
	ValidUntil         *string        `json:"valid_until,omitempty"`
	Note               *string        `json:"note,omitempty"`
}

// Provider 是能调用该模型的一个供应商接入点。
type Provider struct {
	ID               string             `json:"id"`
	Model            string             `json:"model"`
	BaseURL          string             `json:"base_url"`
	Endpoints        map[string]string  `json:"endpoints"`
	ReasoningParam   *string            `json:"reasoning_param"`
	ReasoningParams  map[string]*string `json:"reasoning_params,omitempty"`
	ReasoningEfforts []string           `json:"reasoning_efforts,omitempty"`
	Limits           *Limits            `json:"limits,omitempty"`
	Modalities       *Modalities        `json:"modalities,omitempty"`
	Features         []string           `json:"features,omitempty"`
	Prices           *[]Price           `json:"prices,omitempty"`
}

// Source 是一条官方来源。
type Source struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	RetrievedAt string `json:"retrieved_at"`
}

// Model 是一个模型的完整数据（数据文件与库中保存的文档）。
type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created *int64 `json:"created"`
	OwnedBy string `json:"owned_by"`
	Name    string `json:"name"`
	// Category 是用途分类（取值见 Categories），每个模型至多一个；可省略。
	Category *string `json:"category,omitempty"`
	// Weights 是权重是否公开及所用协议。整个对象可省略；尚未填写时省略。
	Weights *Weights `json:"weights,omitempty"`
	API     struct {
		Types []string `json:"types"`
		SDK   []string `json:"sdk"`
	} `json:"api"`
	Limits     Limits     `json:"limits"`
	Modalities Modalities `json:"modalities"`
	Reasoning  struct {
		Supported *bool    `json:"supported"`
		Efforts   []string `json:"efforts"`
	} `json:"reasoning"`
	Prices       []Price       `json:"prices"`
	PriceDetails []PriceDetail `json:"price_details,omitempty"`
	Features     []string      `json:"features"`
	Info         struct {
		Status          string     `json:"status"`
		ReleaseDate     *string    `json:"release_date"`
		KnowledgeCutoff *string    `json:"knowledge_cutoff"`
		Description     *string    `json:"description"`
		Docs            *string    `json:"docs"`
		VerifiedAt      *string    `json:"verified_at"`
		Lifecycle       *Lifecycle `json:"lifecycle,omitempty"`
	} `json:"info"`
	Providers         []Provider             `json:"providers"`
	Aliases           []string               `json:"aliases"`
	SnapshotLifecycle []SnapshotLifecycle    `json:"snapshot_lifecycle,omitempty"`
	Translations      map[string]Translation `json:"translations,omitempty"`
	Sources           []Source               `json:"sources"`
}

// Translation 是简介的译文。
type Translation struct {
	Description string `json:"description"`
}

// Vendor 是模型厂商（owned_by）。
type Vendor struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	URL  string  `json:"url"`
	Icon *string `json:"icon,omitempty"`
	// Country 是开发机构运营总部所在国家/地区的 ISO 3166-1 alpha-2 代码；没有官方依据时省略。
	Country *string `json:"country,omitempty"`
}

// ProviderInfo 是供应商目录中的一项（模型 providers[].id 引用它）。
type ProviderInfo struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	URL     *string `json:"url"`
	OwnedBy *string `json:"owned_by"`
	// 以下可省略：开发者入口（前台模型页「获取 API Key」「API 文档」按钮）。
	APIKeyURL *string        `json:"api_key_url,omitempty"` // 创建或获取 API Key 的官方页面
	DocsURL   *string        `json:"docs_url,omitempty"`    // 官方 API 文档首页
	Sites     []ProviderSite `json:"sites,omitempty"`       // 国内站/国际站、不同区域的入口不同时，按 base_url 主机区分
}

// ProviderSite 是供应商的一个站点：模型 providers[].base_url 的主机属于 hosts 时，
// 用这里的入口代替供应商默认的 api_key_url、docs_url。
type ProviderSite struct {
	Hosts     []string `json:"hosts"`       // base_url 的主机名，照原样（可含占位符，如 {workspaceid}.cn-beijing.maas.aliyuncs.com）
	APIKeyURL *string  `json:"api_key_url"` // 该站点获取 API Key 的官方页面；没有为 null
	DocsURL   *string  `json:"docs_url"`    // 该站点的官方 API 文档首页；没有为 null
}
