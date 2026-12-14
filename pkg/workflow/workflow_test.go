package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
)

// mockCaller 依呼叫順序回傳預先設定好的 *anthropic.Message，並記錄每次呼叫
// 收到的 messages/tools，供測試驗證歷史陣列的組裝方式（2026-10-26 Stage 1+2
// 重構步驟 4：取代舊版回傳純文字的 mockCaller，改成實作 MessageCreator）。
type mockCaller struct {
	responses   []*anthropic.Message
	calls       int
	gotSystem   []string
	gotMessages [][]anthropic.MessageParam
	gotTools    [][]anthropic.ToolUnionParam
}

func (m *mockCaller) CreateMessage(_ context.Context, system string, messages []anthropic.MessageParam, tools []anthropic.ToolUnionParam) (*anthropic.Message, error) {
	idx := m.calls
	m.calls++
	m.gotSystem = append(m.gotSystem, system)
	m.gotMessages = append(m.gotMessages, messages)
	m.gotTools = append(m.gotTools, tools)
	if idx >= len(m.responses) {
		return nil, errors.New("mockCaller: 沒有更多預設回應")
	}
	return m.responses[idx], nil
}

// mockTool 是測試用的 Tool 實作，不依賴任何真實工具（例如 pkg/tools），
// 用來驗證 Loop 對 Tool 介面的通用派送邏輯，跟具體工具無關。
type mockTool struct {
	name        string
	description string
	calls       []map[string]string
	returnValue string
	returnErr   error
}

func (t *mockTool) Name() string        { return t.name }
func (t *mockTool) Description() string { return t.description }

// InputSchema 回傳一個最小合法的空 schema——這個測試檔不驗證 schema 內容，
// 只需要滿足 Tool 介面（2026-10-26 Stage 1+2 重構步驟 2 新增此方法）。
func (t *mockTool) InputSchema() anthropic.ToolInputSchemaParam {
	return anthropic.ToolInputSchemaParam{}
}

func (t *mockTool) Execute(_ context.Context, arguments map[string]string) (string, error) {
	t.calls = append(t.calls, arguments)
	if t.returnErr != nil {
		return "", t.returnErr
	}
	return t.returnValue, nil
}

func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// --- 測試用的 *anthropic.Message 建構輔助函式 ---
//
// 關鍵限制：anthropic.ContentBlockUnion 的 AsText()/AsToolUse() 等 accessor
// 實際上是從內部欄位 JSON.raw（原始 JSON 字串）重新 Unmarshal 出對應的具體型別
// （見 anthropic-sdk-go 原始碼 message.go），不是直接讀取 struct 的欄位值。
// 所以這裡故意透過 json.Unmarshal 建構測試用的 *anthropic.Message（模擬
// httptest.Server 真正回傳 JSON 再被 SDK 解析的路徑），而不是直接用 Go struct
// literal 組出 anthropic.Message{...}——後者會導致 AsText()/AsToolUse() 讀到
// 空的 JSON.raw、回傳零值，測試會得到錯誤的斷言結果。

func mustParseMessage(t *testing.T, raw string) *anthropic.Message {
	t.Helper()
	var msg anthropic.Message
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("解析測試用 message JSON 失敗: %v（原始內容: %s）", err, raw)
	}
	return &msg
}

func endTurnMessage(t *testing.T, text string) *anthropic.Message {
	t.Helper()
	textJSON, err := json.Marshal(text)
	if err != nil {
		t.Fatalf("序列化測試文字失敗: %v", err)
	}
	raw := fmt.Sprintf(`{
		"id": "msg", "type": "message", "role": "assistant", "model": "claude-test",
		"content": [{"type": "text", "text": %s}],
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 1, "output_tokens": 1}
	}`, textJSON)
	return mustParseMessage(t, raw)
}

func toolUseMessage(t *testing.T, toolUseID, name string, input map[string]string) *anthropic.Message {
	t.Helper()
	inputJSON, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("序列化測試用 input 失敗: %v", err)
	}
	raw := fmt.Sprintf(`{
		"id": "msg", "type": "message", "role": "assistant", "model": "claude-test",
		"content": [{"type": "tool_use", "id": %q, "name": %q, "input": %s}],
		"stop_reason": "tool_use",
		"usage": {"input_tokens": 1, "output_tokens": 1}
	}`, toolUseID, name, inputJSON)
	return mustParseMessage(t, raw)
}

