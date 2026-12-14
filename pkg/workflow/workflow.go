// Package workflow 負責 Naive Agent Loop 的控制邏輯。
//
// Day3：實作 Loop 結構與 Run 方法，串接 guardrail / tools / logger。
//
// 設計要點（呼應 DESIGN.md）：
//   - 使用 Go 原生 for 迴圈控制整個 Agent 執行流程。
//   - maxSteps = 5 為硬性保險絲，防止無限迴圈或失控消耗。
//
// Execution Tracing：這裡（workflow 層）用 *slog.Logger 記錄每一輪的結果，
// 滿足 DESIGN.md 的「內建 Execution Tracing：任何一次執行都要能被完整重播與
// 追蹤」原則。
//
// Day3 code review 後的調整：workflow 不再認識任何特定工具（例如 FinMind 的
// get_daily_kline）。改成定義通用的 Tool 介面，Loop 透過「工具名稱 -> Tool」的
// 註冊表來執行工具呼叫，讓 pkg/workflow 保持跟具體工具無關，未來加新工具只需要
// 在 pkg/tools（或其他套件）實作 Tool 介面並塞進 NewLoop 的 tools 參數，不需要改
// 這個檔案。
//
// 2026-10-26（Stage 1+2 重構步驟 4，最大一步，詳見 PROGRESS.md「已確認
// （2026-10-26）」與 docs/WILLY_STUDY_ROADMAP.md Stage 1/2 筆記）：
// 整個檔案改用 Claude 原生 tool_use + stop_reason 機制，取代舊版土炮做法：
//   - 歷史組裝：從 strings.Builder 純文字拼接，改成 []anthropic.MessageParam
//     陣列（每輪工具呼叫往陣列多塞 assistant(tool_use) + user(tool_result) 一組）。
//   - 退場判斷：從自製的 guardrail.Output.Status 列舉（靠 prompt 文字說服模型
//     輸出特定 JSON），改成依官方 Message.StopReason 做外層 switch-case，
//     再依 tool_use block 的工具名稱做內層 switch-case 分派（見 Stage 2 筆記
//     核心概念 3、4）：
//   - end_turn → COMPLETED（天然信號，不需要額外工具）
//   - tool_use + 一般工具名稱 → 執行工具，組 tool_result 送回、繼續下一輪
//   - tool_use + ask_user → NEEDS_USER_INPUT，立即退場
//   - tool_use + give_up → UNABLE_TO_SOLVE，立即退場
//   - pkg/guardrail 整個套件已隨這次重構移除（Output/Status/ParseWithRetry/
//     ModelCaller/ToolCall 都不再需要）；BuildInitialPrompt 與
//     outputSchemaInstruction 也一併移除——工具說明與參數格式交給 Claude 原生
//     tools 參數（Tool.Description() + Tool.InputSchema()）處理，不再需要
//     手刻一大段 prompt 文字教模型怎麼輸出 JSON。
package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
)

const (
	// MaxSteps 是 Naive Agent Loop 的硬性保險絲（依 DESIGN.md 規定為 5）。
	MaxSteps = 5
)

