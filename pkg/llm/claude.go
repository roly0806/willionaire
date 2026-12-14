// Package llm 提供 pkg/workflow.MessageCreator 的具體 LLM Provider 實作。
//
// Day3 決策記錄：DESIGN.md 的目錄結構原本沒有規劃這個套件，是 Day3 才新增的。
// 當時的 pkg/guardrail 只定義了 ModelCaller 介面（Call(ctx, prompt) (string, error)），
// 具體要呼叫哪個 SDK/API 需要一個實際落地的地方，因此新增 pkg/llm 承接這件事，
// 讓 pkg/workflow 保持「只依賴介面、不綁定特定 Provider」的原則。這個分工原則
// 延續至今，只是 2026-10-26 Stage 1+2 重構後，pkg/guardrail 整個套件已移除，
// 消費端的介面改成定義在 pkg/workflow 的 MessageCreator（見下方與
// workflow.go 的說明）。
//
// 2026-10-11 更新（SDK 換裝，詳見 docs/WILLY_STUDY_ROADMAP.md 的 SDK 選擇決策）：
// 改用官方 github.com/anthropics/anthropic-sdk-go 取代原本手刻的 net/http 呼叫。
// 這是刻意限定範圍的「最小必要」換裝，只換 transport 層，請求內容維持 Stage 0
// 等級（單一 user 訊息、純文字 prompt），不包含 tools / 多輪訊息歷史 /
// stop_reason 判斷——這些屬於 Stage 1（Tool Use）與 Stage 2（stop_reason）的
// 架構重構範圍，刻意留到讀完那兩份文件、確定新架構長相後再一次處理，避免現在
// 先改一半、之後又要因為 tool_use 機制整個打掉重寫。
//
// 這次換裝順便刪除的東西（SDK 已經涵蓋、不需要自己維護）：
//   - 手刻的 messagesRequest / messagesReqEntry / messagesResponse struct 與
//     JSON Marshal/Unmarshal——改用 SDK 的 anthropic.MessageNewParams /
//     anthropic.Message。
//   - 手刻的 HTTP 呼叫（pkg/httpclient 在這裡的用法）——SDK 內建 http client、
//     自動重試（預設重試 2 次）、anthropic-version header、User-Agent 等。
//     pkg/httpclient 本身保留，繼續給 pkg/tools（FinMind）使用。
//   - outputJSONSchema()／output_config（Structured Outputs）這個完全未經真實
//     API 驗證的自製 JSON Schema 技巧。拿掉的原因：
//     1. 它跟真正的 tool_use 機制（Stage 1 的主題）互斥，要怎麼取捨需要等
//     讀完 TOOL_USE.md 才能決定（例如改用 SDK 原生的 tool_use + tool_choice，
//     或是保留 structured output 但用 SDK 的型別重做）。
//     2. workflow 層的 guardrail.ParseWithRetry（已於 2026-10-26 移除）本來
//     就有 Auto-Retry 當 defense-in-depth，拿掉 output_config 不影響現有
//     流程能不能動，只是少了一層 API 端的強制力，純靠 prompt 文字指示。
//   - ContentBlock 的多型解析（text/tool_use/... 混雜的陣列）交給 SDK 的
//     ContentBlockUnion.AsText() 等 accessor 處理，不用自己寫
//     UnmarshalJSON（呼應 WILLY_STUDY_ROADMAP.md Stage 0 筆記提到的「做法 B」）。
//
// 目前狀態：使用者尚未訂閱 Anthropic API，本檔案只完成程式碼串接，
// 尚未經過真實 API 呼叫驗證。API Key 透過環境變數 ANTHROPIC_API_KEY 注入
// （anthropic.NewClient 的預設行為）；若未設定，ClaudeCaller 仍可建立成功，
// 只會在真正呼叫 CreateMessage() 時因為缺少認證資訊收到 Anthropic 回傳的
// 錯誤——這是刻意的設計，讓 pkg/workflow 可以先串接、編譯、測試（透過 mock），
// 不因為金鑰未備妥而卡住開發。
//
// 2026-10-26 更新（Stage 1+2 架構重構，步驟 1）：新增 CreateMessage()，
// 支援 tools 參數與多輪訊息歷史（[]anthropic.MessageParam），並回傳完整的
// *anthropic.Message（含 StopReason），取代舊版 Call() 只能單輪純文字進出的
// 限制。步驟 1 當時刻意只新增方法、不動舊版 Call()，讓專案在那一步結束時仍可
// 正常 build/vet/test。
//
// 2026-10-26 更新（步驟 4，最後一步）：workflow.Loop 已改用 CreateMessage()
// 維護 []anthropic.MessageParam 歷史、依 StopReason 判斷下一步，舊版 Call()
// 已經沒有任何呼叫端在用，因此這裡把它整個移除（連同 pkg/guardrail 套件一起
// 移除，詳見 PROGRESS.md 步驟 4 完成記錄）。ClaudeCaller 現在只保留
// CreateMessage() 這一個對外方法。
package llm

