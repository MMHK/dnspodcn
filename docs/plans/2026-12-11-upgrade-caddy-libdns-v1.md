# 升級 Caddy DNSPod 插件以適配 Caddy v2.11 / libdns v1

> **⚠️ AI 生成聲明**：本文件由 AI 輔助生成，僅供參考。所有內容必須經過人類 Review 確認後才能實施。

- 日期：2026-12-11
- 涉及倉庫：
  - `F:\TestProject\golang\dnspodcn`（Go SDK，內含 libdns Provider）
  - `F:\TestProject\golang\caddy-dnspodcn`（Caddy DNS provider module）
- 目標：讓 `caddy-dnspodcn` 可用 `xcaddy` 編譯進 Caddy v2.11.x，並在 ACME DNS-01 / 記錄管理中正常運作。

---

## 1. 背景

Caddy 從 v2.10 開始改用 **libdns v1**。libdns v1 是破壞性變更：

- `libdns.Record` 由 struct 變成 interface。
- 新增 `libdns.RR`（通用資源記錄）與 `libdns.Address`、`TXT`、`CNAME`、`MX`、`NS`、`SRV`、`CAA`、`ServiceBinding` 等具體型別。
- 舊的 `Record.ID`、`Record.Name`、`Record.Type`、`Record.Value`、`Record.TTL` 欄位不再存在；需要透過 `rec.RR()` 取得 `libdns.RR`。
- 套件要求實作端「盡量回傳具體 RR 型別」，而非只回傳 `libdns.RR`。

目前狀況：

| 項目 | 目前版本 | 問題 |
|------|----------|------|
| `caddy-dnspodcn` | Caddy `v2.8.4`、libdns `v0.2.2` | 不能搭配 Caddy v2.10+ / v2.11.x |
| `dnspodcn` | libdns `v0.0.0-202005...`（pre-1.0） | `Provider` 使用舊 `libdns.Record` struct |
| 本機 Go | `go1.26.4 windows/amd64` | 可用於 Caddy v2.11.9 |
| 基準驗證 | 兩邊 `go build ./...`、`go test ./...` 目前都通過 | 但只對舊依賴成立 |

> 注意：`caddy-dnspodcn/vendor/` 目前是本機舊依賴，且已被 `.gitignore` 忽略。升級時若保留，Go 會優先使用 vendor，導致版本沒有真正更新；驗證前必須移除或重新產生。

---

## 2. 版本決策（建議）

| 元件 | 建議版本 | 理由 |
|------|----------|------|
| Caddy | `v2.11.9`（2026-11-05 最新穩定版） | 目前最新穩定版；`go.mod` 要求 Go `1.26.0` |
| libdns | `v1.1.1` | Caddy v2.11.9 間接使用的 certmagic v0.25.6 即依賴此版本；不用 `v1.2.0-alpha.1` |
| Go（plugin） | `1.26.0`，toolchain `go1.26.4` | Caddy v2.11.9 要求 |
| Go（dnspodcn） | `1.21` 以上（建議 `1.21`） | libdns v1.1.1 最低 Go 1.18；SDK 不需要跟 Caddy 綁到 1.26 |
| 測試依賴 | `testify` 維持現有 | 不新增依賴 |

`dnspodcn` 是獨立 SDK，不應 import Caddy；Caddy module 只存在於 `caddy-dnspodcn`。這是本次升級的重要邊界。

---

## 3. 範圍

### 本次要做

1. `dnspodcn` 的 libdns Provider 升級到 libdns v1.1.1。
2. `caddy-dnspodcn` 升級 Caddy / libdns / `dnspodcn` 依賴。
3. 修正 libdns v1 造成的編譯錯誤與執行語意問題。
4. 補齊單元測試、`go vet`、`gofmt`、`go build` 驗證。
5. 更新 README 的版本需求與建置方式。

### 本次不做

