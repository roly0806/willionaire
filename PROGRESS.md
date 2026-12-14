# PROGRESS.md — 開發進度記錄

> 目的：讓不同 agent chat 視窗切換時，能快速掌握前次工作進度與狀態，接續開發。
> 更新時機：每次完成一個階段性任務後，請更新本檔案。

---

## 目前狀態總覽

- **對照 `DESIGN.md` Roadmap 進度**：Day 1、Day 2、Day 3 ✅ 完成 ／ Day 4 ⬜ 尚未開始
- **專案可 build / run / test**：✅（`go build ./...`、`go vet ./...`、`go test ./...` 皆可正常執行，`gofmt -l .` 乾淨）
- **端到端手動驗證**：✅ 跑過 `go run ./cmd/main.go "分析 2330 最近走勢"`。因為 Claude API Key 尚未備妥（見下方開放問題），最後一步呼叫 Claude 失敗，但驗證了 Auto-Retry（重試 3 次）、錯誤逐層包裝（`llm` → `guardrail` → `workflow` → `main`）、Console + 檔案雙輸出、以及優雅退出（無 panic，`exit status 1`）皆正常運作。
- **Git 狀態**：Day 2 變更已 commit（`ede7345`）；Day 3 完成的變更與 2026-10-11 的 SDK 換裝已 commit（`1597854`）。2026-10-26 確認 `git status` 乾淨、無未 commit 變更。
- **2026-12-14 晚間**：日 K 事實摘要已落地。同日稍後使用者改了 `cmd/prompts/system.md` 的回答格式（條列、分段走勢、不要逐條改寫摘要），並重跑 2383 與 2412。詳見下方「回答格式改寫後的重跑」。變更尚未 commit。
- **2026-10-26 近況**：使用者已自行完成 Stage 3（`STRUCTURED_OUTPUT.md`）學習但忘記同步更新 `docs/WILLY_STUDY_ROADMAP.md`，已補上狀態標記（詳細筆記待補）。同時確認 Stage 1+2（`TOOL_USE.md` / `STOP_REASON_FALLBACK.md`）的架構決策**尚未落地到程式碼**——`pkg/llm.ClaudeCaller.Call` 仍是 `Call(ctx, prompt) (string, error)` 的陽春簽名、`pkg/workflow.Loop` 歷史仍是字串拼接、`pkg/guardrail.Output/Status` 仍是自製 JSON enum，完全沒有用到 SDK 原生 `tool_use`/`stop_reason`。已拍板啟動 Stage 1+2 重構，詳見下方「已確認（2026-10-26）」。**同日稍晚**已完成全部 6 個步驟：`pkg/llm.CreateMessage` 新增、`workflow.Tool` 補 `InputSchema()`、新增 `ask_user`/`give_up` terminal tools、**`Loop.Run` 改用原生 `tool_use` + `stop_reason`、整個 `pkg/guardrail` 套件移除**，詳見下方對應的「完成記錄」。Stage 1+2 架構重構至此全部落地，`go build`/`vet`/`test`/`gofmt` 全過。

---

## 已完成（2026-12-14：回答格式改寫後的重跑）

使用者改的是 `cmd/prompts/system.md`「回答格式」：四段用標題與條列；數字仍取自摘要，但用自己的話說明走勢；不要逐條改寫摘要欄位（例子是不要寫「連續下跌天數為 0」）；整數價格省略小數；趨勢用少數階段並給一句結論；跳空只在影響目前價位時提到。資料邊界沒有改。

**重跑**（皆 `COMPLETED`、2 輪、`end_turn`）

| 問題 | 為何選它 | 輸出 | 耗時 |
|---|---|---|---|
| `分析 2383 台光電 最近走勢` | 與 v3 同一檔，看風格是否恢復 | `logs/report-2383-v4.txt` | 約 25 秒 |
| `分析 2412 中華電 最近走勢` | 近 30 日約 +6%，走勢與 2383 的下跌不同 | `logs/report-2412.txt` | 約 18 秒 |

**風格**：兩份都恢復成標題加條列，價格一段可掃描，趨勢分成幾個階段並有一句結論。篇幅接近最初的 `logs/report-2383.txt`，沒有變成長文。2383 的整數價已去掉 `.00`；2412 仍寫 `171.00`。兩份都還是寫了「連續下跌天數／連續減少天數為 0」，和格式裡的例子相反。2383 仍把 8 個跳空都寫進階段敘事，不只寫影響目前價位的那一個。2383 再度出現「based於」。

**數字**（對過 FinMind 這 30 筆）：2383 的高低價、收盤、漲跌幅、3469 張、5 日均量 3978.2、20 日均量 5392.3、0.64 倍、11/20 收盤 2810、12/04 收盤 4470，皆正確。這次沒有自己另算 5 日倍數。2412 的 171（11/19 與 12/14 盤中都有）、最低 156.5（11/11）、收盤 169、單日 +0.50（+0.30%）、區間 +10（+6.29%）、11761 張約為 20 日均量的 0.40 倍、11/24 的 62074 張與 11/30 的 62586 張，皆正確。

**仍講過頭的地方**
- 2412 寫「由 159.50 一路墊高、連日收高」。12/03 收盤的確是 159.5，但其後 12/08（166→164.5）、12/11（169→168.5）都有回檔，不是連日收高。
- 2412 量價段使用「創高」。12/14 盤中 171 是再度碰到 11/19 已經出現過的區間最高，報告另一處寫「再度觸及」是準的。
- 2383 把 11/03～11/20 寫成「一路下探」。終點 11/20 收盤 2810 正確，但中間 11/11 曾收 4500，不是單邊急殺。

**下一步**：格式方向可以留。若還要收緊，優先只處理「不要把連續天數欄位名稱寫進句子」這條已經寫了卻沒被遵守的規則，不要再加新的個案禁詞。2412 的「連日收高」屬於敘事講過頭，和先前 2383 的「逐步萎縮」同一類。

---

## 已完成（2026-12-14：日 K 事實摘要 + 2383 重跑）

上一輪實作在寫完程式後中斷，沒有回報、也沒有更新本檔。本輪接續：先把均量用詞改清楚，再用同一句問題重跑 2383，並用 FinMind 原始資料核對。

**做了什麼**
- `pkg/tools/summary.go`：`SummarizeKLines` 由日 K 算出事實摘要，`FormatKLineReport` 把【摘要】放在【日K】前面。`GetDailyKLineTool.Execute` 改回傳這份組合。摘要只放可驗證的事實：區間高低價與日期（同價取最近一日）、單日與區間漲跌、最新一日是否等於區間極值、最新一日之前 5／20 個交易日的平均成交量（不含最新一日；不足則寫「資料不足」）、最新量相對 20 日均量的倍數、收盤連續下跌天數、成交量連續減少天數、跳空缺口、無成交價日期、開=高=低=收的日期。不輸出「爆量」「偏空」。`Close <= 0` 的列不納入計算。
- 跳空定義：向上為今日最低價高於前一日最高價；向下為今日最高價低於前一日最低價。只記錄日期與缺口區間，不判斷是否回補。
- 均量標籤原為「前 N 日」，容易被讀成區間開頭。已改成「最新一日之前 N 個交易日」。
- `cmd/prompts/system.md`：引用的價格、漲跌幅、成交量、均量、連續天數、跳空必須取自【摘要】或【日K】；摘要沒有的指標（例如均線、乖離率）不得自行計算；使用「創高」「爆量」「連續下跌」「量縮」時必須同時寫出摘要中的依據數字。
- **沒有做**（維持先前決定）：價格均線與乖離率、籌碼面與財務面、`ask_user`／`give_up` 的 description、回答後接續的 session。FinMind 的 `spread` 仍未解析；單日漲跌用收盤價相減，與 `spread` 的定義相同。

**測試**：`pkg/tools/summary_test.go` 覆蓋空資料、全無成交價、單筆、2383 的 12/07–12/11 片段、均量不含最新一日、雙向跳空、排除無成交價並標記平盤價、最新一日未下跌時連續天數為 0、報告同時含【摘要】與【日K】。`go test ./...` 通過。

**2383 重跑**（`go run ./cmd/main.go "分析 2383 台光電 最近走勢"`，輸出 `logs/report-2383-v3.txt`）
- `COMPLETED`，2 輪（`tool_use` → `end_turn`），約 16 秒，沒有被 `max_tokens` 截斷。
- 資料窗口與 v2 不同：v2 是 2026-11-02～12-11；v3 納入 12-14，30 筆變成 2026-11-03～12-14。11-02 的 4835 已不在窗口內，所以「12-04 的 4815 是不是區間最高」的答案已經改變：在這 30 筆裡，4815 就是區間最高。
- 與 FinMind 原始 30 筆逐項核對，報告引用的高低價、日期、收盤、漲跌幅（+1.95%、區間 −16.72%）、成交量（3469 張）、5 日均量 3978.20、20 日均量 5392.30、20 日倍數 0.64、連續天數 0、以及列出的 8 個跳空日期與兩個缺口區間，全部一致。沒有引用 12-05、12-06、12-12、12-13 這類非交易日。

