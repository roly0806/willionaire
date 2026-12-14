package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// newTestCaller 建立一個指向本地 httptest.Server 的 ClaudeCaller，
// 關掉 SDK 內建的自動重試（WithMaxRetries(0)）讓測試結果可預期、不因重試拖慢。
func newTestCaller(baseURL string) *ClaudeCaller {
	return &ClaudeCaller{
		client: anthropic.NewClient(
			option.WithBaseURL(baseURL),
			option.WithAPIKey("test-key"),
			option.WithMaxRetries(0),
		),
		model:     "claude-test",
		maxTokens: 100,
	}
}

func TestClaudeCaller_CreateMessage_SendsHistoryAndTools(t *testing.T) {
	var gotBody anthropic.MessageNewParams

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-test",
			"content": [{"type": "tool_use", "id": "toolu_1", "name": "get_daily_kline", "input": {"stock_id": "2330"}}],
			"stop_reason": "tool_use",
			"usage": {"input_tokens": 1, "output_tokens": 1}
		}`))
	}))
	defer srv.Close()

	c := newTestCaller(srv.URL)

	messages := []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock("分析 2330")),
		anthropic.NewAssistantMessage(anthropic.NewTextBlock("好，我先查一下 K 線")),
	}
	tools := []anthropic.ToolUnionParam{
		anthropic.ToolUnionParamOfTool(anthropic.ToolInputSchemaParam{}, "get_daily_kline"),
	}

	msg, err := c.CreateMessage(context.Background(), "你是測試助理", messages, tools)
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}

	// 驗證請求確實把多輪歷史與 tools 原封不動送出去。
	if len(gotBody.Messages) != 2 {
		t.Fatalf("預期請求帶有 2 則歷史訊息，實際為 %d 則", len(gotBody.Messages))
	}
	if len(gotBody.Tools) != 1 {
		t.Fatalf("預期請求帶有 1 個工具定義，實際為 %d 個", len(gotBody.Tools))
	}
	if len(gotBody.System) != 1 || gotBody.System[0].Text != "你是測試助理" {
		t.Fatalf("預期請求帶有 system prompt「你是測試助理」，實際為 %+v", gotBody.System)
	}

	// 驗證回傳的是完整 *anthropic.Message，StopReason 跟 Content 都原樣保留，
	// 不會在 pkg/llm 這一層被抽成單一字串或預先判斷。
	if msg.StopReason != anthropic.StopReasonToolUse {
		t.Errorf("預期 StopReason 為 tool_use，實際為 %q", msg.StopReason)
	}
	if len(msg.Content) != 1 || msg.Content[0].Type != "tool_use" {
		t.Fatalf("預期 Content 保留原始的 tool_use block，實際為 %+v", msg.Content)
	}
	toolUse := msg.Content[0].AsToolUse()
	if toolUse.Name != "get_daily_kline" {
		t.Errorf("預期 tool_use block 的 Name 為 get_daily_kline，實際為 %q", toolUse.Name)
	}
}

func TestClaudeCaller_CreateMessage_EmptySystemOmitsSystemField(t *testing.T) {
	var gotBody anthropic.MessageNewParams

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-test",
			"content": [{"type": "text", "text": "ok"}],
			"stop_reason": "end_turn",
			"usage": {"input_tokens": 1, "output_tokens": 1}
		}`))
	}))
	defer srv.Close()

	c := newTestCaller(srv.URL)
	if _, err := c.CreateMessage(context.Background(), "", []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock("prompt")),
	}, nil); err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if len(gotBody.System) != 0 {
		t.Errorf("預期 system 為空字串時請求不帶 system 欄位，實際為 %+v", gotBody.System)
	}
}

func TestClaudeCaller_CreateMessage_EmptyContentIsNotError(t *testing.T) {
	// CreateMessage 不該把「沒有 text block」視為錯誤，因為純 tool_use 回應、
	// 甚至空 content，都是呼叫端（workflow.Loop）自己要處理的合法情境。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-test",
			"content": [],
			"stop_reason": "end_turn",
			"usage": {"input_tokens": 1, "output_tokens": 0}
		}`))
	}))
	defer srv.Close()

	c := newTestCaller(srv.URL)

	msg, err := c.CreateMessage(context.Background(), "", []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock("prompt")),
	}, nil)
	if err != nil {
		t.Fatalf("預期 content 為空時不應回傳錯誤，實際為: %v", err)
	}
	if len(msg.Content) != 0 {
		t.Errorf("預期 Content 為空陣列，實際為 %+v", msg.Content)
	}
}

func TestClaudeCaller_CreateMessage_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`))
	}))
	defer srv.Close()

	c := newTestCaller(srv.URL)

	_, err := c.CreateMessage(context.Background(), "", []anthropic.MessageParam{
		anthropic.NewUserMessage(anthropic.NewTextBlock("prompt")),
	}, nil)
	if err == nil {
		t.Fatal("預期 API 回傳非 2xx 狀態時，CreateMessage 回傳錯誤")
	}
	if !strings.Contains(err.Error(), "invalid x-api-key") {
		t.Errorf("預期錯誤訊息包含 Anthropic 回傳的錯誤訊息，實際為 %v", err)
	}
}

func TestNewClaudeCallerFromEnv_UsesDefaults(t *testing.T) {
	c := NewClaudeCallerFromEnv()
	if c.model != defaultClaudeModel {
		t.Errorf("預期 model 為預設值 %q，實際為 %q", defaultClaudeModel, c.model)
	}
	if c.maxTokens != defaultMaxTokens {
		t.Errorf("預期 maxTokens 為預設值 %d，實際為 %d", defaultMaxTokens, c.maxTokens)
	}
}