- 不新增 DNSPod API（domain、batch、snapshot 等）。
- 不重寫 SDK 架構、不新增套件層、不改變 flat package 結構。
- 不引入 retry/backoff 框架（libdns 建議但非本次必要）。
- 不做 live API 測試，不提交任何憑證。
- 不主動變更 module ID `dns.providers.dnspodcn` 或 Caddyfile 語法。
- 不把 `dnspodcn` 綁定 Caddy 依賴。

---

## 4. 核心設計

### 4.1 不引入自訂 Record wrapper，改用 libdns v1 標準型別

libdns v1 拿掉了 `Record.ID`。有兩種做法：

- **方案 A（建議）**：Provider 對外只回傳標準 `libdns.Record`，不暴露 DNSPod `RecordId`；所有需要 ID 的操作（Update/Delete）在 Provider 內部重新查詢取得。
- 方案 B：自訂 wrapper 攜帶 ID。會讓回傳型別偏離 libdns 建議，且 Caddy 之外的呼叫端較難 type-switch。

選 A 的原因：

- 符合 libdns v1 官方語意与 Caddy 預期。
- 目前 `SetRecords` / `DeleteRecords` 本來就會查詢記錄，沒有增加額外查詢量。
- plugin 不再需要直接操作 `Client` 或 `RecordId`，耦合更低。

### 4.2 記錄轉換

在 `dnspodcn/record.go` 新增/調整：

```go
// RecordListItem -> libdns.Record
func (item RecordListItem) libdnsRecord() libdns.Record {
    rr := libdns.RR{
        Name: normalizeName(item.Name),
        Type: strings.ToUpper(item.Type),
        TTL:  time.Duration(item.TTL) * time.Second,
        Data: item.Value,
    }
    // DNSPod 把 MX/HTTPS/SVCB 的優先級放在獨立 MX 欄位
    switch rr.Type {
    case "MX", "HTTPS", "SVCB":
        rr.Data = fmt.Sprintf("%d %s", item.MX, item.Value)
    }
    parsed, err := rr.Parse()
    if err != nil {
        return rr // 不認識的型別退回通用 RR
    }
    return parsed
}
```

反向轉換（`libdns.Record` -> `CreateRecordRequest`/`UpdateRecordRequest`）集中成 helper：

```go
func recordToRequest(rr libdns.RR) (value string, mx int) {
    switch rr.Type {
    case "MX":
        if parsed, err := rr.Parse(); err == nil {
            if mxRec, ok := parsed.(libdns.MX); ok {
                return mxRec.Target, int(mxRec.Preference)
            }
        }
    case "HTTPS", "SVCB":
        // rr.Data 形如 "1 . alpn=h2"，第一個欄位是 priority
        if fields := strings.SplitN(rr.Data, " ", 2); len(fields) == 2 {
            if p, err := strconv.Atoi(fields[0]); err == nil {
                return fields[1], p
            }
        }
    }
    return rr.Data, 0
}
```

重點：

- `TXT` 使用 `rr.Data`（libdns v1 的文字未加引號）。
- `MX` 的 target 與 preference 要拆開，否則 DNSPod API 會缺 `MX` 欄位。
- `HTTPS` / `SVCB` 同理，priority 放 `MX`，其餘放 `Value`。
- 無法解析的型別保留 `libdns.RR`，不要在 Provider 內 panic。

### 4.3 名稱正規化

libdns v1 的記錄名稱是 **相對於 zone** 的名稱，root 用 `"@"`。

`utils.go` 調整：

```go
func normalizeName(name string) string {
    name = formatDomain(name) // 去尾點
    if name == "" {
        return "@"
    }
    return name
}

func normalizeSubdomain(domain, name string) string {
    name = formatSubdomain(domain, name)
    if name == "" {
        return "@"
    }
    return name
}
```

- `formatDomain` 需加空字串保護，避免 `domain[len(domain)-1]` panic。
- 輸入若已是相對名稱（`www`），不可再誤刪。
- root 的 `""` 與 `example.com` 都應轉成 `"@"`。