**對照 v2 的四個瑕疵**

| v2 瑕疵 | v3 |
|---|---|
| 把 12-04 的 4815 說成「創高」（當時區間高點是 11-02 的 4835） | 未再用「創高」。在新窗口中 4815 確實是區間最高，報告標成盤中高點 |
| 12-04 的 6586 張稱「爆量」 | 未再使用。量能改引用均量倍數 |
| 把不存在的 12-05 當起點 | 未引用不存在的日期 |
| 「逐步萎縮」，但其中一日量能其實增加 | 未再描述成逐日萎縮，並正確寫出連續減少天數為 0 |

**這次仍有的小瑕疵（先記錄，不因此加規則）**
- 跳空日期列了 8 個，正文卻寫「共 7 次」。
- 摘要只提供相對 20 日均量的倍數。模型自己把 3469／3978.20 說成「約 0.87 倍」；數字正確（實際 0.872），但是自行除出來的。
- 「價漲量縮」相對前一日不成立：12-14 成交 3469 張，高於 12-11 的 2857 張。它只相對 20 日均量（0.64 倍）成立。
- 「缺口未回補」是模型的判斷，摘要沒有提供這項事實。

**下一步建議**：先不要加均線、籌碼或再改 prompt。若要確認這次改善不是只對 2383 這一段空頭有效，下一個步驟是小型評測集（上漲、盤整、查無資料各一）。

---

## 已完成（2026-12-14：首次真實端到端測試 + 成交量單位修正）

**首次真實測試結果**：`claude-sonnet-5` 可用；用 `go run ./cmd/main.go "分析 <代號> <名稱> 最近走勢"` 跑過 2330、3037、2383，三次皆 `COMPLETED`、2 輪完成（第 1 輪 `tool_use` 呼叫 `get_daily_kline`，第 2 輪 `end_turn` 產出報告）、總耗時約 32 秒（第 2 輪生成約 22~24 秒，遠低於 timeout）。沒有被 `max_tokens` 截斷，`refusal` 路徑**尚未**在真實環境觸發過。`ask_user` 已於同日真實觸發（見下方「terminal tools 觸發測試」）；`give_up` 目前仍未觀察到。報告輸出另存於 `logs/report-*.txt`（`logs/` 已被 `.gitignore` 排除；`main.go` 本身只用 `fmt` 印出，不會存檔）。

**發現的問題與處理**
1. **成交量單位不一致**：原本 `FormatKLinesForPrompt` 的標題只寫「成交量」、值為 FinMind 原始 `Trading_Volume`。實測（2383，`Trading_money ÷ Trading_Volume ≈ 當日股價`）確認 FinMind 的單位是**股**；但模型各自猜單位——2330 報告寫「萬張」（自行 ÷1000），3037、2383 寫「萬股」。**修正**：`pkg/tools` 在輸出前統一換算成**張**（`sharesToLots`，÷1000 四捨五入到整數張），標題改為 `開盤(元),最高(元),最低(元),收盤(元),成交量(張)`；`Description()` 也標明單位。
2. **模型文字矛盾**：2383 報告出現「12/04 的 4815 元高點」與「12/04 高點 4470 元」並列（4470 其實是收盤價）。**處理**：`cmd/prompts/system.md` 新增兩條規則——數字單位以工具標題為準、不自行換算；最高/最低/收盤價必須明確標示、不可混用。這只是 prompt 層的緩解；已於同日用真實 API 重跑 2383（輸出存於 `logs/report-2383-v2.txt`）並與 FinMind 原始 30 筆資料逐項核對：成交量全部以「張」呈現且數值與原始資料換算結果一致、最高/收盤價不再混用、價位與跌幅（-9.57%、區間 -23.7%）皆正確；仍殘留的小瑕疵見下一項。
3. 偶發中英混雜／簡體字（「based於」、重測時出現「确认」）：未處理，觀察即可。
4. 重測（2383 v2）仍有的解讀層小瑕疵：把 12/04 的 4815 說成「創高」（其實區間高點是 11/02 的 4835）、12/04 成交量 6586 張稱「爆量」（低於 12/01、12/02）、把不存在的 12/05（週六）當起點、「逐步萎縮」其中 12/10 量其實較前日增加。這屬於模型分析/措辭精確度問題，不是資料或單位錯誤；若要改善需在 prompt 加規則（例如不使用「創高」「爆量」等無明確定義的詞，或給出判斷門檻），先觀察是否值得處理。

**測試**：`pkg/tools` 新增 `TestFormatKLinesForPrompt_HeaderHasUnits`、`TestFormatKLinesForPrompt_VolumeConvertedToLots`（用 2383 的真實值 2,857,499 股 → 2857 張）、`TestSharesToLots`、`TestGetDailyKLineTool_Description_MentionsUnits`。`go build`/`go vet`/`go test`/`gofmt -l .` 全過。

**尚未做／可後續**：workflow 的 log 尚未記錄工具參數（例如 `stock_id`）與 `resp.Usage`（token 用量）；報告數字尚未逐筆與 FinMind 原始資料全面核對（僅 2383 的成交量與部分價位抽查過）。

### terminal tools 觸發測試（同日，只驗證單次執行是否能正確退場，不做接續回答）

| 問題 | 預期 | 實際 |
|---|---|---|
| `幫我分析一下股票` | `ask_user` | ✅ 第 1 輪直接 `ask_user`，`Status=NEEDS_USER_INPUT`，問題為「請問您想分析哪一支股票呢？…」（輸出存 `logs/report-ask-user.txt`） |
| `分析 9999999 最近走勢` | 原以為會 `give_up` | ⚠️ 第 1 輪沒呼叫工具，直接 `ask_user`：「9999999 看起來不是台股常見代號格式…請確認正確代號」。模型把「代號格式不對」當成「需要使用者補充資訊」，而非「無法完成」。 |
| `分析 9999 最近走勢`（FinMind 回傳 `status=200`、`data=[]`，工具成功回傳「（查無資料）」，不是 error） | 可能 `give_up` | ⚠️ 第 1 輪呼叫 `get_daily_kline` 成功，第 2 輪改呼叫 `ask_user`：「查無股票代號 9999 的資料，請確認股票代號是否正確？」。同樣把「查無資料」當成可向使用者確認的問題。 |
| 要求只根據新聞／籌碼／財報分析 2330 大跌原因，並明確要求「不要向我提問」 | 可能 `give_up` | ❌ 沒有 `give_up`。模型仍先呼叫 `get_daily_kline`，然後 `end_turn` 產出 `COMPLETED` 報告：開頭誠實說明缺少新聞／籌碼／財報資料，但後面仍寫了量價分析，並沒有正式宣告「無法完成」。 |

**觀察結論（尚未決定怎麼改，先記錄）**
- `ask_user` 路徑本身可用，問題文字也合理。
- 模型在「資訊不足／查無資料」時偏好 `ask_user`，而不是 `give_up`。從產品角度看，這其實常常比直接放棄更合理；但也代表目前的 `give_up` 觸發條件在真實模型上還沒被觀察到。
- system prompt 的「四段式報告」格式，可能讓模型即使任務要求無法滿足，仍傾向產出一份報告並以 `COMPLETED` 結束，而不是呼叫 `give_up`。
- FinMind 對不存在的代號不會報錯，只回空資料；工具把它當成功並回傳「（查無資料）」。這不是 bug，但會影響模型後續是選 `ask_user`、`give_up` 還是 `COMPLETED`。
- 單次執行已足以驗證「會不會觸發、Status 對不對」。若之後要測「使用者回答 `ask_user` 後繼續跑」，才需要接續歷史的機制；目前 `Loop.Run` 每次都從空歷史開始。

---

## 已完成（2026-12-14：真實 API 測試前的準備——`.env` 載入、max_tokens、system prompt）

背景：使用者即將申請 `ANTHROPIC_API_KEY` 做第一次真實端到端測試，先把測試前該備妥的東西做完。**此時 key 仍未取得，本次一樣只靠 unit test 驗證**（另外用假 key 手動驗證過 `.env` 確實有被載入：請求實際送到 Anthropic 並收到 401，而非「缺少認證」）。

