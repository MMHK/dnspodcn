// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/libdns/libdns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeAPIResponse(w http.ResponseWriter, payload interface{}) {
	body, err := json.Marshal(map[string]interface{}{"Response": payload})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func TestGetRecordsPagination(t *testing.T) {
	var offsets []int
	var recordLines []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Offset     int    `json:"Offset"`
			RecordLine string `json:"RecordLine"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		offsets = append(offsets, req.Offset)
		recordLines = append(recordLines, req.RecordLine)

		var records []RecordListItem
		if req.Offset == 0 {
			for i := 0; i < 3000; i++ {
				records = append(records, RecordListItem{RecordId: i + 1, Name: "www", Type: "A", Value: "192.0.2.1", TTL: 600})
			}
		} else {
			records = append(records, RecordListItem{RecordId: 3001, Name: "www", Type: "A", Value: "192.0.2.2", TTL: 600})
		}
		writeAPIResponse(w, map[string]interface{}{
			"RequestId":       "req",
			"RecordCountInfo": RecordCountInfo{TotalCount: 3001, ListCount: len(records)},
			"RecordList":      records,
		})
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.GetRecords(context.Background(), "example.com.")
	require.NoError(t, err)
	assert.Len(t, recs, 3001)
	assert.Equal(t, []int{0, 3000}, offsets)
	assert.Equal(t, []string{defaultRecordLine, defaultRecordLine}, recordLines)
}

func TestSetRecordsReplacesRRset(t *testing.T) {
	var updates []UpdateRecordRequest
	var deletes []int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-TC-Action") {
		case "DescribeRecordList":
			writeAPIResponse(w, map[string]interface{}{
				"RequestId":       "req",
				"RecordCountInfo": RecordCountInfo{TotalCount: 2},
				"RecordList": []RecordListItem{
					{RecordId: 1, Name: "_acme-challenge", Type: "TXT", Value: "old1", TTL: 600, Line: defaultRecordLine},
					{RecordId: 2, Name: "_acme-challenge", Type: "TXT", Value: "old2", TTL: 600, Line: defaultRecordLine},
				},
			})
		case "ModifyRecord":
			var req UpdateRecordRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			updates = append(updates, req)
			writeAPIResponse(w, map[string]interface{}{"RequestId": "req", "RecordId": req.RecordId})
		case "DeleteRecord":
			var req DeleteRecordRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			deletes = append(deletes, req.RecordId)
			writeAPIResponse(w, map[string]interface{}{"RequestId": "req"})
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.SetRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.TXT{Name: "_acme-challenge.example.com.", TTL: 600 * time.Second, Text: "new"},
	})
	require.NoError(t, err)
	require.Len(t, recs, 1)
	assert.Equal(t, "_acme-challenge", recs[0].RR().Name)
	assert.Equal(t, "new", recs[0].RR().Data)

	require.Len(t, updates, 1)
	assert.Equal(t, 1, updates[0].RecordId)
	assert.Equal(t, "new", updates[0].Value)
	assert.Equal(t, defaultRecordLine, updates[0].RecordLine)
	assert.Equal(t, []int{2}, deletes)
}

func TestSetRecordsCreatesWhenEmpty(t *testing.T) {
	var creates []CreateRecordRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-TC-Action") {
		case "DescribeRecordList":
			writeAPIResponse(w, map[string]interface{}{
				"RequestId":       "req",
				"RecordCountInfo": RecordCountInfo{TotalCount: 0},
				"RecordList":      []RecordListItem{},
			})
		case "CreateRecord":
			var req CreateRecordRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			creates = append(creates, req)
			writeAPIResponse(w, map[string]interface{}{"RequestId": "req", "RecordId": 7})
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.SetRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.TXT{Name: "_acme-challenge", TTL: 600 * time.Second, Text: "new"},
	})
	require.NoError(t, err)
	require.Len(t, creates, 1)
	assert.Equal(t, "_acme-challenge", creates[0].SubDomain)
	assert.Equal(t, "new", creates[0].Value)
	require.Len(t, recs, 1)
}

func TestSetRecordsRejectsEmptyNameOrType(t *testing.T) {
	provider := &Provider{Client: NewClient("id", "key")}
	cases := []struct {
		name string
		rec  libdns.Record
	}{
		{"empty name", libdns.RR{Type: "TXT", Data: "x"}},
		{"empty type", libdns.RR{Name: "_acme-challenge", Data: "x"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := provider.SetRecords(context.Background(), "example.com.", []libdns.Record{test.rec})
			require.Error(t, err)
		})
	}
}

func TestSetRecordsPreservesTTLWhenUnspecified(t *testing.T) {
	var update UpdateRecordRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-TC-Action") {
		case "DescribeRecordList":
			writeAPIResponse(w, map[string]interface{}{
				"RequestId":       "req",
				"RecordCountInfo": RecordCountInfo{TotalCount: 1},
				"RecordList": []RecordListItem{
					{RecordId: 1, Name: "_acme-challenge", Type: "TXT", Value: "old", TTL: 600, Line: defaultRecordLine},
				},
			})
		case "ModifyRecord":
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeAPIResponse(w, map[string]interface{}{"RequestId": "req", "RecordId": 1})
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.SetRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.TXT{Name: "_acme-challenge", Text: "new"},
	})
	require.NoError(t, err)
	assert.Equal(t, 600, update.TTL)
	require.Len(t, recs, 1)
	assert.Equal(t, 600*time.Second, recs[0].RR().TTL)
}

func TestDoNullResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response":null}`))
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	_, err := provider.GetRecords(context.Background(), "example.com.")
	assert.Error(t, err)
}