func pauseTurnMessage(t *testing.T, text string) *anthropic.Message {
	t.Helper()
	textJSON, err := json.Marshal(text)
	if err != nil {
		t.Fatalf("序列化測試文字失敗: %v", err)
	}
	raw := fmt.Sprintf(`{
		"id": "msg", "type": "message", "role": "assistant", "model": "claude-test",
		"content": [{"type": "text", "text": %s}],
		"stop_reason": "pause_turn",
		"usage": {"input_tokens": 1, "output_tokens": 1}
	}`, textJSON)
	return mustParseMessage(t, raw)
}

func refusalMessage(t *testing.T) *anthropic.Message {
	t.Helper()
	raw := `{
		"id": "msg", "type": "message", "role": "assistant", "model": "claude-test",
		"content": [],
		"stop_reason": "refusal",
		"usage": {"input_tokens": 1, "output_tokens": 0}
	}`
	return mustParseMessage(t, raw)
}

func TestLoop_Run_CompletesOnFirstStep(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		endTurnMessage(t, "分析完成：2330 近期走勢偏多"),
	}}

	loop := NewLoop(caller, nil, silentLogger())
	result, err := loop.Run(context.Background(), "分析 2330")
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if result.Status != StatusCompleted {
		t.Errorf("預期 Status 為 COMPLETED，實際為 %q", result.Status)
	}
	if result.Message != "分析完成：2330 近期走勢偏多" {
		t.Errorf("預期 Message 為模型的文字回答，實際為 %q", result.Message)
	}
	if caller.calls != 1 {
		t.Errorf("預期模型只被呼叫 1 次，實際呼叫 %d 次", caller.calls)
	}
	if len(caller.gotMessages[0]) != 1 {
		t.Errorf("預期第一次呼叫只帶 1 則訊息（使用者問題），實際為 %d 則", len(caller.gotMessages[0]))
	}
}

func TestLoop_Run_PassesSystemPromptOnEveryStep(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		toolUseMessage(t, "toolu_1", "get_daily_kline", map[string]string{"stock_id": "2330"}),
		endTurnMessage(t, "分析完成"),
	}}
	tool := &mockTool{name: "get_daily_kline", description: "查詢日 K", returnValue: "K 線資料"}

	loop := NewLoop(caller, []Tool{tool}, silentLogger())
	loop.SystemPrompt = "你是測試用的系統提示"

	if _, err := loop.Run(context.Background(), "分析 2330"); err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if len(caller.gotSystem) != 2 {
		t.Fatalf("預期模型被呼叫 2 次，實際 %d 次", len(caller.gotSystem))
	}
	for i, got := range caller.gotSystem {
		if got != "你是測試用的系統提示" {
			t.Errorf("預期第 %d 輪帶有 SystemPrompt，實際為 %q", i+1, got)
		}
	}
}

func TestLoop_Run_DefaultSystemPromptIsEmpty(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{endTurnMessage(t, "ok")}}

	loop := NewLoop(caller, nil, silentLogger())
	if _, err := loop.Run(context.Background(), "hi"); err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if caller.gotSystem[0] != "" {
		t.Errorf("預期未設定時 system 為空字串，實際為 %q", caller.gotSystem[0])
	}
}

func TestLoop_Run_ToolUseThenCompleted(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		toolUseMessage(t, "toolu_1", "get_daily_kline", map[string]string{"stock_id": "2330"}),
		endTurnMessage(t, "分析完成"),
	}}
	tool := &mockTool{name: "get_daily_kline", returnValue: "日期,開,高,低,收\n2024-01-01,100,110,90,105\n"}

	loop := NewLoop(caller, []Tool{tool}, silentLogger())
	result, err := loop.Run(context.Background(), "分析 2330")
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if result.Status != StatusCompleted {
		t.Errorf("預期 Status 為 COMPLETED，實際為 %q", result.Status)
	}
	if caller.calls != 2 {
		t.Errorf("預期模型被呼叫 2 次，實際呼叫 %d 次", caller.calls)
	}
	if len(tool.calls) != 1 || tool.calls[0]["stock_id"] != "2330" {
		t.Errorf("預期工具被呼叫 1 次（stock_id=2330），實際為 %v", tool.calls)
	}
	// 第二次呼叫的歷史應該是：user(問題) + assistant(tool_use) + user(tool_result)。
	if len(caller.gotMessages[1]) != 3 {
		t.Fatalf("預期第二次呼叫帶有 3 則歷史訊息，實際為 %d 則", len(caller.gotMessages[1]))
	}
	if caller.gotMessages[1][2].Role != anthropic.MessageParamRoleUser {
		t.Errorf("預期第三則訊息（tool_result）的 role 為 user，實際為 %q", caller.gotMessages[1][2].Role)
	}
}