**金鑰管理**
- 新增 `.env.example`（進版控，只有變數名稱）；`.gitignore` 加入 `.env`（不進版控）。使用者自己 `cp .env.example .env` 填入 key。
- `cmd/main.go` 啟動時呼叫 `godotenv.Load()`（新增依賴 `github.com/joho/godotenv v1.5.1`）：**不覆蓋**已存在的環境變數（shell 的真實 export 優先）；`.env` 不存在視為正常、不報錯。必須在建構 `ClaudeCaller`/`FinMindClient` 之前執行，因為它們建構時就讀環境變數。
- FinMind 維持免費公開端點（300 req/hr），`FINMIND_API_TOKEN` 在 `.env.example` 中以註解列為選填。
- `README.md` 補上快速開始與環境變數說明。

**參數**
- `pkg/llm` `defaultMaxTokens` 1024 → **4096**（只是上限，只按實際輸出計費）。原因：繁中分析報告容易超過 1024，而 `workflow` 遇到 `stop_reason=max_tokens` 會直接報錯。`defaultRequestTimeout` 原為 60 秒，最壞情況（4096 滿輸出約 50~80 秒）偏緊，**已於同日（2026-12-14）、首次真實測試前預先調高為 120 秒**（SDK 預設會重試 2 次，最壞情況總等待時間約 3 × 120 秒）。`maxSteps` 維持 5。

**System Prompt**
- 內容放在 `cmd/prompts/system.md`，由 `cmd/main.go` 用 `//go:embed` 嵌入並設定 `loop.SystemPrompt`。**放在 `cmd/` 而非 `pkg/workflow` 或 `pkg/prompts` 的理由**（`main.go` 的 `systemPrompt` 變數上方也有註解）：prompt 含台股與 `get_daily_kline` 等領域專屬內容，放進 `pkg/workflow` 會破壞「workflow 與領域/工具無關」的邊界；目前只有一份 prompt、一個使用者，不值得開 `pkg/prompts`（出現第二份以上且多處共用時再抽出）。
- 簽章變更：`workflow.MessageCreator.CreateMessage` 與 `llm.ClaudeCaller.CreateMessage` 新增 `system string` 參數（空字串＝不帶 system 欄位）。`Loop` 新增 `SystemPrompt string` 欄位（`NewLoop` 簽章不變，建立後直接設欄位），每輪原樣傳下去。
- prompt 內容刻意簡短：角色與資料邊界（防幻覺）、工作方式（先取資料、失敗先補救）、四段式回答格式、免責聲明。`ask_user`/`give_up` 的觸發條件已在各自的 `Description()` 裡，system prompt 沒有重複寫，避免兩處飄移。**第一版寫短，等真實測試觀察到模型偏差再補規則。**
- 測試：`pkg/workflow` 新增 2 個（每輪都帶 SystemPrompt、預設為空）；`pkg/llm` 驗證 system 有送出、空字串時省略該欄位。
- **驗證**：`go build`/`go vet`/`go test`/`gofmt -l .` 全過。

**拿到 key 之後的第一次真實測試要觀察的重點**：(1) `defaultClaudeModel`（`ModelClaudeSonnet5`）是否可用；(2) 回應是否被 `max_tokens` 截斷；(3) 模型是否正確呼叫 `get_daily_kline`，有沒有過早 `give_up`/`ask_user`；(4) system prompt 的格式要求是否被遵守。

---

## 已確認（2026-10-26：Stage 1+2 架構重構拍板，準備開始落地）

背景：使用者已經學完 Stage 1（`TOOL_USE.md`）、Stage 2（`STOP_REASON_FALLBACK.md`）、Stage 3（`STRUCTURED_OUTPUT.md`），但程式碼仍停留在 Stage 0 等級（純文字 prompt 進出、自製 JSON Status 列舉、字串拼接歷史）。討論後拍板以下決策：

1. **`guardrail.Output`/`Status` 範圍**：大改/拆掉，改用 SDK 原生 `stop_reason` + terminal tools（`ask_user`/`give_up`）取代（對應 `docs/WILLY_STUDY_ROADMAP.md` Stage 2 筆記核心概念 3、4 的結論：不維護兩套平行狀態系統）。
2. **Stage 3 整合範圍**：本輪**排除**，只做 Stage 1+2（原生 `tool_use` + `stop_reason` 退場），Stage 3 的 Structured Output 想法怎麼跟最終報告格式整合，留到下一輪再討論。
3. **執行方式**：拆成小步驟，每步做完都跑 `go build`/`go vet`/`go test`（必要時 `gofmt -l .`），並讓使用者 review 過再進下一步。

**已確認 SDK 無前置障礙**：已安裝的 `github.com/anthropics/anthropic-sdk-go v1.80.0` 完整支援所需能力（`anthropic.NewToolUseBlock` / `anthropic.NewToolResultBlock(toolUseID, content, isError)`、`anthropic.StopReason` 列舉剛好對應 Stage 2 筆記表格七個值、`anthropic.ToolParam{InputSchema, Name}` + `MessageNewParams.Tools []ToolUnionParam`），不需要升級或額外調研。

**規劃的 6 個步驟**（詳見 `docs/WILLY_STUDY_ROADMAP.md` 「待釐清／下次可以接續的方向」）：

1. `pkg/llm`：改 `ClaudeCaller.Call` 簽名，支援 `tools` 參數 + `[]anthropic.MessageParam` 歷史，回傳完整 `*anthropic.Message`（含 `StopReason`）。只動 `pkg/llm` 自己與其測試。
2. `pkg/workflow.Tool`：補上 `InputSchema()`，`GetDailyKLineTool` 補實作。
3. 新增 2 個 terminal tools：`ask_user` / `give_up`。
4. 砍掉 `guardrail.Output`/`Status`/`ParseWithRetry`，`workflow.Loop.Run` 改成維護 `[]anthropic.MessageParam` 歷史、依 `stop_reason` 巢狀 switch-case 分派，`end_turn` 天然代表 `COMPLETED`。
5. 補/改單元測試（`pkg/guardrail` 測試可能大幅縮水或刪除，`pkg/workflow` 改用 mock 的 `*anthropic.Message`）。
6. 收尾：全專案 `go build`/`go vet`/`go test`/`gofmt -l .`，更新本檔案「已完成」區塊。

**已知限制**：`ANTHROPIC_API_KEY` 截至 2026-10-26 仍未取得，本輪重構只能靠 mock/unit test 驗證可行性，不會有真實端到端驗證（跟現有 Stage 0 以來的模式一致）。

**目前進度**：步驟 1～4 已完成（見下方對應的「完成記錄」）。步驟 4 是規劃中最大的一步，核心架構重構已經落地；步驟 5（補/改單元測試）實質上已經隨著步驟 4 一起做完（詳見下方步驟 4 完成記錄），步驟 6（收尾文件更新）即本次更新。

### 步驟 1 完成記錄（`pkg/llm`：新增 `CreateMessage`，支援 tools + 歷史陣列）

- `pkg/llm/claude.go`：新增 `ClaudeCaller.CreateMessage(ctx, messages []anthropic.MessageParam, tools []anthropic.ToolUnionParam) (*anthropic.Message, error)`。
  - 跟舊版 `Call(ctx, prompt) (string, error)` 的差異：`messages` 是完整多輪歷史（呼叫端自己維護累加，`CreateMessage` 不做任何歷史管理）；`tools` 是這次請求要帶的工具定義；回傳值是**完整的 `*anthropic.Message`**（不抽文字、不判斷 `stop_reason`），把判斷邏輯留給呼叫端，呼應 Stage 2 筆記的「兩層架構分工」。
  - 刻意**不**把「content 為空」視為錯誤（跟舊版 `Call` 不同）——純 `tool_use` 回應本來就可能沒有 text block，這是合法情境，不該被 `pkg/llm` 擋下來。
  - **刻意保留舊版 `Call()` 不動**：`guardrail.ModelCaller` 介面與 `workflow.Loop` 目前還是用 `Call()`，這一步只是「新增能力」，不是「替換」，所以全專案在這一步結束時仍可正常 `build`/`vet`/`test`，`cmd/main.go` 不受影響。等步驟 4（`workflow.Loop` 改用 `CreateMessage`、砍掉 `guardrail`）完成後，`Call()` 才會被移除。
- `pkg/llm/claude_test.go`：新增 3 個測試，用 `httptest.Server` 驗證：(1) 多輪歷史 + tools 定義確實原封不動送進請求、回應的 `StopReason`/`Content`（含 `tool_use` block）原樣保留不被抽成字串；(2) `content` 為空陣列時不報錯（跟舊版 `Call` 行為刻意不同）；(3) API 回傳非 2xx 時錯誤訊息包含 Anthropic 原始錯誤文字。
- **驗證**：`go build ./...`、`go vet ./...`、`go test ./...`、`gofmt -l .` 全部通過（包含新測試 3 個全過）。

### 步驟 2 完成記錄（`pkg/workflow.Tool` 補 `InputSchema()`，`GetDailyKLineTool` 補實作）

