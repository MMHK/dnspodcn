// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/libdns/libdns"
)

const (
	defaultRecordLine = "默认"
)

// CreateRecordRequest is a request for creating a DNS record.
type CreateRecordRequest struct {
	BasicRequest
	Domain             string `json:"Domain,omitempty"`             // 域名
	DomainId           int    `json:"DomainId,omitempty"`           // 域名 ID，優先級比 Domain 高
	SubDomain          string `json:"SubDomain,omitempty"`          // 主機記錄，如 www，默認為 @
	RecordType         string `json:"RecordType,omitempty"`         // 記錄類型，如：A、CNAME、MX 等
	RecordLine         string `json:"RecordLine,omitempty"`         // 記錄線路，如：默認
	RecordLineId       string `json:"RecordLineId,omitempty"`       // 線路的 ID
	Value              string `json:"Value,omitempty"`              // 記錄值
	MX                 int    `json:"MX,omitempty"`                 // MX 優先級，MX/HTTPS/SVCB 記錄時必填，範圍 1-65535
	TTL                int    `json:"TTL,omitempty"`                // TTL，範圍 1-604800，默認 600
	Weight             int    `json:"Weight,omitempty"`             // 權重信息，0 到 100 的整數
	Status             string `json:"Status,omitempty"`             // 記錄初始狀態：ENABLE、DISABLE
	Remark             string `json:"Remark,omitempty"`             // 備註
	GroupId            int    `json:"GroupId,omitempty"`            // 記錄分組 Id
	DnssecConflictMode string `json:"DnssecConflictMode,omitempty"` // 開啟DNSSEC時，強制添加CNAME/URL記錄
}

// NewCreateRecordRequest returns a request for creating a DNS record.
func NewCreateRecordRequest(domain, subdomain, recordType, value string) *CreateRecordRequest {
	return &CreateRecordRequest{
		BasicRequest: NewBasicRequest(http.MethodPost, "CreateRecord"),
		Domain:       domain,
		SubDomain:    subdomain,
		RecordType:   recordType,
		Value:        value,
		RecordLine:   defaultRecordLine,
	}
}

// CreateRecordResponse is a response of creating a DNS record.
type CreateRecordResponse struct {
	BasicResponse
	RecordId int `json:"RecordId"` // 記錄 ID
}

// RecordResponse contains the infomation of DNS record field.
type RecordResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Line    string `json:"line"`
	LineID  string `json:"line_id"`
	TTL     string `json:"ttl"`
	Value   string `json:"value"`
	Weight  string `json:"weight"`
	MX      string `json:"mx"`
	Enabled string `json:"enabled"`
	Remark  string `json:"remark"`
}

func (resp RecordResponse) libdnsRecord() libdns.Record {
	ttl, _ := strconv.Atoi(resp.TTL)
	mx, _ := strconv.Atoi(resp.MX)
	rr := libdns.RR{
		Name: normalizeName(resp.Name),
		Type: strings.ToUpper(resp.Type),
		TTL:  time.Duration(ttl) * time.Second,
		Data: resp.Value,
	}
	if rr.Type == "MX" || rr.Type == "HTTPS" || rr.Type == "SVCB" {
		rr.Data = fmt.Sprintf("%d %s", mx, resp.Value)
	}
	return rrToRecord(rr)
}