### 4.4 Provider 方法語意（libdns v1）

#### GetRecords

- 使用 `DescribeRecordList`，**補上分頁**：`Limit=3000`，依 `RecordCountInfo.TotalCount` 迴圈 `Offset`。
- 每筆轉成 `libdns.Record`（盡量具體型別）。
- 不再回傳 `ID` 欄位。

#### AppendRecords

- 對每筆 `rec` 取 `rr := rec.RR()`。
- 用 `normalizeSubdomain(zone, rr.Name)`、`rr.Type`、轉換後的 value/MX 建立記錄。
- `TTL` 用 `formatTTL(rr.TTL)`。
- 回傳已建立的記錄（以輸入 `rr` 為基礎；若 API 有回傳 `RecordId`，只供內部用，不暴露）。
- 保留「不修改既有記錄」語意。

#### SetRecords

libdns v1 要求：對每個 `(name, type)`，輸出 zone 中該 RRset 只能有輸入指定的記錄。目前程式只更新一筆，重複記錄會殘留，需要改成 RRset 替換：

1. 將輸入按 `(normalizeName, Type)` 分組。
2. 每組查詢現有記錄（含 `RecordId`）。
3. 對每個輸入記錄：
   - 優先找現有「value 相同」的記錄，必要時更新 TTL；
   - 否則找一筆尚未使用的現有記錄，更新其 value/TTL；
   - 都沒有就新建。
4. 該組處理完後，刪除所有未被使用的現有記錄（維持 RRset 一致）。
5. 回傳實際設定後的記錄。

此流程不是 atomic；若中途失敗，zone 可能部分變更。需在程式註解與 README 說明。

#### DeleteRecords

libdns v1 要求「精確匹配才刪除」，且允許 `Type`、`TTL`、`Value` 留空作為 wildcard：

- 以 `rr.Name`、`rr.Type` 查詢候選記錄。
- 比對：
  - Name：非空才比對（正規化後）。
  - Type：非空才比對（轉大寫）。
  - Value：非空才比對（MX/HTTPS 需組成含 priority 的完整 Data 再比）。
  - TTL：非 0 才比對（秒）。
- 刪除所有符合項，回傳真正刪除的記錄；不要因「找到多筆」而報錯。
- 這正好支撐 plugin 的「清除所有同名 `_acme-challenge` TXT」需求：傳入只有 Name/Type 的 `libdns.RR` 即可。

移除舊的 `findRecordID`（它只允許一筆，與 libdns v1 衝突）。

### 4.5 修正 int 欄位編碼 bug（需用戶確認）

目前 `Client.newRequest` -> `toValues` 會把 request JSON unmarshal 成 `map[string]string`，任何非零 int 欄位（`TTL`、`RecordId`、`MX`）都會先失敗：

```text
json: cannot unmarshal number into Go value of type string
```

這會讓 `AppendRecords` 在 TTL 非 0、`SetRecords`/`DeleteRecords` 在需要 RecordId 時直接失效。建議最小修正：

```go
// client.go
payloadBytes, err := json.Marshal(req)
```

理由：

- 所有 request 欄位都有 `omitempty`，`BasicRequest` 欄位是 `json:"-"`，直接 marshal 不會多送欄位。
- API 本來就要求 int 以 JSON number 傳送，這才是正確 wire 格式。
- 不需要保留 `toValues` 的 `map[string]string` 中介。

**風險**：AGENTS.md 第 9 條要求「不要默默改變 wire behavior」。目前 int 欄位實際上是「送不出去」，修正後會開始送出 number。這是必要修復，但必須經用戶明確同意。若不同意，本次升級無法保證 TTL/RecordId/MX 正常，只能標記為已知限制。

---

## 5. `caddy-dnspodcn` 模組調整

### 5.1 重構 Module 設定