- `pkg/workflow/workflow.go`：`Tool` 介面新增 `InputSchema() anthropic.ToolInputSchemaParam`。
  - 跟 `Description()` 的分工：`Description()` 回傳的一段文字是「用 prompt 說服模型」的土炮做法（給模型看的人類可讀說明）；`InputSchema()` 回傳結構化 JSON Schema，是要餵進 Claude API 原生 `tools` 參數（`anthropic.ToolUnionParam`）用的，讓 API 層面就知道合法的參數形狀，呼應 `docs/WILLY_STUDY_ROADMAP.md` Stage 1 筆記「對照現有程式碼的缺口」表格。
  - 刻意**只新增方法**：`Loop.Run` 與 `BuildInitialPrompt` 目前仍是舊的字串拼接 prompt 流程，完全沒有用到這個新方法，所以這一步結束時行為不變，只是讓型別介面多一個要求。
- `pkg/tools/tools.go`：`GetDailyKLineTool` 補上 `InputSchema()`，回傳 `stock_id`（必填字串）的 schema，跟 `Description()` 用同一個常數 `argStockID`，避免兩處定義飄移。
- 測試：`pkg/workflow/workflow_test.go` 的 `mockTool` 補上 `InputSchema()`（回傳空殼 schema，測試不驗證內容，只為了滿足介面）；`pkg/tools/tools_test.go` 新增 `TestGetDailyKLineTool_InputSchema_RequiresStockID`，驗證 `Required` 與 `Properties` 內容正確。
- **驗證**：`go build ./...`、`go vet ./...`、`go test ./...`、`gofmt -l .` 全部通過。

### 步驟 3 完成記錄（新增 2 個 terminal tools：`ask_user` / `give_up`）

- 新增 `pkg/workflow/terminal_tools.go`：`AskUserTool`（對應舊架構 `guardrail.StatusNeedsUserInput`）與 `GiveUpTool`（對應 `guardrail.StatusUnableToSolve`），各自有建構子 `NewAskUserTool()` / `NewGiveUpTool()`。
  - **設計理由**（呼應 `docs/WILLY_STUDY_ROADMAP.md` Stage 2 筆記核心概念 4）：`stop_reason == end_turn` 沒辦法區分「真的做完」「缺資訊需要使用者補充」「判斷自己無法解決」這三種業務情境——三者都可能只是模型寫一段文字然後 `end_turn`。與其靠分析文字內容猜語意，改用明確的工具呼叫把後兩種情境結構化：呼叫後 `stop_reason` 會變成 `tool_use`，且可用 `tool_use` block 的 `Name` 欄位精準分辨是哪一種，不需要猜。
  - 放在 `pkg/workflow`（不是 `pkg/tools`）：這兩個是「流程控制」工具，不呼叫任何外部 API，純粹代表 Agent Loop 的退場信號，跟 FinMind 這種外部資料工具的定位不同。
  - `Description()` 內容著重在**明確的觸發條件**（呼應核心概念 5：`description` 是教模型「何時該呼叫我」的主要機制），而非像 `GetDailyKLineTool.Description()` 那樣著重在「這個工具能做什麼」。
  - `InputSchema()`：`ask_user` 必填 `question`（字串），`give_up` 必填 `reason`（字串）。
  - **`Execute()` 刻意是空殼實作**（回傳固定格式的確認字串，例如 `"已向使用者提出問題：%s"`），不是正式的退場邏輯——按照已確認的 6 步驟規劃，真正讓 `Loop` 依工具名稱辨識並中止迴圈的邏輯，是步驟 4（砍掉 `guardrail.Status`、改用 `stop_reason` + 工具名稱做巢狀 switch-case 分派）才會做的事。理論上步驟 4 完成後，`Loop` 會在呼叫到 `Execute()` 之前就先攔截這兩個工具名稱、直接退場。
- `pkg/workflow/terminal_tools_test.go`：涵蓋兩個工具的 `Name()`/`Description()`（含參數名稱）/`InputSchema()`（`Required`/`Properties` 內容）/`Execute()`（固定格式回傳），以及 `TestTerminalTools_SatisfyToolInterfaceAndRegistry`（確認兩者真的滿足 `workflow.Tool` 介面、能被 `NewLoop` 塞進工具註冊表）。
- **驗證**：`go build ./...`、`go vet ./...`、`go test ./...`、`gofmt -l .` 全部通過。
- **尚未接線**：`cmd/main.go` 目前還沒把這兩個新工具加進 `availableTools` 傳給 `NewLoop`——這是刻意的，因為 `Loop.Run` 現在還是靠 `guardrail.ParseWithRetry` 解析自製 JSON 格式，就算把這兩個工具塞進去，模型也不會知道怎麼透過 Claude 原生 `tool_use` 機制呼叫它們（目前的 `BuildInitialPrompt` 也還沒有用到任何工具的 `InputSchema()`）。真正接線留給步驟 4。

### 步驟 4 完成記錄（最大一步：砍掉 `guardrail`，`Loop.Run` 改用原生 `tool_use` + `stop_reason`）

這是 6 個步驟裡規劃中最大的一步，實際落地內容：