func TestLoop_Run_UnknownToolName_ContinuesWithErrorToolResult(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		toolUseMessage(t, "toolu_1", "not_a_real_tool", nil),
		endTurnMessage(t, "修正後完成"),
	}}
	tool := &mockTool{name: "get_daily_kline"}

	loop := NewLoop(caller, []Tool{tool}, silentLogger())
	result, err := loop.Run(context.Background(), "分析 2330")
	if err != nil {
		t.Fatalf("預期第二輪成功，卻回傳錯誤: %v", err)
	}
	if result.Status != StatusCompleted {
		t.Errorf("預期 Status 為 COMPLETED，實際為 %q", result.Status)
	}
	if len(tool.calls) != 0 {
		t.Errorf("預期已知工具未被呼叫，實際為 %v", tool.calls)
	}
	if caller.calls != 2 {
		t.Errorf("預期模型被呼叫 2 次，實際呼叫 %d 次", caller.calls)
	}
}

func TestLoop_Run_ToolExecuteError_ContinuesThenGivesUp(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		toolUseMessage(t, "toolu_1", "get_daily_kline", map[string]string{"stock_id": "9999"}),
		toolUseMessage(t, "toolu_2", toolNameGiveUp, map[string]string{"reason": "FinMind 查不到這支股票的資料"}),
	}}
	tool := &mockTool{name: "get_daily_kline", returnErr: errors.New("network down")}

	loop := NewLoop(caller, []Tool{tool}, silentLogger())
	result, err := loop.Run(context.Background(), "分析 9999")
	if err != nil {
		t.Fatalf("預期成功結束（以 UNABLE_TO_SOLVE 退場），卻回傳錯誤: %v", err)
	}
	if result.Status != StatusUnableToSolve {
		t.Errorf("預期 Status 為 UNABLE_TO_SOLVE，實際為 %q", result.Status)
	}
	if result.Message != "FinMind 查不到這支股票的資料" {
		t.Errorf("預期 Message 為 give_up 的 reason 參數，實際為 %q", result.Message)
	}
}

func TestLoop_Run_AskUser_ExitsImmediately(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		toolUseMessage(t, "toolu_1", toolNameAskUser, map[string]string{"question": "請問要分析哪一支股票？"}),
	}}

	loop := NewLoop(caller, nil, silentLogger())
	result, err := loop.Run(context.Background(), "幫我分析股票")
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if result.Status != StatusNeedsUserInput {
		t.Errorf("預期 Status 為 NEEDS_USER_INPUT，實際為 %q", result.Status)
	}
	if result.Message != "請問要分析哪一支股票？" {
		t.Errorf("預期 Message 為 ask_user 的 question 參數，實際為 %q", result.Message)
	}
	if caller.calls != 1 {
		t.Errorf("預期模型只被呼叫 1 次，實際呼叫 %d 次", caller.calls)
	}
}

func TestLoop_Run_PauseTurn_ResendsAsIsAndContinues(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{
		pauseTurnMessage(t, "長時間執行中……"),
		endTurnMessage(t, "繼續完成分析"),
	}}

	loop := NewLoop(caller, nil, silentLogger())
	result, err := loop.Run(context.Background(), "分析 2330")
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if result.Status != StatusCompleted {
		t.Errorf("預期 Status 為 COMPLETED，實際為 %q", result.Status)
	}
	// pause_turn 時不應該新增任何 user 訊息，只是把 assistant 內容原樣送回。
	if len(caller.gotMessages[1]) != 2 {
		t.Fatalf("預期第二次呼叫帶有 2 則歷史訊息（user+assistant，無新增 user 訊息），實際為 %d 則", len(caller.gotMessages[1]))
	}
}

func TestLoop_Run_Refusal_ReturnsError(t *testing.T) {
	caller := &mockCaller{responses: []*anthropic.Message{refusalMessage(t)}}

	loop := NewLoop(caller, nil, silentLogger())
	_, err := loop.Run(context.Background(), "分析 2330")
	if err == nil {
		t.Fatal("預期 stop_reason=refusal 時回傳錯誤")
	}
}