目前 `Module` 直接嵌入 `*dnspodcn.Provider`，JSON 設定時 `Client` 為 nil，`Provision` 會 panic；Caddyfile 才在 `UnmarshalCaddyfile` 初始化 Client。建議改成顯式欄位：

```go
type Module struct {
    SecretID  string `json:"secret_id,omitempty"`
    SecretKey string `json:"secret_key,omitempty"`

    provider *dnspodcn.Provider
}
```

- `CaddyModule().New` 回傳 `new(Module)`。
- `Provision`：
  - 用 `caddy.NewReplacer()` 展開 `{env.*}`。
  - 驗證 SecretID/SecretKey 非空。
  - 建立 `dnspodcn.NewClient(...)` 並放入 `provider`。
- `UnmarshalCaddyfile` 只設定 `SecretID` / `SecretKey`，不再直接碰 `Client`。
- Caddyfile 語法維持不變：

```caddyfile
dns dnspodcn {
    secret_id {env.DNSPOD_SECRET_ID}
    secret_key {env.DNSPOD_SECRET_KEY}
}
```

- JSON 設定終於能正常運作：

```json
{
  "provider": {
    "name": "dnspodcn",
    "secret_id": "xxx",
    "secret_key": "yyy"
  }
}
```

### 5.2 轉接 libdns 介面

不再靠嵌入自動取得方法，改為顯式委派：

```go
func (m *Module) GetRecords(ctx context.Context, zone string) ([]libdns.Record, error) {
    return m.provider.GetRecords(ctx, zone)
}

func (m *Module) SetRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
    return m.provider.SetRecords(ctx, zone, recs)
}
```

`AppendRecords` / `DeleteRecords` 保留 ACME 清理邏輯，但改用 `rec.RR()`：

```go
rr := rec.RR()
if strings.HasPrefix(rr.Name, "_acme-challenge") { ... }
```

`deleteAllRecords` 不再直接操作 `Client` / `RecordId`，改成利用 Provider 的 wildcard DeleteRecords：

```go
func (m *Module) deleteAllRecords(ctx context.Context, zone string, rec libdns.Record) error {
    rr := rec.RR()
    _, err := m.provider.DeleteRecords(ctx, zone, []libdns.Record{
        libdns.RR{Name: rr.Name, Type: rr.Type},
    })
    return err
}
```

同時補上 interface guards：

```go
var (
    _ caddyfile.Unmarshaler = (*Module)(nil)
    _ caddy.Provisioner     = (*Module)(nil)
    _ libdns.RecordGetter   = (*Module)(nil)
    _ libdns.RecordAppender = (*Module)(nil)
    _ libdns.RecordSetter   = (*Module)(nil)
    _ libdns.RecordDeleter  = (*Module)(nil)
)
```

### 5.3 go.mod

```text
module github.com/mmhk/caddy-dnspodcn

go 1.26.0
toolchain go1.26.4

require (
    github.com/caddyserver/caddy/v2 v2.11.9
    github.com/libdns/libdns v1.1.1
    github.com/mmhk/dnspodcn <新版本>
)
```

開發期間可暫時使用：

```text
replace github.com/mmhk/dnspodcn => ../dnspodcn
```

但合併/發佈前必須移除 replace，改成已發佈的 `dnspodcn` tag。`vendor/` 不提交，驗證前先刪除本機舊 vendor 或重新 `go mod vendor`。

---

## 6. 任務清單