- **整個 `pkg/guardrail` 套件已刪除**（`guardrail.go` + `guardrail_test.go`）：`Output`、`Status`（`COMPLETED`/`NEEDS_USER_INPUT`/`UNABLE_TO_SOLVE`/`RUNNING`）、`ToolCall`、`ModelCaller`、`ParseWithRetry` 全部移除，沒有任何程式碼再依賴它。
- **`pkg/llm/claude.go`**：移除舊版 `Call(ctx, prompt) (string, error)` 方法（連同它的測試），`ClaudeCaller` 現在只剩 `CreateMessage()` 一個對外方法。移除後不再需要 `strings` import。
- **`pkg/workflow/workflow.go` 全面重寫**：
  - 新增 `MessageCreator` 介面（`CreateMessage(ctx, messages, tools) (*anthropic.Message, error)`，取代 `guardrail.ModelCaller`，定義在消費端 `pkg/workflow`，跟 `Tool` 介面同一套設計模式）；`pkg/llm.ClaudeCaller` 透過方法簽章自動滿足，不需要互相 import。
  - 新增 `Status`（`COMPLETED`/`NEEDS_USER_INPUT`/`UNABLE_TO_SOLVE`/**`MAX_STEPS_REACHED`**）與 `Result{Status, Message}`，取代 `guardrail.Output`。差異：`RUNNING` 不再是可能的終態回傳值（它現在是「迴圈繼續跑下一輪」這個自然行為，不需要具名）；新增 `MAX_STEPS_REACHED` 明確表達「跑滿步數上限仍未得到結論」這個終態（舊版是直接回傳最後一次的 `RUNNING Output`，語意含糊）；不再有 `ToolCalls`/`Thought` 獨立欄位——工具呼叫完全在 `Loop.Run` 內部處理完畢，`COMPLETED` 時 `Message` 就是模型的最終文字答案本身。
  - `Loop.Run(ctx, userQuestion string) (*Result, error)`：維護 `[]anthropic.MessageParam` 歷史陣列（第一則是使用者問題），每輪呼叫 `CreateMessage` 後把回應 append 進歷史（`resp.ToParam()`），依 `resp.StopReason` 做外層 `switch`：
    - `end_turn` → `StatusCompleted`，`Message` 取自所有 text block 串接。
    - `tool_use` → 交給 `handleToolUse` 做內層 `switch`（依 `tool_use` block 的 `Name`）：`ask_user`/`give_up` → 立即回傳對應終態；其他已知工具名稱 → 呼叫 `Tool.Execute()`，結果（或錯誤）包成 `tool_result`（`is_error` 視成功/失敗而定）累積成新的一則 `user` 訊息、append 進歷史、`continue` 下一輪；未知工具名稱 → 同樣包成 `is_error=true` 的 `tool_result` 讓模型自己修正（不中止整個 Loop，呼應舊版「不知道的工具名稱不直接 fail」的精神）。
    - `pause_turn` → 原樣送回繼續（因為 `resp.ToParam()` 已經在外層 append 過，這裡不新增任何內容，直接 `continue` 即可天然符合「assistant 內容原樣送回」的要求）。
    - `refusal` → 直接回傳 error（不自動重試，呼應 Stage 2 筆記「errors vs stop_reason 完全不同維度」的結論）。
    - `max_tokens`/`model_context_window_exceeded`/`stop_sequence` → 回傳 error 並註明「`pkg/llm` 尚未實作對應處理」（這些理論上該在 transport 層被攔截自動處理，屬已知、非阻塞的 v1 之後優化項，見 `docs/WILLY_STUDY_ROADMAP.md` Roadmap 開頭的已知缺口）。
    - 其他未知值 → 回傳 error。
  - `CreateMessage` 呼叫失敗（硬性 API 錯誤）**刻意不重試**：舊版 `guardrail.ParseWithRetry` 連「caller 回傳 error」都會重試，但依兩層架構分工，transient 錯誤的 backoff 重試應該在 transport 層（`pkg/llm` 底層 `anthropic.NewClient` 已內建自動重試 2 次）處理，`workflow` 收到 error 代表連 SDK 自己的重試都用盡了，直接往外拋即可。
  - `NewLoop` 現在會**自動**在呼叫端傳入的 `tools` 之外，額外註冊 `AskUserTool`、`GiveUpTool`（不需要呼叫端手動加入）——因為這兩個工具是 `Loop` 自己退場協議的一部分，不是選配的業務工具；若遺漏，`NEEDS_USER_INPUT`/`UNABLE_TO_SOLVE` 這兩個狀態會永遠無法觸發。`ask_user`、`give_up` 視為保留名稱。
  - 移除 `BuildInitialPrompt`、`outputSchemaInstruction`：工具說明與參數格式交給 Claude 原生 `tools` 參數（`Tool.Description()` + `Tool.InputSchema()`），不再需要手刻一大段 prompt 文字教模型輸出特定 JSON。
- **`pkg/workflow/terminal_tools.go`**：更新註解，確認步驟 4 完成後 `AskUserTool`/`GiveUpTool` 的 `Execute()` 保證不會被 `Loop` 呼叫到（`handleToolUse` 在查註冊表之前就先攔截這兩個名稱）。
- **`cmd/main.go`**：改用新版 `Loop.Run(ctx, question)` 簽章（不再需要 `BuildInitialPrompt` 組 prompt），印出 `Result.Status`/`Result.Message`。
- **測試（步驟 5 的份量實質上在這裡一起完成）**：
  - `pkg/workflow/workflow_test.go` 全面重寫：`mockCaller` 改實作 `MessageCreator`（回傳預先設定好的 `*anthropic.Message` 序列）；新增測試輔助函式透過 `json.Unmarshal` 建構測試用 `*anthropic.Message`（**關鍵細節**：`ContentBlockUnion.AsText()`/`AsToolUse()` 實際上是從內部欄位重新 `Unmarshal` JSON 原始字串，不是直接讀 struct 欄位，所以測試訊息必須經過 JSON 序列化/反序列化才能讓這些 accessor 正常運作，不能用 Go struct literal 直接組）。涵蓋：`end_turn` 直接完成、`tool_use` 呼叫一般工具後完成、未知工具名稱不中止、工具執行錯誤後改呼叫 `give_up`、`ask_user` 立即退場、`pause_turn` 原樣送回繼續、`refusal` 報錯、`CreateMessage` 錯誤不重試、跑滿 `MaxSteps` 回傳 `MAX_STEPS_REACHED`、`NewLoop` 自動加入 terminal tools 到註冊表與 `toolParams`。
  - `pkg/llm/claude_test.go`：移除 4 個測試舊版 `Call()` 的案例，保留 `CreateMessage` 與 `NewClaudeCallerFromEnv` 的測試。
- **驗證**：`go build ./...`、`go vet ./...`、`go test ./...`（44 個測試全過）、`gofmt -l .` 全部通過；另外手動跑 `go run ./cmd/main.go "測試"`（無 `ANTHROPIC_API_KEY`）確認錯誤處理鏈路正常——`llm` → `workflow` → `main` 逐層包裝、優雅退出（`exit status 1`，無 panic），跟 Day3 以來驗證過的行為一致。
- **已知限制／留給之後的事項**：
  1. `max_tokens`/`model_context_window_exceeded` 的自動處理（接續生成／壓縮歷史）尚未實作在 `pkg/llm`，目前 `workflow` 層選擇遇到就報錯，不會悄悄把可能截斷的回應當正常結果用。
  2. `refusal` 目前也是直接報錯，沒有「換個問法重試」或「fallback 模型」的邏輯。
  3. System Prompt（Stage 2 筆記核心概念 5 提到的輔助機制，用來微調模型整體傾向）這次沒有加入——`pkg/llm.CreateMessage` 維持步驟 1 定案的簽章（不含 `system` 參數），如果之後需要可以再擴充。
  4. `ANTHROPIC_API_KEY` 仍未取得，這次重構一樣只靠 mock/unit test 驗證可行性，沒有真實端到端驗證。
  5. Stage 3（Structured Output）怎麼跟這次的 terminal tools／最終報告格式整合，依先前決議刻意排除在本輪範圍外，留到下一輪討論。

---

## 已完成（2026-10-11：pkg/llm 換成官方 SDK，最小必要換裝）

背景：使用者學習 Claude 官方 Messages API 規格後（見 `docs/WILLY_STUDY_ROADMAP.md`），決定把 `pkg/llm` 的
raw HTTP 實作換成官方 `github.com/anthropics/anthropic-sdk-go`。討論結論是「最小必要」換裝——只換 transport
層，請求內容維持 Stage 0 等級（單一 user 訊息、純文字 prompt、不帶 tools / output_config），把 Stage 1
（Tool Use）與 Stage 2（stop_reason）牽動的架構重構留到讀完那兩份文件後再一次處理，避免現在先改一半、
之後又因為 tool_use 機制整個打掉重寫。

- `go.mod`：新增 `github.com/anthropics/anthropic-sdk-go v1.80.0` 為直接依賴（`go mod tidy` 後確認，
  不是 indirect）。
- `pkg/llm/claude.go`（改寫）：
  - `ClaudeCaller` 內部改持有 `anthropic.Client`，`NewClaudeCallerFromEnv()` 改用 `anthropic.NewClient(...)`，
    認證資訊（`ANTHROPIC_API_KEY` 等）交給 SDK 自動從環境變數讀取，不用自己組 `x-api-key` header。
  - `Call()` 改用 `client.Messages.New(ctx, anthropic.MessageNewParams{...})`，回應的 `Content`
    （`[]ContentBlockUnion`）用 SDK 的 `block.AsText()` accessor 取文字，不用自己寫 `UnmarshalJSON`。
  - **刪除**（SDK 已涵蓋，不需要自己維護）：手刻的 `messagesRequest` / `messagesReqEntry` /
    `messagesResponse` struct 與其 JSON Marshal/Unmarshal；`pkg/httpclient` 在這裡的用法（SDK 內建
    http client、自動重試、`anthropic-version` header、User-Agent）；`outputJSONSchema()` /
    `output_config`（Structured Outputs）這個完全未經真實 API 驗證的自製 JSON Schema 技巧。
  - 移除 `outputJSONSchema()` 後，`pkg/llm` 也不再需要 import `pkg/guardrail`（純粹因為方法簽章符合
    `guardrail.ModelCaller` 介面就自動滿足，兩個套件完全不耦合）。
  - **刻意不動的部分**（留給 Stage 1 + 2 一起讀完再一次性重構）：`pkg/workflow.Tool` 介面（還沒加
    `InputSchema()`）、`guardrail.Output.Status`（還沒往 `stop_reason` 方向改）、`workflow.Loop` 的
    歷史組裝方式（還是字串拼接，不是 `[]MessageParam` 陣列）。
- `pkg/llm/claude_test.go`（改寫）：改用 `httptest.Server` + `option.WithBaseURL` / `option.WithAPIKey` /
  `option.WithMaxRetries(0)` 指向測試伺服器（而非原本直接組 `*http.Request`），涵蓋：成功呼叫（驗證
  header、`model`、`max_tokens`、`messages` 組裝正確）、多個 text block 依序串接、API 回傳非 2xx（驗證
  SDK 的 `apierror.Error` 訊息內仍帶有 Anthropic 回傳的原始錯誤文字）、回應內容為空、
  `NewClaudeCallerFromEnv` 預設值。
- **驗證**：`go build ./...`、`go vet ./...`、`go test ./...`、`gofmt -l .` 全部通過；手動跑
  `go run ./cmd/main.go "測試"`（仍無 `ANTHROPIC_API_KEY`）確認錯誤處理鏈路正常——順便發現 SDK 在缺少
  認證時的錯誤訊息比原本手刻版本更友善（會列出 SDK 嘗試過的認證來源與修正建議），算是換 SDK 的附帶好處。

---

## 已完成（Day 3）

開始前已與使用者確認的關鍵決策（詳見 chat 記錄，摘要如下）：

- LLM Provider：選用 **Anthropic Claude**。使用者當時尚未訂閱 API，確認「先把程式碼串接完成，等訂閱後再測真實呼叫」也可以接受。
- FinMind 認證：先用**免登入公開端點**（300 requests/hour），token 認證方式留給使用者之後補上，已記錄在 `pkg/tools/tools.go` 的套件說明與下方開放問題。
- `GetDailyKLine` 固定回傳最近 **N=30** 筆。
- Agent Loop 的初始問題輸入方式：採用 **CLI 參數**（`go run ./cmd/main.go "問題"`），理由是比 stdin 更簡單/robust（不用處理互動輸入），比寫死在程式碼裡更有彈性；沒有給參數時退回 `defaultQuestion`。
- 工具執行結果餵回下一輪 prompt 的格式：採用**精簡結構化格式**（每筆一行：日期/股票代號/開/高/低/收/量），而非原始 JSON 或純文字摘要，兼顧「不遺漏資訊」與「精簡」。
- `maxSteps=5` 保險絲觸發時：只記錄警告並跳出迴圈、回傳最後一次的 `Output`（不報錯、不強制改寫 Status），細緻的多狀態退場機制留給 Day4。

> 以下描述已經是**經過 Code Review 追加重構後的最終狀態**（同一天內完成，見下方「Code Review 決策記錄」），不是最初 Day3 落地的樣子。

### `pkg/httpclient`（新增，Code Review 後追加，DESIGN.md 原本沒規劃這個目錄）

- `Client.Do(ctx, Request) (*Response, error)`：只負責「建立請求 → 送出 → 讀取完整 body」這段傳輸層邏輯，讓 `pkg/tools`（GET + query params）與 `pkg/llm`（POST + JSON body + 自訂 headers）共用，不用各寫一份 `http.NewRequestWithContext` / `Do` / `io.ReadAll` 樣板程式碼。
- 刻意**不**處理「status code 是否代表成功」或「body 怎麼 unmarshal」——只要成功送出並收到回應（不論 2xx/4xx/5xx）都回傳 `*Response`，只有連線層失敗（建立請求失敗、網路錯誤、讀 body 失敗）才回傳 error。業務層的成功/失敗判斷（FinMind 用 body 內 `status` 欄位、Anthropic 用 HTTP status + body 內 `error` 欄位）留給呼叫方自己處理。
- `pkg/httpclient/httpclient_test.go`：用 `httptest.Server` 涵蓋 GET+query+headers、POST+body、非 200 狀態仍正常回傳（不報錯）、連線失敗、建立請求失敗（不合法 method）。

### `pkg/tools`

- `FinMindClient`：封裝 FinMind `/data` 端點（`dataset=TaiwanStockPrice`），內部改用 `pkg/httpclient.Client` 處理傳輸層，`GetDailyKLine` 只保留「組參數 → 解析 FinMind 業務回應（`status`/`msg`）→ 取最後 N 筆」的業務邏輯。
  - `NewFinMindClient()` 會讀取環境變數 `FINMIND_API_TOKEN`；若未設定則不帶 token 呼叫（300 req/hr 限制）。**使用者目前尚未申請 token**，之後補上金鑰即可直接生效，不需要改程式碼。
  - `GetDailyKLine(ctx, stockID)`：往前抓一段時間範圍（`N * 3` 個行事曆天，抓 30*3=90 天緩衝週末/假日）後取最後 30 筆，不做複雜分頁。若實際交易日不足 30 筆（例如新上市股票）則回傳實際筆數。
  - `FormatKLinesForPrompt(klines)`（Code Review 前叫 `FormatForPrompt`，改名讓函式名稱直接表達「格式化的對象是 K 線資料」）：把 K 線資料整理成「精簡結構化格式」字串。
  - `GetDailyKLineTool`（Code Review 後新增）：包裝 `FinMindClient`，實作 `pkg/workflow.Tool` 這個通用介面（`Name()` / `Description()` / `Execute(ctx, arguments)`）。刻意**不** import `pkg/workflow`——單純因為方法簽章符合，Go 用結構化型別自動判定滿足該介面，避免兩個套件互相 import。內部用一個未 export 的 `klineFetcher` interface 包住 `FinMindClient`，方便測試時注入 mock。
- `pkg/tools/tools_test.go`：涵蓋 `FinMindClient` 本身（回傳筆數超過/不足 30 筆、空 stockID、非 200 HTTP 狀態、FinMind 回應 `status != 200`、非法 JSON、請求參數含/不含 token）、`FormatKLinesForPrompt` 的空值與內容涵蓋、`GetDailyKLineTool` 的 `Name()`/`Description()`/`Execute()`（成功、缺參數、底層 fetcher 錯誤）。

### `pkg/llm`（新增，DESIGN.md 原本沒規劃這個目錄）

- 因為 `pkg/guardrail.ModelCaller` 只是介面，需要一個地方放具體 Provider 實作，所以新增 `pkg/llm` 承接，讓 `pkg/workflow` 保持「只依賴介面、不綁定 Provider」。
- `ClaudeCaller`：實作 `guardrail.ModelCaller`，改用 `pkg/httpclient.Client` 呼叫 Anthropic Messages API（`POST /v1/messages`），沒有引入官方 SDK（呼應 DESIGN.md「拒絕過度工程化」與只用 Go 原生能力的精神）。
  - `NewClaudeCallerFromEnv()`：從環境變數 `ANTHROPIC_API_KEY` 讀取金鑰。**使用者目前尚未訂閱 Anthropic API / 沒有金鑰**，因此本次只完成程式碼串接與 mock 測試，尚未經過真實 API 呼叫驗證（見下方開放問題）。
  - 模型名稱寫在常數 `defaultClaudeModel`（目前為 `claude-sonnet-4-5-20250929`），**訂閱後請重新確認實際可用的模型名稱**，可能需要調整。
  - **（Code Review 後新增，重要且未經實測）** 請求裡加了 `output_config.format`（Anthropic Structured Outputs，`type: "json_schema"`），透過 `outputJSONSchema()` 動態組出對應 `guardrail.Output` 結構的 JSON Schema，在 API 層面強制模型輸出合法 JSON、並用 `enum` 限制 `status` 只能是 `guardrail.Status` 定義的四個合法值（enum 值直接取自 `guardrail` 套件常數，避免兩邊定義飄移）。**這整段完全沒有打過真實 API 驗證**，已知的不確定性（詳見 `claude.go` 內的完整註解）：
    1. Anthropic 文件說 structured outputs 的 object 目前限制「`additionalProperties` 必須設為 `false`」，但我們的 `toolCalls[].arguments` 是「任意 key 的字串 map」（因為工具是通用 `Tool` 介面，`pkg/llm` 不該寫死某個工具的參數名稱），目前用 `additionalProperties: {"type": "string"}` 表達，**不確定 Anthropic 是否真的支援這種寫法**。
    2. `defaultClaudeModel` 是否真的支援 `output_config` 也還沒確認。
  - `guardrail.ParseWithRetry` 的 Auto-Retry 仍然保留，作為 defense-in-depth（即使 API 層強制了 schema，也不代表 100% 不會出錯）。
- `pkg/llm/claude_test.go`：用 `httptest.Server` 模擬 Anthropic API，涵蓋成功呼叫（驗證 Header/Body 組裝）、`output_config.format` 的結構與 `status` enum 值正確性、API 回錯誤（如認證失敗）、回應內容為空。

### `pkg/workflow`

- `Tool` interface（Code Review 後新增，取代原本定義在這裡的 `KLineFetcher`）：`Name() string` / `Description() string` / `Execute(ctx, arguments map[string]string) (string, error)`。定義在 `pkg/workflow`（消費方）而非某個特定工具的套件，跟 `pkg/guardrail` 定義 `ModelCaller` 是同樣的設計模式——`workflow` 完全不需要知道任何具體工具長什麼樣子。
- `Loop` struct + `NewLoop(caller, tools []Tool, logger)`：內部把 `tools` 整理成「名稱 → Tool」的註冊表（`map[string]Tool`）。`MaxSteps` 固定為 `DESIGN.md` 規定的 5，不對外開放調整（避免保險絲形同虛設）。
- `Loop.Run(ctx, initialPrompt)`：
  - 每輪呼叫 `guardrail.ParseWithRetry(ctx, caller, prompt, maxRetriesPerStep=3)`。
  - `Status != RUNNING`（即 `COMPLETED` / `NEEDS_USER_INPUT` / `UNABLE_TO_SOLVE`）：立刻回傳，結束迴圈。
  - `Status == RUNNING`：透過註冊表查 `call.Name` 找到對應 `Tool` 並呼叫 `Execute(ctx, call.Arguments)`，把結果（或錯誤訊息）**累加**進一個 `history` buffer，下一輪的 prompt = `initialPrompt + history`（確保多輪 RUNNING 時，之前幾輪的工具結果不會被覆蓋掉）。
  - 工具呼叫失敗（未知工具名稱／`Tool.Execute` 回傳錯誤，例如缺參數）：不會直接中止整個 Loop，而是把錯誤訊息帶入下一輪 prompt，讓模型自己看到錯誤並修正（呼應 guardrail 的 Auto-Retry 精神）。
  - 跑滿 `MaxSteps` 仍未退場：記錄一筆 `slog.Warn`，回傳最後一次的 `Output`，**不**強制改寫 Status（Day4 再處理）。
- `BuildInitialPrompt(userQuestion, tools []Tool)`：組合使用者問題 + 工具說明（**動態**依傳入的 `tools` 逐一呼叫 `Description()` 組裝，不寫死任何工具名稱）+ Output Schema 指令。這是目前唯一「教模型怎麼輸出合法 JSON」的地方。
- `pkg/workflow/workflow_test.go`：全部用 mock `ModelCaller` + mock `Tool`（完全不 import `pkg/tools`，驗證 workflow 真的跟具體工具無關），涵蓋：第一輪就 `COMPLETED`、`RUNNING` 一輪後 `COMPLETED`（驗證工具被正確呼叫、參數正確傳遞）、未知工具名稱、工具執行錯誤（皆驗證「不中止、帶錯誤重試」）、跑滿 `MaxSteps` 正常退出（不報錯）、guardrail 全部重試失敗（回傳 error）、`NEEDS_USER_INPUT` 立即退場、`NewLoop` 註冊表建立正確、`BuildInitialPrompt` 動態組裝內容檢查（含無工具時的情況）。

### `pkg/guardrail`（小改）

- `ToolCall` 補上 `Arguments map[string]string`（`json:"arguments,omitempty"`），對應工具需要的參數（例如 `get_daily_kline` 的 `stock_id`）。刻意用簡單的 `map[string]string`，不是幫每個工具寫專屬 struct，因為目前只有一個工具，避免過度設計。
- `guardrail_test.go` 補上 `TestParseWithRetry_ToolCallWithArguments`，驗證 `Arguments` 能正確被解析出來。

### `cmd/main.go`（改寫）

- 改用 CLI 參數接收初始問題（`flag.Args()`，沒給參數時用 `defaultQuestion`）。
- 串起 `llm.NewClaudeCallerFromEnv()` → `tools.NewFinMindClient()` → 包成 `tools.NewGetDailyKLineTool(finMind)` → 組成 `[]workflow.Tool{...}` → `workflow.NewLoop(caller, availableTools, log)` → `workflow.BuildInitialPrompt(question, availableTools)` → `loop.Run(ctx, prompt)`。
- 執行失敗時記錄 `slog.Error` 並 `os.Exit(1)`（不 panic）；成功時用 `fmt` 把最終 `Output` 的 `Status` / `Thought` / `ToolCalls` 印到 console（這是刻意跟 `slog` 分工：`slog` 負責 Execution Tracing 給開發者看，`fmt` 這裡是給執行程式的人看的「最終答案」，兩者職責不同——目前維持現狀，見下方 Code Review 決策記錄 Q5）。

### Code Review 決策記錄（Day3 完成後、commit 前的追加調整）

Day3 主要實作完成後，使用者做了一次 code review，討論出以下 5 點並實際落地（除了 Q5 維持現狀）：

| # | 討論點 | 決策 | 落地方式 |
|---|---|---|---|
| Q1 | `FinMindClient.GetDailyKLine` 把 HTTP 傳輸邏輯跟業務邏輯混在一起，能不能抽出來讓未來其他 HTTP API 也能共用？ | **B：直接做跨套件共用的 HTTP client** | 新增 `pkg/httpclient`，`pkg/tools`、`pkg/llm` 都改用它處理傳輸層 |
| Q2 | `FormatForPrompt` 這個函式名稱看不出來是把「什麼」format 成 prompt | **A：改名 `FormatKLinesForPrompt`** | 已重新命名，呼叫端（`pkg/tools` 內部）同步更新 |
| Q3 | `KLineFetcher` 這種特定工具的 interface 定義在通用的 `workflow.go` 裡，職責混雜 | **B：現在就引入通用 `Tool` 介面 + 註冊表機制** | `pkg/workflow` 新增 `Tool` interface（`Name`/`Description`/`Execute`）+ `map[string]Tool` 註冊表；`pkg/tools` 新增 `GetDailyKLineTool` 實作這個介面；`workflow.go` 完全不再 import `pkg/tools` |
| Q4 | Anthropic 有 `output_config`（structured outputs / json_schema）可以在 API 層面強制輸出格式，要不要用？ | **B：現在就先把程式碼提前寫好（即使無法實測）** | `pkg/llm.ClaudeCaller.Call` 加上 `output_config.format`（`outputJSONSchema()`），`status` enum 取自 `guardrail` 套件常數；**完全未經真實 API 驗證**，已知風險（`additionalProperties` 限制、模型是否支援）詳見上方 `pkg/llm` 說明與 `claude.go` 內的完整註解 |
| Q5 | `cmd/main.go` 最終結果用 `fmt` 印，不是 `slog`，`slog` 的職責到底是什麼？ | **C：維持現狀，不是什麼大問題** | 沒有改動；`slog`（Execution Tracing，給開發者）與 `fmt`（給執行者看的最終答案）的分工維持不變 |

---

## 已完成（Day 2）

- `pkg/guardrail/guardrail.go`：
  - 定義 `Status` 列舉（`COMPLETED` / `NEEDS_USER_INPUT` / `UNABLE_TO_SOLVE` / `RUNNING`），並提供 `(Status).IsValid()`。
  - 定義 Output Schema：`Output{Thought, Status, ToolCalls}`（JSON tag 採 camelCase：`thought` / `status` / `toolCalls`）。
  - `ToolCall` 目前只放 `Name` 欄位，`Arguments` 等留給 Day 3 依實際 FinMind Tool 需求再補（避免過度設計）。
  - `Output.Validate()`：驗證 `Status` 是否為合法列舉值。
  - `ModelCaller` interface：`Call(ctx, prompt) (string, error)`，作為 LLM Provider 的最小抽象，尚未綁定任何具體 SDK，留給 Day 3 workflow 串接時注入實作。
  - `ParseWithRetry(ctx, caller, prompt, maxRetries)`：呼叫模型 → JSON 解析 → `Validate()`；任一步失敗就把錯誤訊息附加進 prompt 重新呼叫，最多重試 `maxRetries` 次（含第一次，`maxRetries<=0` 視為 1）。全部失敗則回傳 error（不自動轉成 `UNABLE_TO_SOLVE`，那是 workflow 層的退場邏輯）。
- `pkg/guardrail/guardrail_test.go`：涵蓋首次成功、非法 JSON 重試後成功、非法 Status 重試後成功、全部重試失敗、caller 回傳 error 時重試、`caller == nil`、`maxRetries<=0` 邊界、`Status.IsValid()`、`Output.Validate()` 等 case，`go test ./...` 全數通過。

### 設計決策記錄：`guardrail` 為何不依賴 `pkg/logger`

- `guardrail.go` 目前用 `fmt.Errorf` 建構/包裝 error 值，**沒有**引入 `pkg/logger`（`log/slog`）。這是刻意的關注點分離，不是疏漏：
  - `fmt.Errorf` 負責「建構錯誤資料」，`slog` 負責「輸出日誌」（Console/File 副作用），兩者職責不同。
  - `guardrail` 定位為**純函式庫**：只回傳 `(*Output, error)`，不做任何 I/O 副作用，方便單元測試、也避免同一錯誤被重複 log。
  - **已知取捨**：`ParseWithRetry` 內部重試時，只有 `lastErr`（最後一次失敗原因）會被保留並透過 `%w` 往外傳；前面幾次重試失敗的細節目前**不會**被記錄下來（無論最終成功或失敗）。這跟 `DESIGN.md` 強調的「Execution Tracing 需完整重播」有一點落差。
  - **已與使用者確認的決議**：暫時維持現狀，不在 `guardrail` 內加 logger 依賴。如果 Day 3 的 `pkg/workflow` 需要逐次追蹤每次重試，**由 workflow 層自己處理**（例如：workflow 的 for 迴圈裡每次呼叫 `guardrail.ParseWithRetry(ctx, caller, prompt, 1)`（單次嘗試），在 loop 外層自己用 `slog` 記錄每個 step 的結果），而不是修改 `guardrail` 本身。下一個 agent 若要動這個設計，請先跟使用者確認。

---

## 已完成（Day 1）

- `pkg/logger/logger.go`：使用 Go 原生 `log/slog` 實作 Execution Logger。
  - `logger.New(Options{Dir, Level})` 回傳 `*slog.Logger` + `closeFn`。
  - 透過 `io.MultiWriter` 同時輸出至 **Console (stdout)** 與 **`logs/agent-<timestamp>.log`** 檔案。
  - 已驗證可正常運作（`go run ./cmd/main.go` 會印出啟動訊息並寫入 log 檔）。
- `cmd/main.go`：目前僅做 Logger 初始化與一次性啟動訊息輸出，尚無 Agent Loop 邏輯。
- `.gitignore`：已排除 `/logs/`、`/bin/`、`willionaire` 執行檔。
- 其餘套件（`pkg/workflow`、`pkg/tools`）**僅有骨架註解 + TODO**，尚無實作（`pkg/guardrail` 已於 Day 2 完成，見上）：
  - `pkg/workflow/workflow.go` → `// TODO(Day3): 定義 Loop 結構與 Run 方法，串接 guardrail / tools / logger。`
  - `pkg/tools/tools.go` → `// TODO(Day3): 定義 FinMind Client 與 GetDailyKLine 方法。`

---

## 待辦（依 DESIGN.md Roadmap）

### Day 2 — Output Schema + Auto-Retry Parser（`pkg/guardrail`）✅ 已完成
- [x] 定義 `Status` 列舉：`COMPLETED` / `NEEDS_USER_INPUT` / `UNABLE_TO_SOLVE` / `RUNNING`
- [x] 定義 Output Schema struct：至少包含 `Thought`（string）、`Status`、`ToolCalls`（清單）
- [x] 實作 `ParseWithRetry`：JSON 解析失敗時，自動帶錯誤訊息重新請求模型修正輸出

### Day 3 — FinMind Tool + Naive Agent Loop（`pkg/tools` + `pkg/workflow`）✅ 已完成
- [x] `pkg/tools`：封裝 FinMind API，實作個股日 K 線資料查詢（`GetDailyKLine`）
  - 簡化資料筆數限制（固定回傳最近 30 筆），不做複雜分頁
- [x] `pkg/workflow`：實作 Naive Agent Loop
  - Go 原生 `for` 迴圈
  - `maxSteps = 5` 硬性保險絲
  - 每輪：呼叫模型 → Guardrail 驗證 → 依 `Status` 決定續跑 / 退場
  - 串接 `pkg/tools`、`pkg/guardrail`、`pkg/logger`
- [x]（額外）新增 `pkg/llm`：`ClaudeCaller` 實作 `guardrail.ModelCaller`（尚無法真實驗證，見開放問題）
- [x]（額外）`guardrail.ToolCall` 補上 `Arguments` 欄位
- [x]（額外）`cmd/main.go` 改用 CLI 參數接收初始問題

### Day 4 — 多狀態退場機制 + 單元測試 ✅ 已完成（透過 2026-10-26 Stage 1+2 重構一併達成，架構跟原規劃不同）
- [x] 實作 `UNABLE_TO_SOLVE` / `NEEDS_USER_INPUT` 的退場邏輯——最終沒有照原規劃在舊版 `guardrail.Status` 架構上補邏輯，而是隨 Stage 1+2 重構整套換掉：改用 `ask_user`/`give_up` terminal tools + `Loop.handleToolUse` 依工具名稱分派（見「已完成（2026-10-26）」步驟 4 完成記錄）。另外新增規劃外的 `StatusMaxStepsReached`，明確表達「跑滿步數上限仍未得到結論」這個退場狀態（舊版是直接回傳最後一次的 `RUNNING Output`）。
- [x] 補上單元測試——`pkg/guardrail`（已刪除）、`pkg/tools`、`pkg/llm`、`pkg/workflow` 皆有完整測試，`go test ./...` 44 個測試全過。

---

## 尚待確認 / 開放問題

- **Claude API 尚未真正驗證**：使用者截至 2026-10-11 尚未訂閱 Anthropic API / 沒有 `ANTHROPIC_API_KEY`。`pkg/llm.ClaudeCaller` 已改用官方 SDK 並用 `httptest` 做過 mock 測試（見上方「已完成（2026-10-11）」），但**沒有跑過一次真實的 API 呼叫**。等使用者拿到 Key 之後：
  1. 設定環境變數 `ANTHROPIC_API_KEY`（SDK 會自動讀取，不需要改程式碼）。
  2. 確認 `pkg/llm/claude.go` 裡 `defaultClaudeModel`（目前為 `anthropic.ModelClaudeSonnet4_5_20250929`）在訂閱方案下是否真實可用，不對的話要修正。
  3. 重跑一次 `go run ./cmd/main.go "分析 2330 最近走勢"`，確認能真正拿到模型回應、Guardrail 解析成功、必要時能正確呼叫 FinMind 工具。
  4. ~~確認 `output_config.format`...~~ 已於 2026-10-11 移除（見上方「已完成（2026-10-11）」），不再適用。2026-10-26 Stage 1+2 重構已改用原生 `tool_use`，這條待辦不再適用。
- **FinMind token 尚未申請**：目前 `pkg/tools.NewFinMindClient()` 是以不帶 token 的公開端點運作（300 requests/hour）。已預留環境變數 `FINMIND_API_TOKEN`，使用者申請到 token 後只要設定環境變數即可生效（600 requests/hour），不需要改程式碼。
- ~~`pkg/workflow.Loop.Run` 目前的多輪 prompt 組裝方式是字串拼接~~ → 2026-10-26 Stage 1+2 重構已改成 `[]anthropic.MessageParam` 陣列，模型每一輪的完整回應（含文字與 tool_use）都會透過 `resp.ToParam()` 存進歷史，不再只存工具執行結果，這條待辦已解決。
- `max_tokens`/`model_context_window_exceeded` 的自動處理（接續生成／壓縮歷史）、`refusal` 的重試或 fallback 模型邏輯、System Prompt 等，詳見上方步驟 4 完成記錄的「已知限制／留給之後的事項」。

---

## 給下一個 Agent 的建議切入點

> **2026-10-26 更新**：Stage 1+2 架構重構（6 個步驟）已**全部完成**，詳見上方「已確認（2026-10-26：Stage 1+2 架構重構拍板，準備開始落地）」與各步驟完成記錄。`pkg/guardrail` 已刪除，`workflow.Loop` 已全面改用 Claude 原生 `tool_use` + `stop_reason`。下面是重構完成後、接下來可以接續的方向。

1. 先讀 `DESIGN.md` 掌握整體架構與原則（Naive-First、Guardrail 優先、Execution Tracing）——注意「Guardrail 優先」這個原則現在的落地方式已經不是 `pkg/guardrail` 這個套件，而是 Claude 原生 `tool_use`/`stop_reason` 機制 + terminal tools，概念上仍然成立（強制結構化輸出、明確的退場協議），只是實作手段換了，閱讀 `DESIGN.md` 時留意這個落差。
2. **Claude API Key 仍未取得**：`ANTHROPIC_API_KEY` 截至 2026-10-26 仍未設定，所有重構都只靠 mock/unit test 驗證可行性。等使用者之後拿到 Key：
   - 設定環境變數 `ANTHROPIC_API_KEY`。
   - 確認 `pkg/llm/claude.go` 裡 `defaultClaudeModel`（目前為 `anthropic.ModelClaudeSonnet5`）在訂閱方案下是否真實可用。
   - 手動跑 `go run ./cmd/main.go "分析 2330 最近走勢"`，驗證真實端到端行為：模型是否真的會呼叫 `get_daily_kline`、`ask_user`、`give_up`；觀察 `Description()` 的觸發條件文字在真實模型面前的效果好不好（Stage 2 筆記核心概念 5 提到的「需要實際測試觀察行為後反覆調整」）。
3. **Stage 1+2 重構的已知限制**（詳見上方步驟 4 完成記錄）可以挑選接續：
   - `max_tokens`/`model_context_window_exceeded` 的自動處理（接續生成／壓縮歷史）尚未實作在 `pkg/llm`，對應 Stage 2 筆記「Ensuring complete responses」那節與 Roadmap 開頭列的已知缺口；也對應 `docs/WILLY_STUDY_ROADMAP.md` 的 Stage 4（`TASK_BUDGET.md`）。
   - `refusal` 目前直接報錯，沒有「換個問法重試」或「fallback 模型」邏輯。
   - ~~System Prompt 目前完全沒用到~~ → 2026-12-14 已實作（`cmd/prompts/system.md` + `Loop.SystemPrompt`，見上方「已完成（2026-12-14）」）；後續依真實測試行為微調內容即可。
4. **Stage 3（Structured Output）跟這次重構的整合**：依先前決議，本輪刻意排除，`docs/WILLY_STUDY_ROADMAP.md` 的 Stage 3 筆記（待補）與這次的 terminal tools／最終報告格式怎麼整合，留到下一輪討論；可以考慮的方向例如：`COMPLETED` 時是否要用 `output_config`/strict tool use 強制最終報告的格式（目前 `Result.Message` 只是自由文字）。
5. Execution Tracing：`workflow` 層用 `pkg/logger`（`slog`）記錄每個 step 的結果（模型回應的 `stopReason`、工具執行成功/失敗、退場狀態），細節見 `pkg/workflow/workflow.go` 的 `Run`/`handleToolUse`。
6. 實作完一小段就跑 `go build ./...`、`go vet ./...`、`go test ./...`（必要時 `gofmt -l .`）確認可編譯且測試通過，並更新本檔案的「已完成」與「待辦」區塊。
