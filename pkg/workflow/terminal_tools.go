// 2026-10-26（Stage 1+2 重構步驟 3）：新增 ask_user / give_up 兩個 terminal tools。
//
// 背景（詳見 docs/WILLY_STUDY_ROADMAP.md Stage 2 筆記核心概念 4）：
// `stop_reason == end_turn` 只代表「模型自己決定不再輸出文字」，沒辦法區分
// 「真的做完了」「缺資訊需要使用者補充」「判斷自己無法解決」這三種業務情境
// ——這三種情況模型都可能只是寫一段文字然後 end_turn，`stop_reason` 本身完全
// 看不出差異。與其靠分析文字內容猜語意（土炮做法），不如把後兩種情境包裝成
// 明確的工具呼叫：呼叫後 stop_reason 會變成 tool_use，且可以用 tool_use block
// 的 Name 欄位精準分辨是 ask_user 還是 give_up，不需要猜。
//
// 這兩個工具放在 pkg/workflow（而非 pkg/tools）是因為它們是「流程控制」工具
// ——不呼叫任何外部 API，純粹代表 Agent Loop 的退場信號，跟 FinMind 這種
// 外部資料工具的定位不同。
//
// 這一步（步驟 3）刻意只讓它們「滿足 Tool 介面」（空殼 Execute，見下方說明），
// 不是真正落地的退場邏輯——真正讓 Loop 依工具名稱辨識並中止迴圈的邏輯，是步驟 4
// （見 workflow.go 的 Loop.handleToolUse）才做的事。
//
// 2026-10-26 步驟 4 完成後確認：Loop.handleToolUse 會在查 l.Tools 註冊表之前，
// 先用內層 switch-case 比對 toolNameAskUser / toolNameGiveUp 並直接回傳終態
// Result，所以這兩個工具的 Execute() 實際上**保證不會被 Loop 呼叫到**；這裡的
// 回傳值純粹是為了讓型別滿足 Tool 介面（避免 nil panic），不代表任何「正式」
// 的業務邏輯，也沒有任何程式碼路徑會用到它的回傳值。
package workflow

import (
	"context"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go"
)

const (
	// toolNameAskUser、toolNameGiveUp 是這兩個 terminal tools 對外的名稱，
	// 之後（步驟 4）Loop 會依這兩個名稱辨識「這是退場信號，不是一般工具」。
	toolNameAskUser = "ask_user"
	toolNameGiveUp  = "give_up"

	// argQuestion、argReason 是這兩個工具各自唯一的必填參數名稱。
	argQuestion = "question"
	argReason   = "reason"
)

// AskUserTool 代表「需要使用者提供更多資訊才能繼續」這個退場信號
// （對應舊架構的 guardrail.StatusNeedsUserInput）。
//
// 無任何依賴（不像 GetDailyKLineTool 需要包裝 FinMindClient），
// 所以不需要建構子也能安全使用零值 &AskUserTool{}，但仍提供
// NewAskUserTool() 保持跟其他工具一致的建構方式。
type AskUserTool struct{}

// NewAskUserTool 建立一個 AskUserTool。
func NewAskUserTool() *AskUserTool {
	return &AskUserTool{}
}

// Name 回傳 ask_user。
func (t *AskUserTool) Name() string {
	return toolNameAskUser
}

// Description 回傳觸發條件說明文字。
//
// 這段文字是教模型「何時該呼叫我」的主要機制（見 Stage 2 筆記核心概念 5：
// description 決定工具語義上代表什麼），所以內容著重在明確的觸發情境，
// 而不是像 GetDailyKLineTool.Description() 那樣著重在「這個工具能做什麼」。
func (t *AskUserTool) Description() string {
	return fmt.Sprintf(
		"- %s：當使用者的問題缺少必要資訊、導致你無法繼續執行任務時（例如使用者沒有告訴你要分析哪一支股票的代號），呼叫此工具明確提出你需要使用者補充的問題。呼叫後本輪任務會結束，你的問題會被直接呈現給使用者；不要把這個問題寫成一般文字回答，也不要在不確定的情況下亂猜答案。\n  參數：{\"%s\": \"你想問使用者的具體問題\"}",
		toolNameAskUser, argQuestion,
	)
}

// InputSchema 回傳 ask_user 的參數 JSON Schema：唯一參數是必填的 question 字串。
func (t *AskUserTool) InputSchema() anthropic.ToolInputSchemaParam {
	return anthropic.ToolInputSchemaParam{
		Properties: map[string]any{
			argQuestion: map[string]any{
				"type":        "string",
				"description": "要向使用者提出的問題，應明確說明你還缺少什麼資訊。",
			},
		},
		Required: []string{argQuestion},
	}
}

// Execute 是空殼實作（見本檔案頂部套件註解）：正式的退場邏輯由步驟 4 的
// Loop 依工具名稱攔截，理論上不會真的執行到這裡。
func (t *AskUserTool) Execute(_ context.Context, arguments map[string]string) (string, error) {
	return fmt.Sprintf("已向使用者提出問題：%s", arguments[argQuestion]), nil
}

// GiveUpTool 代表「判斷自己無法完成任務」這個退場信號
// （對應舊架構的 guardrail.StatusUnableToSolve）。
type GiveUpTool struct{}

// NewGiveUpTool 建立一個 GiveUpTool。
func NewGiveUpTool() *GiveUpTool {
	return &GiveUpTool{}
}

// Name 回傳 give_up。
func (t *GiveUpTool) Name() string {
	return toolNameGiveUp
}

// Description 回傳觸發條件說明文字（設計理由同 AskUserTool.Description()）。
//
// 刻意提醒「已經嘗試過合理手段」，呼應 Stage 2 筆記核心概念 5 提到的輔助機制
// ——除了這裡的 description，日後也可能需要搭配 system prompt 微調模型
// 「要不要更積極嘗試、別太早放棄」的整體傾向，兩者分工但不衝突。
func (t *GiveUpTool) Description() string {
	return fmt.Sprintf(
		"- %s：當你已經嘗試過合理的手段（例如呼叫可用工具查詢資料）之後，仍然判斷自己無法完成使用者的任務時，呼叫此工具並說明原因，正式宣告放棄。呼叫後本輪任務會結束，放棄原因會被回報給使用者；不要在還沒嘗試可用工具之前就呼叫此工具。\n  參數：{\"%s\": \"判斷無法完成任務的具體原因\"}",
		toolNameGiveUp, argReason,
	)
}

// InputSchema 回傳 give_up 的參數 JSON Schema：唯一參數是必填的 reason 字串。
func (t *GiveUpTool) InputSchema() anthropic.ToolInputSchemaParam {
	return anthropic.ToolInputSchemaParam{
		Properties: map[string]any{
			argReason: map[string]any{
				"type":        "string",
				"description": "判斷自己無法完成任務的具體原因。",
			},
		},
		Required: []string{argReason},
	}
}

// Execute 是空殼實作（見本檔案頂部套件註解）：正式的退場邏輯由步驟 4 的
// Loop 依工具名稱攔截，理論上不會真的執行到這裡。
func (t *GiveUpTool) Execute(_ context.Context, arguments map[string]string) (string, error) {
	return fmt.Sprintf("已放棄任務，原因：%s", arguments[argReason]), nil
}