// Tool 是 Agent 可以呼叫的工具的通用介面。
//
// 定義在 pkg/workflow（而非某個特定工具的套件）是因為：Loop 是這個介面的
// 消費者，由消費者定義「工具必須滿足什麼契約」，這跟下方 MessageCreator
// （LLM Provider 必須滿足的契約）是同樣的設計模式。
//
// 具體工具（例如 pkg/tools.GetDailyKLineTool）不需要 import 這個套件就能滿足
// 這個介面——只要方法簽章符合，Go 會透過結構化型別自動判定滿足，避免
// pkg/tools 與 pkg/workflow 互相 import 造成循環依賴。
type Tool interface {
	// Name 回傳這個工具的名稱，對應 anthropic tool_use content block 的 Name 欄位，
	// 用於註冊表比對、也用於組裝 anthropic.ToolUnionParam 的 name 欄位。
	Name() string
	// Description 回傳這個工具的說明文字，組裝進 anthropic.ToolUnionParam 的
	// description 欄位，給模型看，讓模型知道有哪些工具可用、何時該呼叫。
	Description() string
	// InputSchema 回傳這個工具參數的 JSON Schema，組裝進 anthropic.ToolUnionParam
	// 的 input_schema 欄位。每個工具自己最清楚自己需要什麼參數，SDK/Claude
	// 不會幫忙生成這段（見 Stage 1 筆記核心概念 4）。
	InputSchema() anthropic.ToolInputSchemaParam
	// Execute 執行這個工具一次呼叫，回傳結果字串（供組成 tool_result 的 content）
	// 或錯誤（會被組成 is_error=true 的 tool_result，見 handleToolUse）。
	Execute(ctx context.Context, arguments map[string]string) (string, error)
}

// MessageCreator 是 pkg/workflow 對 LLM Provider 的最小抽象介面。
//
// 2026-10-26（Stage 1+2 重構步驟 4）：取代舊版 guardrail.ModelCaller
// （Call(ctx, prompt) (string, error)）；整個 pkg/guardrail 套件已隨這次重構
// 移除。定義在這裡（消費端）而非 pkg/llm，延續跟 Tool 介面一致的設計模式——
// workflow 是這個能力的使用者，由使用者定義「LLM Provider 必須滿足什麼契約」。
//
// pkg/llm.ClaudeCaller.CreateMessage 的方法簽章剛好符合，透過結構化型別自動
// 滿足這個介面，不需要 pkg/llm import 這個套件。
//
// system 參數是 system prompt 文字（空字串代表不帶）。它是 agent 層級的行為設定，
// 不是 transport 細節，所以由 Loop 持有並每輪傳入，而不是塞進 ClaudeCaller 內部。
type MessageCreator interface {
	CreateMessage(ctx context.Context, system string, messages []anthropic.MessageParam, tools []anthropic.ToolUnionParam) (*anthropic.Message, error)
}

// Status 代表 Loop.Run 結束時的最終業務狀態。
//
// 2026-10-26（Stage 1+2 重構步驟 4）：取代舊版 guardrail.Status 四個值
// （COMPLETED / NEEDS_USER_INPUT / UNABLE_TO_SOLVE / RUNNING）。RUNNING
// 不再是一個「可能被回傳的終態」——它原本代表「還要繼續跑」，新架構裡這個概念
// 變成「迴圈還沒結束，繼續下一輪 for」，不會變成 Run 的回傳值。取而代之，新增
// StatusMaxStepsReached 代表「跑滿步數上限仍未得到明確結論」這個終態（舊版
// 做法是直接回傳最後一次的 RUNNING Output，語意不夠清楚，見 Day3 已知簡化）。
type Status string

const (
	// StatusCompleted 對應 stop_reason=end_turn：模型自然結束並直接給出文字答案。
	StatusCompleted Status = "COMPLETED"
	// StatusNeedsUserInput 對應模型呼叫 ask_user 工具。
	StatusNeedsUserInput Status = "NEEDS_USER_INPUT"
	// StatusUnableToSolve 對應模型呼叫 give_up 工具。
	StatusUnableToSolve Status = "UNABLE_TO_SOLVE"
	// StatusMaxStepsReached 代表跑滿 MaxSteps 仍未進入上述任何一種退場狀態。
	StatusMaxStepsReached Status = "MAX_STEPS_REACHED"
)

// Result 是 Loop.Run 的回傳值，取代舊版 guardrail.Output。
//
// 跟舊版最大的差異：
//   - 不再有 ToolCalls 欄位——工具呼叫不再是「暴露給呼叫端看的資料」，而是
//     完全在 Loop.Run 內部處理完畢（呼叫 Tool.Execute、組裝 tool_result、
//     送回下一輪），呼叫端只關心最終結果。
//   - 不再有獨立的 Thought 欄位：COMPLETED 時 Message 就是模型的最終文字
//     回答本身（不再要求模型把「推理」跟「答案」刻意分開放在兩個 JSON 欄位，
//     模型要不要在文字裡展現推理過程是它自己的事）。
type Result struct {
	Status  Status
	Message string
}