func TestDeleteRecordsWildcard(t *testing.T) {
	remaining := []RecordListItem{
		{RecordId: 5, Name: "_acme-challenge", Type: "TXT", Value: "one", TTL: 600, Line: defaultRecordLine},
		{RecordId: 6, Name: "_acme-challenge", Type: "TXT", Value: "two", TTL: 600, Line: defaultRecordLine},
	}
	var deleted []int
	describes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-TC-Action") {
		case "DescribeRecordList":
			describes++
			writeAPIResponse(w, map[string]interface{}{
				"RequestId":       "req",
				"RecordCountInfo": RecordCountInfo{TotalCount: len(remaining)},
				"RecordList":      remaining,
			})
		case "DeleteRecord":
			var req DeleteRecordRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			deleted = append(deleted, req.RecordId)
			kept := remaining[:0]
			for _, item := range remaining {
				if item.RecordId != req.RecordId {
					kept = append(kept, item)
				}
			}
			remaining = kept
			writeAPIResponse(w, map[string]interface{}{"RequestId": "req"})
		default:
			http.Error(w, "unexpected action", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.DeleteRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.RR{Name: "_acme-challenge", Type: "TXT"},
	})
	require.NoError(t, err)
	assert.Len(t, recs, 2)
	assert.Equal(t, []int{5, 6}, deleted)

	recs, err = provider.DeleteRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.RR{Name: "_acme-challenge", Type: "TXT"},
	})
	require.NoError(t, err)
	assert.Empty(t, recs)
	assert.Equal(t, 2, describes)
}

func TestDeleteRecordsRequiresName(t *testing.T) {
	provider := &Provider{Client: NewClient("id", "key")}
	_, err := provider.DeleteRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.RR{Type: "TXT"},
	})
	assert.Error(t, err)
}

func TestAppendRecordsReturnsOnePerInput(t *testing.T) {
	creates := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req CreateRecordRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		creates++
		writeAPIResponse(w, map[string]interface{}{"RequestId": "req", "RecordId": creates})
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	recs, err := provider.AppendRecords(context.Background(), "example.com.", []libdns.Record{
		libdns.TXT{Name: "_acme-challenge.example.com.", TTL: 60 * time.Second, Text: "one"},
		libdns.TXT{Name: "_acme-challenge", TTL: 60 * time.Second, Text: "two"},
	})
	require.NoError(t, err)
	assert.Len(t, recs, 2)
	assert.Equal(t, 2, creates)
	for _, rec := range recs {
		assert.Equal(t, "_acme-challenge", rec.RR().Name)
	}
}

func TestListRecordsEmptyResponse(t *testing.T) {
	var request DescribeRecordListRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeAPIResponse(w, map[string]interface{}{
			"RequestId":       "req",
			"Error":           APIError{Code: CodeNoDataOfRecord, Message: "no records"},
			"RecordCountInfo": RecordCountInfo{TotalCount: 0},
			"RecordList":      []RecordListItem{},
		})
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	items, err := provider.listRecords(context.Background(), "example.com", "www", "TXT", defaultRecordLine)
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, "no", request.ErrorOnEmpty)
	assert.Equal(t, "www", request.Subdomain)
	assert.Empty(t, request.SubDomain)
	assert.Equal(t, defaultRecordLine, request.RecordLine)
}

func TestDoAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeAPIResponse(w, map[string]interface{}{
			"RequestId": "req",
			"Error":     APIError{Code: "AuthFailure.SignatureFailure", Message: "bad signature"},
		})
	}))
	defer server.Close()

	client := NewClient("id", "key")
	client.BaseURL = server.URL
	provider := &Provider{Client: client}

	_, err := provider.GetRecords(context.Background(), "example.com.")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bad signature")
	assert.Contains(t, err.Error(), "AuthFailure.SignatureFailure")
}