// DescribeRecordListRequest is a request for describing DNS record list.
type DescribeRecordListRequest struct {
	BasicRequest
	Domain       string `json:"Domain,omitempty"`       // 域名
	DomainId     int    `json:"DomainId,omitempty"`     // 域名 ID，優先級比 Domain 高
	Subdomain    string `json:"Subdomain,omitempty"`    // 解析記錄的主機頭（舊字段，SDK 內部使用）
	SubDomain    string `json:"SubDomain,omitempty"`    // 解析記錄的主機頭（較新字段；SDK 內部仍只送舊字段以兼容）
	RecordType   string `json:"RecordType,omitempty"`   // 獲取某種類型的解析記錄，如 A、CNAME、NS、AAAA 等
	RecordLine   string `json:"RecordLine,omitempty"`   // 獲取某條線路名稱的解析記錄
	RecordLineId string `json:"RecordLineId,omitempty"` // 獲取某個線路 ID 對應的解析記錄
	GroupId      int    `json:"GroupId,omitempty"`      // 獲取某個分組下的解析記錄
	Keyword      string `json:"Keyword,omitempty"`      // 通過關鍵字搜索解析記錄
	SortField    string `json:"SortField,omitempty"`    // 排序字段，支持 name、line、type、value、weight、mx、ttl、updated_on
	SortType     string `json:"SortType,omitempty"`     // 排序方式，正序：ASC，逆序：DESC
	Offset       int    `json:"Offset,omitempty"`       // 偏移量，默認值為 0
	Limit        int    `json:"Limit,omitempty"`        // 限制數量，最大支持 3000，默認值為 100
	ErrorOnEmpty string `json:"ErrorOnEmpty,omitempty"` // 空記錄時是否報錯：yes、no
}

// NewDescribeRecordListRequest returns a request for describing DNS record list.
func NewDescribeRecordListRequest(domain string) *DescribeRecordListRequest {
	return &DescribeRecordListRequest{
		BasicRequest: NewBasicRequest(http.MethodPost, "DescribeRecordList"),
		Domain:       domain,
	}
}

// RecordCountInfo is the count info of DNS records.
type RecordCountInfo struct {
	TotalCount     int `json:"TotalCount"`     // 符合條件的記錄總數
	ListCount      int `json:"ListCount"`      // 本次返回的記錄數量
	SubdomainCount int `json:"SubdomainCount"` // 符合條件的子域名數量
}

// RecordListItem is the item of DNS record list.
type RecordListItem struct {
	RecordId      int    `json:"RecordId"`      // 記錄 ID
	Value         string `json:"Value"`         // 記錄值
	Status        string `json:"Status"`        // 記錄狀態：ENABLE、DISABLE
	UpdatedOn     string `json:"UpdatedOn"`     // 更新時間
	Name          string `json:"Name"`          // 主機記錄
	Line          string `json:"Line"`          // 線路
	LineId        string `json:"LineId"`        // 線路 ID
	Type          string `json:"Type"`          // 記錄類型
	Weight        *int   `json:"Weight"`        // 權重（可能為 null）
	MonitorStatus string `json:"MonitorStatus"` // 監控狀態
	Remark        string `json:"Remark"`        // 備註
	TTL           int    `json:"TTL"`           // TTL 值
	MX            int    `json:"MX"`            // MX 優先級
	DefaultNS     bool   `json:"DefaultNS"`     // 是否為默認 NS 記錄
	GroupId       int    `json:"GroupId"`       // 分組 ID
	Enabled       *int   `json:"Enabled"`       // 是否啟用（可能為 null）
}

// libdnsRecord returns the libdns v1 representation of the record.
func (item RecordListItem) libdnsRecord() libdns.Record {
	rr := libdns.RR{
		Name: normalizeName(item.Name),
		Type: strings.ToUpper(item.Type),
		TTL:  time.Duration(item.TTL) * time.Second,
		Data: item.Value,
	}
	// DNSPod stores the priority of MX/HTTPS/SVCB records in a separate field.
	if rr.Type == "MX" || rr.Type == "HTTPS" || rr.Type == "SVCB" {
		rr.Data = fmt.Sprintf("%d %s", item.MX, item.Value)
	}
	return rrToRecord(rr)
}

// rrToRecord parses rr into the concrete libdns record type, falling back to
// the generic RR when the type is unknown or the data cannot be parsed.
func rrToRecord(rr libdns.RR) libdns.Record {
	rr.Name = normalizeName(rr.Name)
	rr.Type = strings.ToUpper(rr.Type)
	parsed, err := rr.Parse()
	if err != nil {
		return rr
	}
	return parsed
}