// Loop 負責控制 Naive Agent Loop 的執行。
type Loop struct {
	Caller MessageCreator
	Tools  map[string]Tool
	Logger *slog.Logger

	// SystemPrompt 是每輪 CreateMessage 都會帶上的 system prompt；空字串代表不帶。
	// Loop 只負責把它原樣傳下去，不知道也不該知道內容是什麼——領域專屬的內容
	// （例如台股分析的角色設定）由組裝層（cmd/main.go）決定並注入，讓 pkg/workflow
	// 維持與領域、工具無關。NewLoop 不接收這個參數（預設為空），呼叫端建立後直接
	// 設定欄位，跟 Logger、MaxSteps 一樣是可調的組態，也避免改動所有 NewLoop 呼叫處。
	SystemPrompt string

	// MaxSteps 固定採用 DESIGN.md 規定的 5，不對外開放調整，避免保險絲形同虛設。
	MaxSteps int

	// toolParams 是 Tools 轉成 Claude API 原生格式後的快取，NewLoop 時計算一次，
	// 每輪 CreateMessage 呼叫重複使用，不用每輪重新組裝。
	toolParams []anthropic.ToolUnionParam
}

// NewLoop 建立一個 Loop。
//
// 2026-10-26（Stage 1+2 重構步驟 4）：除了呼叫端傳入的 tools，NewLoop 一律
// 自動額外註冊 AskUserTool 與 GiveUpTool——這兩個 terminal tools 是 Loop 自己
// 的退場協議的一部分（見 terminal_tools.go 套件註解），不是選配的業務工具，
// 呼叫端沒有義務（也不應該）記得手動加入，否則 NEEDS_USER_INPUT /
// UNABLE_TO_SOLVE 這兩種退場狀態會變成永遠不可能發生。
//
// 已知限制：ask_user、give_up 視為保留名稱；若呼叫端自己的工具剛好也叫這兩個
// 名字，會被這裡自動加入的版本覆蓋（因為註冊表是 map，後加入的會覆蓋先加入的）。
func NewLoop(caller MessageCreator, tools []Tool, logger *slog.Logger) *Loop {
	if logger == nil {
		logger = slog.Default()
	}

	allTools := make([]Tool, 0, len(tools)+2)
	allTools = append(allTools, tools...)
	allTools = append(allTools, NewAskUserTool(), NewGiveUpTool())

	registry := make(map[string]Tool, len(allTools))
	toolParams := make([]anthropic.ToolUnionParam, 0, len(allTools))
	for _, t := range allTools {
		registry[t.Name()] = t
		toolParams = append(toolParams, toToolUnionParam(t))
	}

	return &Loop{
		Caller:     caller,
		Tools:      registry,
		Logger:     logger,
		MaxSteps:   MaxSteps,
		toolParams: toolParams,
	}
}

// toToolUnionParam 把 workflow.Tool 轉成 Claude API 原生的 anthropic.ToolUnionParam
// （name + description + input_schema），供每次 CreateMessage 呼叫時使用。
func toToolUnionParam(t Tool) anthropic.ToolUnionParam {
	tu := anthropic.ToolUnionParamOfTool(t.InputSchema(), t.Name())
	tu.OfTool.Description = anthropic.String(t.Description())
	return tu
}

