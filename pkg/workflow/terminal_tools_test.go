package workflow

import (
	"context"
	"strings"
	"testing"
)

func TestAskUserTool_Name(t *testing.T) {
	tool := NewAskUserTool()
	if tool.Name() != "ask_user" {
		t.Errorf("預期 Name() 為 ask_user，實際為 %q", tool.Name())
	}
}

func TestAskUserTool_Description_ContainsNameAndArg(t *testing.T) {
	tool := NewAskUserTool()
	desc := tool.Description()
	if !strings.Contains(desc, "ask_user") {
		t.Errorf("預期 Description 包含工具名稱，實際為 %q", desc)
	}
	if !strings.Contains(desc, "question") {
		t.Errorf("預期 Description 包含參數名稱 question，實際為 %q", desc)
	}
}

func TestAskUserTool_InputSchema_RequiresQuestion(t *testing.T) {
	tool := NewAskUserTool()
	schema := tool.InputSchema()

	if len(schema.Required) != 1 || schema.Required[0] != "question" {
		t.Errorf("預期 Required 僅包含 question，實際為 %v", schema.Required)
	}
	props, ok := schema.Properties.(map[string]any)
	if !ok {
		t.Fatalf("預期 Properties 為 map[string]any，實際為 %T", schema.Properties)
	}
	if _, ok := props["question"]; !ok {
		t.Errorf("預期 Properties 包含 question 欄位定義，實際為 %v", props)
	}
}

func TestAskUserTool_Execute_ReturnsFixedAcknowledgement(t *testing.T) {
	tool := NewAskUserTool()
	result, err := tool.Execute(context.Background(), map[string]string{"question": "請問股票代號是？"})
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if !strings.Contains(result, "請問股票代號是？") {
		t.Errorf("預期回傳內容包含問題文字，實際為 %q", result)
	}
}

func TestGiveUpTool_Name(t *testing.T) {
	tool := NewGiveUpTool()
	if tool.Name() != "give_up" {
		t.Errorf("預期 Name() 為 give_up，實際為 %q", tool.Name())
	}
}

func TestGiveUpTool_Description_ContainsNameAndArg(t *testing.T) {
	tool := NewGiveUpTool()
	desc := tool.Description()
	if !strings.Contains(desc, "give_up") {
		t.Errorf("預期 Description 包含工具名稱，實際為 %q", desc)
	}
	if !strings.Contains(desc, "reason") {
		t.Errorf("預期 Description 包含參數名稱 reason，實際為 %q", desc)
	}
}

func TestGiveUpTool_InputSchema_RequiresReason(t *testing.T) {
	tool := NewGiveUpTool()
	schema := tool.InputSchema()

	if len(schema.Required) != 1 || schema.Required[0] != "reason" {
		t.Errorf("預期 Required 僅包含 reason，實際為 %v", schema.Required)
	}
	props, ok := schema.Properties.(map[string]any)
	if !ok {
		t.Fatalf("預期 Properties 為 map[string]any，實際為 %T", schema.Properties)
	}
	if _, ok := props["reason"]; !ok {
		t.Errorf("預期 Properties 包含 reason 欄位定義，實際為 %v", props)
	}
}

func TestGiveUpTool_Execute_ReturnsFixedAcknowledgement(t *testing.T) {
	tool := NewGiveUpTool()
	result, err := tool.Execute(context.Background(), map[string]string{"reason": "缺少必要資料"})
	if err != nil {
		t.Fatalf("預期成功，卻回傳錯誤: %v", err)
	}
	if !strings.Contains(result, "缺少必要資料") {
		t.Errorf("預期回傳內容包含原因文字，實際為 %q", result)
	}
}

// 確保 AskUserTool / GiveUpTool 真的滿足 workflow.Tool 介面，
// 且能被 NewLoop 塞進通用的工具註冊表（跟 mockTool / GetDailyKLineTool 同等地位）。
func TestTerminalTools_SatisfyToolInterfaceAndRegistry(t *testing.T) {
	var _ Tool = NewAskUserTool()
	var _ Tool = NewGiveUpTool()

	loop := NewLoop(&mockCaller{}, []Tool{NewAskUserTool(), NewGiveUpTool()}, silentLogger())
	if len(loop.Tools) != 2 {
		t.Fatalf("預期註冊表有 2 個工具，實際為 %d 個", len(loop.Tools))
	}
	if _, ok := loop.Tools["ask_user"]; !ok {
		t.Error("預期註冊表能以 ask_user 查到對應工具")
	}
	if _, ok := loop.Tools["give_up"]; !ok {
		t.Error("預期註冊表能以 give_up 查到對應工具")
	}
}