| # | 任務 | 倉庫 / 檔案 | 狀態 |
|---|------|-------------|------|
| 0 | 基準驗證（舊版 build/test 通過） | 兩邊 | ✅ |
| 1 | 確認版本與 int 編碼修正範圍 | 本文件 | ✅ |
| 2 | `dnspodcn` go.mod 升 libdns v1.1.1、Go directive | `dnspodcn/go.mod` | ✅ |
| 3 | 修正 `newRequest` int 編碼（需確認） | `dnspodcn/client.go` | ✅ |
| 4 | 新增 RR 轉換、名稱正規化 helper | `dnspodcn/record.go`、`utils.go` | ✅ |
| 5 | 改寫 Get/Append/Set/Delete 為 libdns v1 語意 | `dnspodcn/provider.go` | ✅ |
| 6 | 補/改 `dnspodcn` 單元測試 | `dnspodcn/*_test.go` | ✅ |
| 7 | `dnspodcn` 驗證：test / vet / gofmt | `dnspodcn` | ✅ |
| 8 | `caddy-dnspodcn` go.mod 升 Caddy v2.11.9、libdns v1.1.1 | `caddy-dnspodcn/go.mod` | 🔄 |
| 9 | 重構 Module 設定與 libdns 轉接 | `caddy-dnspodcn/module.go` | 🔄 |
| 10 | 更新 module 測試 | `caddy-dnspodcn/module_test.go` | 🔄 |
| 11 | 更新 README（版本、建置、JSON 範例） | `caddy-dnspodcn/README.md` | 🔄 |
| 12 | 移除舊 vendor、`go mod tidy`、build/test/vet/gofmt | `caddy-dnspodcn` | 🔄 |
| 13 | `xcaddy build v2.11.9 --with ...` 驗證 | 臨時目錄 | ⬜ |
| 14 | 發佈順序：先 tag `dnspodcn`，再更新 plugin 依賴 | GitHub / git tag | ⬜ |

---

## 6.1 Review 記錄（Phase 1）

第一輪 review 發現並修正：

- DNSPod API 3.0 `{"Response": ...}` envelope 未拆包；已於 `Client.Do` 拆包並支援舊格式。
- `DescribeRecordList` 空列表被視為錯誤；已設定 `ErrorOnEmpty=no`，並將 `ResourceNotFound.NoDataOfRecord` 視為空成功。
- HTTPS/SVCB `Data` 字串比較受 map 順序影響；已改為結構化比較。
- 無參數 HTTPS 尾隨空白、`SetRecords` 誤刪非預設線路、空 Name 可能誤刪 apex；均已修正。

第二輪 review 確認無 blocker，並再修正：

- `formatSubdomain` label boundary（`myexample.com` 不再被誤切成 `my`）。
- SVCB 在非底線名稱下的比較改為直接解析 `Data` 的 priority/target/params。
- TXT 值不再被誤 trim。
- `AppendRecords` / `SetRecords` 回傳名稱統一為 zone-relative。
- 補上 `SetRecords` create path、`DeleteRecords` 冪等性、`Response: null` 等測試。

最終驗證：`go test -count=1 ./...`、`go vet ./...`、`gofmt -d -s .`、`go build ./...` 全部通過。

---

## 7. 測試計畫

### `dnspodcn`

新增/更新（控制在 3–5 個案例，table-driven）：

1. `RecordListItem` -> `libdns.Record`：
   - A / AAAA 回傳 `libdns.Address`
   - MX 回傳 `libdns.MX` 且 preference 正確
   - TXT 回傳 `libdns.TXT`
   - HTTPS/SVCB 回傳 `libdns.ServiceBinding`（或 fallback `libdns.RR`）
2. `recordToRequest`：
   - MX 正確拆出 `MX` 與 `Value`
   - HTTPS 正確拆出 priority 與其餘 value
   - 一般 A/CNAME 不改動
3. `DeleteRecords` 匹配規則（純 helper）：
   - Name/Type/Value/TTL wildcard 行為
   - 多筆同名同型不再報錯
4. `newRequest` payload：
   - `TTL=600`、`RecordId=123` 時 body 含 JSON number，且不報錯
5. 名稱正規化：
   - `""`、`"@"`、`"example.com."`、`"www.example.com."` 的結果

### `caddy-dnspodcn`