// Run 執行 Naive Agent Loop：
//
//  1. 維護一個 []anthropic.MessageParam 歷史陣列，第一則是使用者問題。
//  2. 每輪呼叫 Caller.CreateMessage(ctx, messages, tools)，把回應（assistant 內容）
//     append 進歷史，再依 StopReason 做外層 switch-case：
//     - end_turn：COMPLETED，直接回傳。
//     - tool_use：交給 handleToolUse 依工具名稱做內層分派（一般工具 → 執行並
//     把 tool_result 包成新的 user 訊息 append 進歷史、繼續下一輪；
//     ask_user/give_up → 立即以對應 Status 退場）。
//     - pause_turn：原樣送回繼續（assistant 內容已經在上面 append 過，這裡
//     不新增任何內容）。
//     - refusal/max_tokens/model_context_window_exceeded/stop_sequence：
//     視為失敗，回傳 error（理由見下方對應的 case 註解）。
//  3. 跑滿 MaxSteps 仍未進入上述任何退場狀態：回傳 StatusMaxStepsReached。
func (l *Loop) Run(ctx context.Context, userQuestion string) (*Result, error) {
	maxSteps := l.MaxSteps
	if maxSteps <= 0 {
		maxSteps = MaxSteps
	}

	messages := []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock(userQuestion)),
	}

	for step := 1; step <= maxSteps; step++ {
		l.Logger.Info("workflow: 開始新一輪", "step", step, "maxSteps", maxSteps, "historyLen", len(messages))

		resp, err := l.Caller.CreateMessage(ctx, l.SystemPrompt, messages, l.toolParams)
		if err != nil {
			// 2026-10-26 設計決策：這裡刻意不重試。舊版 guardrail.ParseWithRetry
			// 連「caller 回傳 error」這種 API 層失敗都會重試，但依 Stage 2 筆記
			// 核心概念 1（errors vs stop_reason 是完全不同維度），真正該處理
			// transient 錯誤（如 429/529）backoff 重試的地方是 transport 層——
			// pkg/llm.ClaudeCaller 底層的 anthropic.NewClient 已內建自動重試
			// （預設 2 次），這裡收到的 error 已經代表「連 SDK 自己的重試都
			// 用盡了」，屬於硬性失敗，workflow 層選擇直接往外拋，不再疊加一層
			// 重試邏輯。
			l.Logger.Error("workflow: 呼叫模型失敗", "step", step, "error", err)
			return nil, fmt.Errorf("workflow: 第 %d 輪呼叫模型失敗: %w", step, err)
		}

		// 不論接下來怎麼分派，都先把這次回應（assistant 說的話/做的事）記入歷史，
		// 這是 Stage 1 筆記核心概念 3「歷史是累加的」的具體實踐。
		messages = append(messages, resp.ToParam())

		l.Logger.Info("workflow: 取得模型回應", "step", step, "stopReason", resp.StopReason)

		switch resp.StopReason {
		case anthropic.StopReasonEndTurn:
			l.Logger.Info("workflow: end_turn，進入 COMPLETED 退場", "step", step)
			return &Result{Status: StatusCompleted, Message: extractText(resp)}, nil

		case anthropic.StopReasonToolUse:
			terminal, toolResults, dispatchErr := l.handleToolUse(ctx, step, resp)
			if dispatchErr != nil {
				l.Logger.Error("workflow: 處理 tool_use 失敗", "step", step, "error", dispatchErr)
				return nil, fmt.Errorf("workflow: 第 %d 輪處理 tool_use 失敗: %w", step, dispatchErr)
			}
			if terminal != nil {
				return terminal, nil
			}
			messages = append(messages, anthropic.NewUserMessage(toolResults...))
			continue

		case anthropic.StopReasonPauseTurn:
			// Server tool（例如 web_search）執行到迭代上限時才會發生，解法是把
			// assistant 內容原樣送回去讓它繼續（見 Stage 2 筆記 Q&A Q1）。
			// 因為上面已經 append 過 resp.ToParam()，這裡不需要新增任何內容，
			// 直接進下一輪即可。FinMind 是 client tool，v1 理論上不會走到這裡，
			// 保留此分支純粹是呼應 Stage 2 筆記 best practice：「永遠明確檢查
			// stop_reason，不要只處理你預期會發生的那幾種」。
			l.Logger.Warn("workflow: 收到 pause_turn，原樣送回繼續", "step", step)
			continue

		case anthropic.StopReasonRefusal:
			// 模型主動拒答。Stage 2 筆記核心概念 1：不該原封不動重試（原因還在，
			// 重送沒用），應該換個問法或 fallback 模型——但那屬於更高層的重試
			// 策略，目前 v1 範圍內尚未實作，先明確報錯讓問題浮現。
			return nil, fmt.Errorf("workflow: 第 %d 輪模型拒絕回答（stop_reason=refusal）", step)

		case anthropic.StopReasonMaxTokens, anthropic.StopReasonModelContextWindowExceeded, anthropic.StopReasonStopSequence:
			// 依 Stage 2 筆記核心概念 3：這些理論上該在 pkg/llm（transport 層）
			// 被攔截並自動處理（max_tokens 接續生成、context 超限則壓縮歷史），
			// 但目前 pkg/llm.CreateMessage 還沒實作這段（見
			// docs/WILLY_STUDY_ROADMAP.md Roadmap 開頭「已知但本機文件未涵蓋的
			// 缺口」，屬於已知、非阻塞的 v1 之後優化項）。workflow 層選擇寧可
			// 明確報錯，也不要把可能不完整/被截斷的回應悄悄當作正常結果處理。
			return nil, fmt.Errorf("workflow: 第 %d 輪收到非預期的 stop_reason=%q（pkg/llm 尚未實作對應處理，見套件註解）", step, resp.StopReason)

		default:
			return nil, fmt.Errorf("workflow: 第 %d 輪收到未知的 stop_reason=%q", step, resp.StopReason)
		}
	}

	l.Logger.Warn("workflow: 已達 maxSteps 上限，強制退出迴圈", "maxSteps", maxSteps)
	return &Result{
		Status:  StatusMaxStepsReached,
		Message: fmt.Sprintf("已達到步數上限（%d 步）仍未得到明確結論", maxSteps),
	}, nil
}

