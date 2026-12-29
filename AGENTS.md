# ModelInfo Data 开发约定

modelinfo.dev 的公开数据仓库：合并到 `main` 的改动几秒内同步到线上。目录见 [README.md](README.md#目录)，动手前先读 [CONTRIBUTING.md](CONTRIBUTING.md) 里对应的一节。

## 规则在哪

| 要做的事 | 先读 |
| --- | --- |
| 新增、改价、标弃用、套餐、词条 | [常见改动](CONTRIBUTING.md#常见改动) |
| 选来源、处理互相矛盾的数值 | [来源规则](CONTRIBUTING.md#来源规则)、[数据约定](CONTRIBUTING.md#数据约定) |
| 查字段含义与取值 | [docs/fields.md](docs/fields.md) |
| 改 `model/`、`jsonx/`、`schema/` | [维护者：Go 包与工具](CONTRIBUTING.md#维护者go-包与工具) |

## 命令

```sh
go run ./cmd/check --fix          # 改写为标准格式并校验全部数据
go vet ./... && go test ./...     # 修改了 Go 代码或 schema 时
python3 scripts/check-layout.py   # 增删或移动目录、文档时
```

## 禁区

- 不手改 `plans/` 里的 `measurements[]`，它由维护团队从内部评测库导出。
- 不移动或改名 `models/`、`vendors/`、`providers/`、`plans/`、`terms/`，线上应用按这些路径同步；`model/`、`jsonx/` 被应用按包路径引用，也不移动。
- 不直接推送 `main`，所有改动走 PR。