import (
	"context"
	"fmt"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

const (
	// defaultClaudeModel 是預設使用的模型名稱。
	// 注意：實際可用的模型名稱、以及訂閱方案是否支援，需視使用者訂閱方案而定，
	// 訂閱後請確認並視需要調整。
	defaultClaudeModel = anthropic.ModelClaudeSonnet5

	// defaultMaxTokens 是單次回應的輸出上限（只是上限，只按實際輸出計費）。
	// 1024 對繁體中文的分析報告太短，容易觸發 stop_reason=max_tokens，而目前
	// workflow 遇到該狀態會直接報錯，因此提高到 4096。
	defaultMaxTokens = 4096
	// defaultRequestTimeout 是單次 HTTP 請求的逾時時間（SDK 重試時每次嘗試各自計時）。
	// 4096 tokens 滿輸出約需 50~80 秒（繁中 token 數偏多），60 秒偏緊，因此設為
	// 120 秒；一般報告（1000~2000 tokens）通常 20~40 秒就完成，不會碰到上限。
	defaultRequestTimeout = 120 * time.Second
)

// ClaudeCaller 是 pkg/workflow.MessageCreator 的 Anthropic Claude 實作。
//
// 內部改用官方 anthropic-sdk-go 的 Client（取代原本手刻的 net/http 呼叫，
// 見上方套件說明）。ClaudeCaller 完全不 import pkg/workflow——
// 單純因為 CreateMessage 方法簽章符合 workflow.MessageCreator 介面，Go 用
// 結構化型別自動判定滿足該介面，兩個套件不需要互相依賴。
type ClaudeCaller struct {
	client    anthropic.Client
	model     anthropic.Model
	maxTokens int64
}

// NewClaudeCallerFromEnv 建立一個 ClaudeCaller。
//
// 底層的 anthropic.NewClient() 會自動從環境變數讀取 ANTHROPIC_API_KEY
// （以及 ANTHROPIC_BASE_URL 等其他環境變數），不需要自己組 x-api-key header。
func NewClaudeCallerFromEnv() *ClaudeCaller {
	return &ClaudeCaller{
		client:    anthropic.NewClient(option.WithRequestTimeout(defaultRequestTimeout)),
		model:     defaultClaudeModel,
		maxTokens: defaultMaxTokens,
	}
}

// CreateMessage 是支援原生 tool_use 的呼叫方法（Stage 1+2 架構重構新增，見上方套件說明），
// 也是 ClaudeCaller 目前唯一的對外方法（舊版 Call() 已於步驟 4 移除）。
//
// 設計要點：
//   - system：system prompt 文字；空字串代表不帶 system 欄位。內容由呼叫端決定
//     （pkg/llm 不認識任何領域知識），這裡只負責原樣放進請求的 system 參數。
//   - messages：完整的多輪對話歷史，由呼叫端（workflow.Loop）自己維護與累加
//     （例如每輪工具呼叫往陣列多塞 assistant(tool_use) + user(tool_result) 一組），
//     CreateMessage 本身不做任何歷史管理，純粹把傳入的陣列原封不動送給 API。
//   - tools：這次請求要帶的工具定義，讓 Claude 可能回傳 stop_reason=tool_use
//     搭配 tool_use content block；若不需要工具，傳 nil 或空 slice 即可，
//     SDK 會省略 tools 欄位。
//   - 回傳值：完整的 *anthropic.Message，刻意不在這裡抽出文字或判斷 stop_reason——
//     那是呼叫端的責任（呼應 docs/WILLY_STUDY_ROADMAP.md Stage 2 筆記「兩層架構
//     分工」：pkg/llm 只處理 transport 層，不認識任何工具、也不做業務判斷）。
//     正因如此，「回應內容是空的」在這裡不算錯誤——例如純 tool_use 回應時
//     content 可能只有 tool_use block、沒有 text block，這是正常情況，
//     不該被 pkg/llm 擋下來。
func (c *ClaudeCaller) CreateMessage(ctx context.Context, system string, messages []anthropic.MessageParam, tools []anthropic.ToolUnionParam) (*anthropic.Message, error) {
	params := anthropic.MessageNewParams{
		Model:     c.model,
		MaxTokens: c.maxTokens,
		Messages:  messages,
		Tools:     tools,
	}
	if system != "" {
		params.System = []anthropic.TextBlockParam{{Text: system}}
	}

	resp, err := c.client.Messages.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("llm: 呼叫 Claude API 失敗: %w", err)
	}
	return resp, nil
}