// handleToolUse 處理 stop_reason=tool_use 的回應，依序處理 resp.Content 裡每一個
// tool_use content block，依工具名稱做內層 switch-case 分派（Stage 2 筆記核心
// 概念 3）：
//   - ask_user / give_up（terminal tools）：立即回傳對應的終態 Result，呼叫端
//     （Run）應該直接把這個 Result 往外回傳，不要再送下一輪請求。
//   - 其他工具名稱：透過 l.Tools 註冊表查找並呼叫 Execute()，執行結果（或錯誤）
//     包成 tool_result content block 累積進回傳的 slice，呼叫端應該把這些
//     block 包成一則新的 user 訊息、append 進歷史、繼續下一輪。
//
// 已知簡化：若同一次回應裡混雜了 terminal tool 跟一般工具（理論上不太可能發生，
// 因為 tool_choice=auto 加上良好的 description 應該會讓模型一次只做一種決定），
// 目前的實作是「先遇到哪個 terminal tool 就立即以它的狀態退場」，其餘尚未處理
// 的 tool_use block（包含已經執行完、算好 tool_result 的一般工具）會被直接捨棄
// ——反正整個 Loop 都要結束了，不需要再花力氣把那些結果送回去。
func (l *Loop) handleToolUse(ctx context.Context, step int, resp *anthropic.Message) (terminal *Result, toolResults []anthropic.ContentBlockParamUnion, err error) {
	for _, block := range resp.Content {
		if block.Type != "tool_use" {
			continue
		}
		toolUse := block.AsToolUse()

		switch toolUse.Name {
		case toolNameAskUser:
			question := toolInputArg(toolUse.Input, argQuestion)
			l.Logger.Info("workflow: 模型呼叫 ask_user，進入 NEEDS_USER_INPUT 退場", "step", step, "question", question)
			return &Result{Status: StatusNeedsUserInput, Message: question}, nil, nil

		case toolNameGiveUp:
			reason := toolInputArg(toolUse.Input, argReason)
			l.Logger.Info("workflow: 模型呼叫 give_up，進入 UNABLE_TO_SOLVE 退場", "step", step, "reason", reason)
			return &Result{Status: StatusUnableToSolve, Message: reason}, nil, nil

		default:
			tool, ok := l.Tools[toolUse.Name]
			if !ok {
				l.Logger.Warn("workflow: 未知的工具名稱，回傳 is_error tool_result 讓模型自行修正", "step", step, "name", toolUse.Name)
				toolResults = append(toolResults, anthropic.NewToolResultBlock(toolUse.ID, fmt.Sprintf("未知的工具名稱: %q", toolUse.Name), true))
				continue
			}

			args, parseErr := parseToolArguments(toolUse.Input)
			if parseErr != nil {
				l.Logger.Warn("workflow: 解析工具參數失敗，回傳 is_error tool_result", "step", step, "name", toolUse.Name, "error", parseErr)
				toolResults = append(toolResults, anthropic.NewToolResultBlock(toolUse.ID, parseErr.Error(), true))
				continue
			}

			result, execErr := tool.Execute(ctx, args)
			if execErr != nil {
				l.Logger.Warn("workflow: 工具執行失敗，回傳 is_error tool_result", "step", step, "name", toolUse.Name, "error", execErr)
				toolResults = append(toolResults, anthropic.NewToolResultBlock(toolUse.ID, execErr.Error(), true))
				continue
			}

			l.Logger.Info("workflow: 工具執行成功", "step", step, "name", toolUse.Name)
			toolResults = append(toolResults, anthropic.NewToolResultBlock(toolUse.ID, result, false))
		}
	}

	if len(toolResults) == 0 {
		return nil, nil, fmt.Errorf("workflow: stop_reason=tool_use 但 content 沒有任何 tool_use block")
	}
	return nil, toolResults, nil
}