// recordToRequest converts a libdns record into the DNSPod value and priority
// fields, splitting the priority out of MX/HTTPS/SVCB data.
func recordToRequest(rr libdns.RR) (value string, mx int) {
	rr.Type = strings.ToUpper(rr.Type)
	switch rr.Type {
	case "MX":
		if parsed, err := rr.Parse(); err == nil {
			if mxRec, ok := parsed.(libdns.MX); ok {
				return mxRec.Target, int(mxRec.Preference)
			}
		}
	case "HTTPS", "SVCB":
		// rr.Data has the form "priority target [params]". Trim only here so
		// that TXT values keep their leading/trailing whitespace.
		data := strings.TrimSpace(rr.Data)
		if fields := strings.SplitN(data, " ", 2); len(fields) == 2 {
			if priority, err := strconv.Atoi(fields[0]); err == nil {
				return strings.TrimSpace(fields[1]), priority
			}
		}
	}
	return rr.Data, 0
}

// matchDeleteRecord reports whether item matches rr. An empty Type, TTL or
// Data acts as a wildcard for that field.
func matchDeleteRecord(domain string, item RecordListItem, rr libdns.RR) bool {
	if normalizeSubdomain(domain, item.Name) != normalizeSubdomain(domain, rr.Name) {
		return false
	}
	if rr.Type != "" && !strings.EqualFold(item.Type, rr.Type) {
		return false
	}
	if rr.Data != "" && !rrValuesEqual(item.libdnsRecord().RR(), rr) {
		return false
	}
	if rr.TTL != 0 && item.TTL != formatTTL(rr.TTL) {
		return false
	}
	return true
}

// rrValuesEqual reports whether the values of a and b are equivalent. It
// avoids comparing HTTPS/SVCB data textually because SvcParams.String sorts
// map entries non-deterministically.
func rrValuesEqual(a, b libdns.RR) bool {
	a.Type = strings.ToUpper(a.Type)
	b.Type = strings.ToUpper(b.Type)
	if a.Type != "" && b.Type != "" && a.Type != b.Type {
		return false
	}
	recordType := b.Type
	if recordType == "" {
		recordType = a.Type
	}
	a.Type = recordType
	b.Type = recordType

	switch recordType {
	case "MX":
		aValue, aMX := recordToRequest(a)
		bValue, bMX := recordToRequest(b)
		return aValue == bValue && aMX == bMX
	case "HTTPS", "SVCB":
		return serviceBindingValuesEqual(a, b)
	default:
		return a.Data == b.Data
	}
}

// serviceBindingValuesEqual compares HTTPS/SVCB data independently of the
// record name, because libdns.RR.Parse rejects SVCB names without underscore
// prefixes.
func serviceBindingValuesEqual(a, b libdns.RR) bool {
	aData := strings.TrimSpace(a.Data)
	bData := strings.TrimSpace(b.Data)
	aParts := strings.SplitN(aData, " ", 3)
	bParts := strings.SplitN(bData, " ", 3)
	if len(aParts) < 2 || len(bParts) < 2 {
		return aData == bData
	}

	aPriority, aErr := strconv.Atoi(aParts[0])
	bPriority, bErr := strconv.Atoi(bParts[0])
	if aErr != nil || bErr != nil {
		if aParts[0] != bParts[0] || aParts[1] != bParts[1] {
			return false
		}
	} else if aPriority != bPriority || aParts[1] != bParts[1] {
		return false
	}

	var aParams, bParams string
	if len(aParts) == 3 {
		aParams = strings.TrimSpace(aParts[2])
	}
	if len(bParts) == 3 {
		bParams = strings.TrimSpace(bParts[2])
	}
	if aParams == "" && bParams == "" {
		return true
	}
	if aParams == "" || bParams == "" {
		return false
	}
	aParsed, aErr := libdns.ParseSvcParams(aParams)
	bParsed, bErr := libdns.ParseSvcParams(bParams)
	if aErr != nil || bErr != nil {
		return aParams == bParams
	}
	return reflect.DeepEqual(aParsed, bParsed)
}

