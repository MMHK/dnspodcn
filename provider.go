// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/libdns/libdns"
)

const describeRecordListLimit = 3000

var (
	_ libdns.RecordAppender = (*Provider)(nil)
	_ libdns.RecordDeleter  = (*Provider)(nil)
	_ libdns.RecordGetter   = (*Provider)(nil)
	_ libdns.RecordSetter   = (*Provider)(nil)
)

// Provider is a wrapper of Client that implements RecordAppender, RecordDeleter,
// RecordGetter and RecordSetter interface.
type Provider struct {
	*Client
}

// listRecords returns every record matching the given subdomain, record type
// and record line, following pagination. An empty value matches all.
func (p *Provider) listRecords(ctx context.Context, domain, subdomain, recordType, recordLine string) ([]RecordListItem, error) {
	var result []RecordListItem
	offset := 0
	for {
		req := NewDescribeRecordListRequest(domain)
		// The API also accepts the newer SubDomain key, but the legacy
		// Subdomain key is kept alone for compatibility.
		req.Subdomain = subdomain
		req.RecordType = recordType
		req.RecordLine = recordLine
		req.ErrorOnEmpty = "no"
		req.Limit = describeRecordListLimit
		req.Offset = offset
		resp, err := p.Client.DescribeRecordList(ctx, req)
		if err != nil {
			return nil, err
		}
		result = append(result, resp.RecordList...)
		offset += len(resp.RecordList)
		if len(resp.RecordList) == 0 || offset >= resp.RecordCountInfo.TotalCount {
			break
		}
	}
	return result, nil
}

// GetRecords returns all records in the DNS zone on the default record line.
// ISP-specific record lines are not supported by this provider.
func (p *Provider) GetRecords(ctx context.Context, zone string) ([]libdns.Record, error) {
	domain := formatDomain(zone)
	items, err := p.listRecords(ctx, domain, "", "", defaultRecordLine)
	if err != nil {
		return nil, err
	}

	result := make([]libdns.Record, 0, len(items))
	for _, item := range items {
		result = append(result, item.libdnsRecord())
	}

	return result, nil
}

// AppendRecords creates the requested records in the given zone
// and returns the populated records that were created. It never
// changes existing records.
func (p *Provider) AppendRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	domain := formatDomain(zone)
	result := make([]libdns.Record, 0, len(recs))
	for _, rec := range recs {
		rr := rec.RR()
		value, mx := recordToRequest(rr)
		req := NewCreateRecordRequest(domain, normalizeSubdomain(domain, rr.Name), strings.ToUpper(rr.Type), value)
		req.MX = mx
		req.TTL = formatTTL(rr.TTL)
		if _, err := p.Client.CreateRecord(ctx, req); err != nil {
			return result, err
		}
		rr.Name = normalizeSubdomain(domain, rr.Name)
		result = append(result, rrToRecord(rr))
	}
	return result, nil
}

// SetRecords updates the zone so that the records described in the
// input are reflected in the output. It may create or overwrite
// records or -- depending on the record type -- delete records to
// maintain parity with the input. No other records are affected.
// It returns the records which were set.
//
// SetRecords is not atomic: if a request fails midway, the zone may be left
// partially modified. It only manages records on the default record line and
// never modifies or deletes ISP-specific lines.
func (p *Provider) SetRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	type recordSet struct {
		name       string
		recordType string
	}

	domain := formatDomain(zone)
	groups := make(map[recordSet][]libdns.RR)
	var order []recordSet
	for _, rec := range recs {
		rr := rec.RR()
		if rr.Name == "" {
			return nil, fmt.Errorf("record name is required")
		}
		if rr.Type == "" {
			return nil, fmt.Errorf("record type is required")
		}
		key := recordSet{
			name:       normalizeSubdomain(domain, rr.Name),
			recordType: strings.ToUpper(rr.Type),
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], rr)
	}

	var result []libdns.Record
	for _, key := range order {
		existing, err := p.listRecords(ctx, domain, key.name, key.recordType, defaultRecordLine)
		if err != nil {
			return result, err
		}
		existingRRs := make([]libdns.RR, len(existing))
		for i := range existing {
			existingRRs[i] = existing[i].libdnsRecord().RR()
		}
		used := make([]bool, len(existing))

		for _, rr := range groups[key] {
			value, mx := recordToRequest(rr)
			ttl := formatTTL(rr.TTL)

			// Prefer reusing a record that already has the requested value.
			match := -1
			for i := range existing {
				if !used[i] && rrValuesEqual(existingRRs[i], rr) {
					match = i
					break
				}
			}
			// Otherwise reuse any unused record and update it.
			if match == -1 {
				for i := range existing {
					if !used[i] {
						match = i
						break
					}
				}
			}

			if match == -1 {
				createReq := NewCreateRecordRequest(domain, key.name, key.recordType, value)
				createReq.MX = mx
				createReq.TTL = ttl
				if _, err := p.Client.CreateRecord(ctx, createReq); err != nil {
					return result, err
				}
			} else {
				used[match] = true
				item := existing[match]
				sameValue := rrValuesEqual(existingRRs[match], rr)
				sameTTL := rr.TTL == 0 || ttl == item.TTL
				if !sameValue || !sameTTL {
					updateTTL := ttl
					if rr.TTL == 0 {
						// TTL 0 means unspecified; keep the existing TTL
						// instead of letting the API reset it to its default.
						updateTTL = item.TTL
					}
					updateReq := NewUpdateRecordRequest(domain, item.RecordId, key.recordType, value)
					updateReq.SubDomain = key.name
					updateReq.MX = mx
					updateReq.TTL = updateTTL
					// Preserve the existing line and metadata instead of
					// resetting them to the client defaults.
					updateReq.RecordLine = item.Line
					updateReq.RecordLineId = item.LineId
					updateReq.Weight = item.GetWeight()
					updateReq.Remark = item.Remark
					updateReq.Status = item.Status
					if _, err := p.Client.UpdateRecord(ctx, updateReq); err != nil {
						return result, err
					}
				}
			}
			if rr.TTL == 0 && match != -1 {
				rr.TTL = time.Duration(existing[match].TTL) * time.Second
			}
			rr.Name = key.name
			result = append(result, rrToRecord(rr))
		}

		// Remove any existing default-line records that are no longer part of
		// the RRset.
		for i, item := range existing {
			if used[i] || normalizeSubdomain(domain, item.Name) != key.name {
				continue
			}
			if _, err := p.Client.DeleteRecord(ctx, NewDeleteRecordRequest(domain, item.RecordId)); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

// DeleteRecords deletes the given records from the zone if they exist.
// It returns the records that were deleted. An empty Type, TTL or Data in the
// input acts as a wildcard for that field; multiple matches are all deleted.
// Only records on the default record line are considered.
func (p *Provider) DeleteRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	domain := formatDomain(zone)
	var result []libdns.Record
	deleted := make(map[int]bool)
	for _, rec := range recs {
		rr := rec.RR()
		if rr.Name == "" {
			return result, fmt.Errorf("record name is required")
		}
		items, err := p.listRecords(ctx, domain, normalizeSubdomain(domain, rr.Name), strings.ToUpper(rr.Type), defaultRecordLine)
		if err != nil {
			return result, err
		}
		for _, item := range items {
			if deleted[item.RecordId] || !matchDeleteRecord(domain, item, rr) {
				continue
			}
			if _, err := p.Client.DeleteRecord(ctx, NewDeleteRecordRequest(domain, item.RecordId)); err != nil {
				return result, err
			}
			deleted[item.RecordId] = true
			result = append(result, item.libdnsRecord())
		}
	}
	return result, nil
}
