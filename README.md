# Willionaire

台股盤後分析 AI Agent Harness（Go / Naive-First）。架構與設計原則見 [DESIGN.md](DESIGN.md)，開發進度見 [PROGRESS.md](PROGRESS.md)。

## 快速開始

1. 建立本機設定檔並填入你自己的金鑰（`.env` 已被 `.gitignore` 排除，不會被 commit）：

   ```bash
   cp .env.example .env
   # 編輯 .env，填入 ANTHROPIC_API_KEY
   ```

   | 變數 | 必填 | 說明 |
   |---|---|---|
   | `ANTHROPIC_API_KEY` | 是 | Anthropic Claude API Key |
   | `FINMIND_API_TOKEN` | 否 | 未設定時使用 FinMind 免登入公開端點（300 req/hr），設定後提升至 600 req/hr |

   已在 shell 中 `export` 的同名環境變數，優先於 `.env` 的值。

2. 執行：

   ```bash
   go run ./cmd/main.go "分析 2330 最近走勢"
   ```

   未提供問題時，會使用預設問題。執行紀錄會同時輸出到 console 與 `logs/`。

## 開發

```bash
go build ./... && go vet ./... && go test ./... && gofmt -l .
```