// extractText 把 resp.Content 裡所有 text block 依序串接成最終答案文字。
//
// stop_reason=end_turn 時理論上只會有 text block，但保守起見用 Type 判斷後
// 把所有 text block 串接起來（而不是只取第一個），避免漏掉內容；這個處理方式
// 跟舊版 pkg/llm.ClaudeCaller.Call() 的作法一致。
func extractText(resp *anthropic.Message) string {
	var sb strings.Builder
	for _, block := range resp.Content {
		if block.Type == "text" {
			sb.WriteString(block.AsText().Text)
		}
	}
	return sb.String()
}

// parseToolArguments 把 tool_use block 的 Input（JSON 物件）解析成 map[string]string，
// 對應 Tool.Execute 的參數型別。
//
// 已知簡化：目前所有工具（包含 terminal tools）的參數都是純字串，這裡假設
// Input 是扁平的 string-to-string JSON 物件；若未來有工具需要非字串參數
// （例如數字、巢狀物件），Tool.Execute 的簽章與這裡都需要一起擴充，目前刻意
// 不提前做這個泛化（呼應 DESIGN.md「拒絕過度工程化」）。
func parseToolArguments(input json.RawMessage) (map[string]string, error) {
	if len(input) == 0 {
		return map[string]string{}, nil
	}
	var args map[string]string
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("解析工具參數失敗: %w（原始內容: %s）", err, string(input))
	}
	return args, nil
}

// toolInputArg 是 parseToolArguments 的簡化包裝，只取單一參數值；terminal tools
// （ask_user/give_up）都只有一個必填字串參數，用這個小工具避免重複寫
// 「解析失敗就當作空字串」的樣板程式碼。解析失敗時回傳空字串而不是把錯誤往外
// 傳——因為呼叫端（handleToolUse）已經決定好要用這個值退場，就算解析失敗，
// 也應該讓迴圈以空字串訊息正常結束，而不是讓一個格式錯誤的參數擋住整個退場流程。
func toolInputArg(input json.RawMessage, key string) string {
	args, err := parseToolArguments(input)
	if err != nil {
		return ""
	}
	return args[key]
}