// GetWeight returns the weight value, or 0 if nil.
func (item RecordListItem) GetWeight() int {
	if item.Weight == nil {
		return 0
	}
	return *item.Weight
}

// GetEnabled returns the enabled value, or 0 if nil.
func (item RecordListItem) GetEnabled() int {
	if item.Enabled == nil {
		return 0
	}
	return *item.Enabled
}

// DescribeRecordListResponse is the response of describing DNS record list.
type DescribeRecordListResponse struct {
	BasicResponse
	RecordCountInfo RecordCountInfo  `json:"RecordCountInfo"` // 記錄的數量統計信息
	RecordList      []RecordListItem `json:"RecordList"`      // 獲取的記錄列表
}

// Error returns the error of response. An empty record list is not an error.
func (resp DescribeRecordListResponse) Error() error {
	if resp.ErrorDetail != nil {
		if resp.ErrorDetail.Code == CodeNoDataOfRecord {
			return nil
		}
		return resp.ErrorDetail
	}
	if resp.Status.Code == "" || resp.Status.Code == CodeSuccess || resp.Status.Code == CodeNoRecords {
		return nil
	}
	return resp.Status.Error()
}

// DeleteRecordRequest is a request for deleting a DNS record.
type DeleteRecordRequest struct {
	BasicRequest
	Domain   string `json:"Domain,omitempty"`   // 域名
	DomainId int    `json:"DomainId,omitempty"` // 域名 ID
	RecordId int    `json:"RecordId,omitempty"` // 記錄 ID
}

// NewDeleteRecordRequest returns a request for deleting a DNS record.
func NewDeleteRecordRequest(domain string, recordId int) *DeleteRecordRequest {
	return &DeleteRecordRequest{
		BasicRequest: NewBasicRequest(http.MethodPost, "DeleteRecord"),
		Domain:       domain,
		RecordId:     recordId,
	}
}

// DeleteRecordResponse is the response of deleting a DNS record.
type DeleteRecordResponse struct {
	BasicResponse
}

// UpdateRecordRequest is a request for updating a DNS record.
type UpdateRecordRequest struct {
	BasicRequest
	Domain             string `json:"Domain,omitempty"`             // 域名
	DomainId           int    `json:"DomainId,omitempty"`           // 域名 ID
	SubDomain          string `json:"SubDomain,omitempty"`          // 主機記錄
	RecordId           int    `json:"RecordId,omitempty"`           // 記錄 ID
	RecordType         string `json:"RecordType,omitempty"`         // 記錄類型
	RecordLine         string `json:"RecordLine,omitempty"`         // 記錄線路
	RecordLineId       string `json:"RecordLineId,omitempty"`       // 線路的 ID
	Value              string `json:"Value,omitempty"`              // 記錄值
	MX                 int    `json:"MX,omitempty"`                 // MX 優先級
	TTL                int    `json:"TTL,omitempty"`                // TTL
	Weight             int    `json:"Weight,omitempty"`             // 權重信息
	Status             string `json:"Status,omitempty"`             // 記錄狀態：ENABLE、DISABLE
	Remark             string `json:"Remark,omitempty"`             // 備註信息
	DnssecConflictMode string `json:"DnssecConflictMode,omitempty"` // 開啟DNSSEC時，強制將其它記錄修改為CNAME/URL記錄
}

// NewUpdateRecordRequest returns a request for updating a DNS record.
func NewUpdateRecordRequest(domain string, recordId int, recordType, value string) *UpdateRecordRequest {
	return &UpdateRecordRequest{
		BasicRequest: NewBasicRequest(http.MethodPost, "ModifyRecord"),
		Domain:       domain,
		RecordId:     recordId,
		RecordType:   recordType,
		Value:        value,
		RecordLine:   defaultRecordLine,
	}
}

// UpdateRecordResponse is the response of updating a DNS record.
type UpdateRecordResponse struct {
	BasicResponse
	RecordId int `json:"RecordId"` // 記錄 ID
}