1. Caddyfile 三種寫法（位置參數、block、混合）仍可解析。
2. 缺少 SecretID/SecretKey 時 `Provision` 回錯誤。
3. `{env.*}` placeholder 正確展開。
4. `CaddyModule().ID == "dns.providers.dnspodcn"`，`New()` 回傳 `*Module`。
5. 編譯期 interface guards 通過。

### 整合驗證（不呼叫 DNSPod API）

```shell
# dnspodcn
go test ./...
go vet ./...
gofmt -d -s .

# caddy-dnspodcn
go mod tidy
go test ./...
go vet ./...
gofmt -d -s .
go build ./...

# 用本機 module 編 Caddy
xcaddy build v2.11.9 --with github.com/mmhk/caddy-dnspodcn=../caddy-dnspodcn
```

若 `xcaddy` 不可用，至少以 `go build` + `go list -m all` 確認：

- `github.com/caddyserver/caddy/v2 v2.11.9`
- `github.com/libdns/libdns v1.1.1`
- `github.com/mmhk/dnspodcn` 為升級後版本

---

## 8. 風險與對策

| 風險 | 影響 | 對策 |
|------|------|------|
| libdns v1 `Record` 變 interface | 全面編譯錯誤 | 以 `rec.RR()` 統一取值；集中轉換 helper |
| DNSPod `RecordId` 不再能放在 Record | Set/Delete 需要重新查詢 | Provider 內部查詢； plugin 不再直接操作 Client |
| MX/HTTPS/SVCB 的 priority 在獨立 `MX` 欄位 | 記錄內容錯誤 | 轉換時拆/合併；補單元測試 |
| SetRecords 非 atomic | 中途失敗可能部分變更 | 文件註明；錯誤時回傳已處理結果 |
| int 欄位 wire 行為改變 | 需用戶確認 | 明確標示為 bug fix；取得同意後才改 |
| Caddy v2.11.9 要求 Go 1.26 | CI / 建置環境需升級 | 更新 `.travis.yml` / 文件；本機已是 1.26.4 |
| 舊 `vendor/` 被優先使用 | 看似升級但仍編舊版 | 驗證前移除或重新 vendor；不提交 vendor |
| `go.mod` 的 `replace` 忘記移除 | 發佈後建置失敗 | 發佈前檢查 `go.mod` |
| DNSPod API 無 batch / rate limit | 大量記錄操作較慢 | 本次先保證正確性；retry 列後續 |

---

## 9. 驗收標準

1. `dnspodcn`：
   - `go test ./...` 全綠。
   - `go vet ./...` 無輸出。
   - `gofmt -d -s .` 無輸出。
   - 不再使用 libdns pre-1.0 API。
2. `caddy-dnspodcn`：
   - `go test ./...` 全綠。
   - `go vet ./...`、`gofmt -d -s .` 無輸出。
   - `go build ./...` 成功。
   - `xcaddy build v2.11.9 --with github.com/mmhk/caddy-dnspodcn=../caddy-dnspodcn` 成功。
3. 行為：
   - Caddyfile 與 JSON 設定都能建立 Provider。
   - ACME `_acme-challenge` TXT 可新增、精確刪除、清理同名殘留。
   - MX/HTTPS/SVCB 轉換有單元測試覆蓋。
   - 無任何 live API 呼叫或憑證提交。

---

## 10. 已確認決策（2026-12-11）

1. **目標版本**：Caddy `v2.11.9` + libdns `v1.1.1`。
2. **int 編碼修正**：同意修正 `client.go` 的 `newRequest`，讓 `TTL`/`RecordId`/`MX` 以 JSON number 正常送出。
3. **實作範圍**：`dnspodcn` + `caddy-dnspodcn` 一起改。
4. **發佈方式**：`dnspodcn` 升級完成後開 `v1.2.0` tag（倉庫已有 `v1.1` 指向舊版；`v0.1.0` 會低於現有版本，`@latest` 仍會選到舊版），plugin 依賴正式版本；開發期可暫用 `replace`。最終 plugin 版本另訂。
