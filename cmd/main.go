// Willionaire — 台股盤後分析 AI Agent Harness
//
// Day3：串接 Naive Agent Loop（pkg/workflow）、FinMind Tool（pkg/tools）
// 與 Claude LLM Provider（pkg/llm），並改用 CLI 參數接收使用者的初始問題。
//
// 2026-10-26（Stage 1+2 重構步驟 4）：workflow.Loop.Run 的簽章從
// (ctx, prompt string) (*guardrail.Output, error) 改成
// (ctx, userQuestion string) (*workflow.Result, error)——不再需要先組一大段
// 包含 Output Schema 指令的 prompt 字串，直接把使用者問題傳進去即可，工具說明
// 交給 workflow.NewLoop 內部組裝 Claude 原生 tools 參數。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/roly/willionaire/pkg/llm"
	"github.com/roly/willionaire/pkg/logger"
	"github.com/roly/willionaire/pkg/tools"
	"github.com/roly/willionaire/pkg/workflow"
)

// defaultQuestion 是沒有透過 CLI 參數提供問題時使用的預設問題，
// 方便在還沒設定好 API Key 之類條件時，仍能直接跑起整個流程做基本驗證。
const defaultQuestion = "請幫我分析台積電（2330）最近的股價走勢。"

func main() {
	log, closeFn, err := logger.New(logger.Options{
		Dir:   "logs",
		Level: slog.LevelInfo,
	})
	if err != nil {
		panic(err)
	}
	defer func() {
		if cerr := closeFn(); cerr != nil {
			// Logger 已可能無法使用，改用標準錯誤輸出。
			_, _ = os.Stderr.WriteString("logger close error: " + cerr.Error() + "\n")
		}
	}()
	slog.SetDefault(log)

	flag.Parse()
	question := defaultQuestion
	if args := flag.Args(); len(args) > 0 {
		question = strings.Join(args, " ")
	}

	slog.Info("willionaire agent harness 啟動",
		"stage", "day3",
		"maxSteps", workflow.MaxSteps,
		"question", question,
	)

	caller := llm.NewClaudeCallerFromEnv()
	finMind := tools.NewFinMindClient()
	// ask_user / give_up 兩個 terminal tools 不需要在這裡手動加入——
	// workflow.NewLoop 會自動註冊它們（見 pkg/workflow/workflow.go 的
	// NewLoop 說明），這裡只需要列出業務工具。
	availableTools := []workflow.Tool{tools.NewGetDailyKLineTool(finMind)}

	loop := workflow.NewLoop(caller, availableTools, log)

	result, err := loop.Run(context.Background(), question)
	if err != nil {
		slog.Error("agent loop 執行失敗", "error", err)
		os.Exit(1)
	}

	fmt.Println("=== Agent 最終輸出 ===")
	fmt.Printf("Status:  %s\n", result.Status)
	fmt.Printf("Message: %s\n", result.Message)
}
