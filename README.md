# DNSPod.cn Go SDK

[![Build Status](https://img.shields.io/travis/com/mmhk/dnspodcn?style=for-the-badge)](https://travis-ci.com/mmhk/dnspodcn)
[![Go.Dev reference](https://img.shields.io/badge/go.dev-reference-blue?logo=go&logoColor=white&style=for-the-badge)](https://pkg.go.dev/github.com/mmhk/dnspodcn)
[![Go Report Card](https://goreportcard.com/badge/github.com/mmhk/dnspodcn?style=for-the-badge)](https://goreportcard.com/report/github.com/mmhk/dnspodcn)
[![Release](https://img.shields.io/github/release/mmhk/dnspodcn.svg?style=for-the-badge)](https://github.com/mmhk/dnspodcn/releases)

`dnspodcn` 是 [DNSPod](https://cloud.tencent.com/document/api/1427/56194) API 3.0 的 Go SDK。其中 `Provider` 实现了 [libdns](https://github.com/libdns/libdns/) **v1** 接口。

## 版本需求（v1.2.0+）

- Go `1.21+`
- libdns `v1.1.1`

> `v1.2.0` 起 `Provider` 已改為 libdns v1 介面。仍使用 libdns v0 `Record` struct API 的舊程式需要調整，或改用下方的 `v1.1.0` legacy 版本。

> 作為 Caddy plugin 使用時，Go 版本需求由 Caddy 決定，而不是 SDK 的 `go 1.21`。例如 Caddy `v2.11.5+` 需要 Go `1.26.0+`。

## Caddy 支援範圍（v1.2.0+）

`Provider` 使用 libdns `v1.1.1`，可作為 `caddy-dnspodcn` 的底層。以下是 2026-12-11 以 `scripts/check-caddy-compat.ps1` 實測的**編譯／依賴相容矩陣**：

| Caddy 版本 | Caddy Go 需求 | Caddy 內建 libdns | 結果 | 說明 |
|---|---|---|---|---|
| `v2.11.5`–`v2.11.9` | `1.26.0+` | `v1.1.1` | ✅ 建議 | 目前目標版本 |
| `v2.11.0`–`v2.11.4` | `1.25.x` | `v1.1.1` | ✅ | 可用 |
| `v2.10.2` | `1.25` | `v1.1.0` | ✅ | 建議最低支援 |
| `v2.10.1` | `1.25` | `v1.1.0` | ❌ | Docker runtime 在 provisioning 階段 panic（Caddy 自身 cleanup 問題） |
| `v2.10.0` | `1.24` | `v1.0.0-beta.1` | ⚠️ | 可被 MVS 升級至 v1.1.1 後編譯，但不建議依賴 beta |
| `v2.9.x` 及更早 | `1.22.3` | `v0.2.2` | ❌ | v1.2.0 不相容；請改用 legacy `v1.1.0` |

結論：

- **建議最低版本：Caddy `v2.10.2`**。
- **目標版本：Caddy `v2.11.9` + libdns `v1.1.1`**。
- **v1.2.0 不支援 Caddy `v2.9.x` 及更早**；舊 Caddy 請使用 legacy `v1.1.0`。
- Caddy 內建 libdns 版本較舊時，Go 的 MVS 會選用本 SDK 要求的 `v1.1.1`；仍建議使用上表標示 ✅ 的版本。

使用 `xcaddy` 建置範例：

```shell
xcaddy build v2.11.9 \
  --with github.com/mmhk/caddy-dnspodcn
```

> 上述矩陣只驗證 Caddy 標準模組 + 本 SDK Provider 的編譯與依賴解析，不代表 Caddy runtime 或 ACME DNS-01 流程測試；正式驗證仍應以 `xcaddy build` 與實際 ACME 流程為準。

重跑 probe：

```powershell
pwsh -File scripts/check-caddy-compat.ps1
```

## 版本線

| Tag | Caddy | libdns | Go | 用途 |
|---|---|---|---|---|
| `v1.1.0` | `v2.8.0`–`v2.9.1` | v0（legacy） | `1.13+` | 舊 Caddy |
| `v1.2.0` | `v2.10.2`–`v2.11.9` | v1.1.1 | `1.21+` | 新 Caddy（建議） |

> 倉庫舊有的 `v1.1` tag **不是合法的 Go module 版本**（Go 需要 `vMAJOR.MINOR.PATCH`），`go get ...@v1.1` 不會正常解析。請使用 `v1.1.0`。

### v1.1.0 Legacy

`v1.1.0` 是升級 libdns v1 之前的版本，保留給仍在使用舊 Caddy 的專案。

- libdns：`v0.0.0-20200501023120-186724ffc821`（libdns v0，`Record` 是 struct）
- Caddy：`v2.8.0`–`v2.9.1`
- Go：`1.13+`
- `caddy-dnspodcn`：請搭配 `v1.1.0`
- JSON 設定不保證可用；legacy plugin 建議只使用 Caddyfile

安裝：

```shell
go get github.com/mmhk/dnspodcn@v1.1.0
```

Legacy 的 `Provider` 使用 libdns v0 API，與本文下方的 `Provider` 範例（libdns v1）不同。舊程式升級到 libdns v1 時，需要把 `Record` struct 欄位改成 `rec.RR()` 與具體型別。

已用 xcaddy + Docker 實測 Caddy `v2.8.0`、`v2.8.4`、`v2.9.0`、`v2.9.1` 的 `list-modules`、Caddyfile `validate` 與 HTTP runtime。

### v1.2.0 Current

目前建議版本。使用 libdns v1，支援 Caddy `v2.10.2`–`v2.11.9`。本文的版本需求、Caddy 支援矩陣與 `Provider` 範例都以這個版本線為準。

## 安裝

```shell
go get -u github.com/mmhk/dnspodcn
```

## 使用

```go
import "github.com/mmhk/dnspodcn"

client := dnspodcn.NewClient("SECRET_ID", "SECRET_KEY")
```

> `SECRET_ID` 和 `SECRET_KEY` 是從騰訊雲控制台獲取的訪問密鑰（CAM 密鑰）。

### 配置區域（可選）

```go
client.Region = "ap-guangzhou" // 可選：ap-guangzhou, ap-shanghai, ap-beijing
```

### 作為 libdns Provider 使用（v1.2.0+）

```go
provider := &dnspodcn.Provider{Client: client}

records, err := provider.GetRecords(ctx, "example.com.")
```

`Provider` 實作 `libdns.RecordGetter`、`RecordAppender`、`RecordSetter`、`RecordDeleter`。記錄名稱是相對於 zone 的名稱，zone root 使用 `"@"`。

> 目前只支援 DNSPod 的默認線路（`默认`）。`GetRecords` 不會回傳 ISP 分線路記錄，`SetRecords` / `DeleteRecords` 也不會修改它們。

## 認證方式

本 SDK 使用騰訊雲 API 3.0 的 **TC3-HMAC-SHA256** 簽名方法進行身份驗證。詳情請參考 [騰訊雲 API 文檔](https://cloud.tencent.com/document/api/1427/56189)。

## 接口

### DNS 記錄相關

| 功能 | 方法 | 對應 API |
|------|------|----------|
| 獲取解析記錄列表 | `client.DescribeRecordList` | DescribeRecordList |
| 添加解析記錄 | `client.CreateRecord` | CreateRecord |
| 修改解析記錄 | `client.UpdateRecord` | ModifyRecord |
| 刪除解析記錄 | `client.DeleteRecord` | DeleteRecord |

## 數據結構

### RecordListItem - 解析記錄列表項

| 欄位 | 類型 | 描述 |
|------|------|------|
| RecordID | int | 記錄 ID |
| Value | string | 記錄值 |
| Status | string | 記錄狀態：ENABLE、DISABLE |
| UpdatedOn | string | 更新時間 |
| Name | string | 主機記錄 |
| Line | string | 線路 |
| LineID | string | 線路 ID |
| Type | string | 記錄類型 |
| Weight | int | 權重 |
| MonitorStatus | string | 監控狀態 |
| Remark | string | 備註 |
| TTL | int | TTL 值 |
| MX | int | MX 優先級 |
| DefaultNS | bool | 是否為默認 NS 記錄 |
| GroupID | int | 分組 ID |
| Enabled | int | 是否啟用 |

### RecordCountInfo - 記錄數量統計

| 欄位 | 類型 | 描述 |
|------|------|------|
| TotalCount | int | 符合條件的記錄總數 |
| ListCount | int | 本次返回的記錄數量 |
| SubdomainCount | int | 符合條件的子域名數量 |

## 貢獻

如果你有其他接口需求或發現問題，可以通過 [Issue](https://github.com/mmhk/dnspodcn/issues/new) 反饋，也歡迎提交 Pull Request。

## 許可證

[MIT](LICENSE)