func TestLoop_Run_CreateMessageError_ReturnsErrorImmediately(t *testing.T) {
	caller := &mockCaller{responses: nil} // 第一次呼叫就會因為沒有預設回應而回傳 error

	loop := NewLoop(caller, nil, silentLogger())
	_, err := loop.Run(context.Background(), "分析 2330")
	if err == nil {
		t.Fatal("預期 CreateMessage 回傳錯誤時，Run 立即回傳錯誤（不重試）")
	}
	if caller.calls != 1 {
		t.Errorf("預期只呼叫 1 次（不重試），實際呼叫 %d 次", caller.calls)
	}
}

func TestLoop_Run_MaxStepsReached_ReturnsMaxStepsReachedStatus(t *testing.T) {
	responses := make([]*anthropic.Message, 0, MaxSteps)
	for i := 0; i < MaxSteps; i++ {
		responses = append(responses, toolUseMessage(t, fmt.Sprintf("toolu_%d", i), "get_daily_kline", map[string]string{"stock_id": "2330"}))
	}
	caller := &mockCaller{responses: responses}
	tool := &mockTool{name: "get_daily_kline", returnValue: "日期,開,高,低,收\n2024-01-01,100,110,90,105\n"}

	loop := NewLoop(caller, []Tool{tool}, silentLogger())
	result, err := loop.Run(context.Background(), "一直查")
	if err != nil {
		t.Fatalf("預期跑滿 maxSteps 後正常回傳（不報錯），卻回傳錯誤: %v", err)
	}
	if result.Status != StatusMaxStepsReached {
		t.Errorf("預期 Status 為 MAX_STEPS_REACHED，實際為 %q", result.Status)
	}
	if caller.calls != MaxSteps {
		t.Errorf("預期模型被呼叫 %d 次（=MaxSteps），實際呼叫 %d 次", MaxSteps, caller.calls)
	}
}

func TestNewLoop_BuildsRegistryFromToolsSliceAndAutoAddsTerminalTools(t *testing.T) {
	toolA := &mockTool{name: "tool_a"}
	toolB := &mockTool{name: "tool_b"}

	loop := NewLoop(&mockCaller{}, []Tool{toolA, toolB}, silentLogger())
	// 2026-10-26 步驟 4：NewLoop 會自動加上 ask_user / give_up，所以註冊表
	// 應該有 4 個工具，不是只有傳入的 2 個。
	if len(loop.Tools) != 4 {
		t.Fatalf("預期註冊表有 4 個工具（含自動加入的 ask_user/give_up），實際為 %d 個", len(loop.Tools))
	}
	if loop.Tools["tool_a"] != toolA {
		t.Error("預期 tool_a 能在註冊表中找到對應的 mockTool")
	}
	if loop.Tools["tool_b"] != toolB {
		t.Error("預期 tool_b 能在註冊表中找到對應的 mockTool")
	}
	if _, ok := loop.Tools[toolNameAskUser]; !ok {
		t.Error("預期註冊表自動包含 ask_user")
	}
	if _, ok := loop.Tools[toolNameGiveUp]; !ok {
		t.Error("預期註冊表自動包含 give_up")
	}
}

func TestNewLoop_ToolParamsIncludeAllToolsWithDescription(t *testing.T) {
	toolA := &mockTool{name: "tool_a", description: "工具 A 的說明"}

	loop := NewLoop(&mockCaller{}, []Tool{toolA}, silentLogger())
	if len(loop.toolParams) != 3 {
		t.Fatalf("預期 toolParams 有 3 個（tool_a + ask_user + give_up），實際為 %d 個", len(loop.toolParams))
	}

	names := make(map[string]bool, len(loop.toolParams))
	for _, tp := range loop.toolParams {
		if tp.OfTool == nil {
			t.Fatalf("預期每個 toolParams 元素的 OfTool 都不是 nil")
		}
		names[tp.OfTool.Name] = true
		if tp.OfTool.Name == "tool_a" && tp.OfTool.Description.Value != "工具 A 的說明" {
			t.Errorf("預期 tool_a 的 Description 為 %q，實際為 %q", "工具 A 的說明", tp.OfTool.Description.Value)
		}
	}
	if !names["tool_a"] || !names[toolNameAskUser] || !names[toolNameGiveUp] {
		t.Errorf("預期 toolParams 包含 tool_a、ask_user、give_up，實際為 %v", names)
	}
}
