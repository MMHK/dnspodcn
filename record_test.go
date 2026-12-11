// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"net/netip"
	"testing"
	"time"

	"github.com/libdns/libdns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordListItemLibdnsRecord(t *testing.T) {
	cases := []struct {
		name  string
		item  RecordListItem
		check func(t *testing.T, rec libdns.Record)
	}{
		{
			name: "A",
			item: RecordListItem{Name: "www", Type: "A", Value: "192.0.2.1", TTL: 600},
			check: func(t *testing.T, rec libdns.Record) {
				address, ok := rec.(libdns.Address)
				require.True(t, ok)
				assert.Equal(t, netip.MustParseAddr("192.0.2.1"), address.IP)
				assert.Equal(t, 10*time.Minute, address.TTL)
			},
		},
		{
			name: "AAAA",
			item: RecordListItem{Name: "www", Type: "AAAA", Value: "2001:db8::1", TTL: 60},
			check: func(t *testing.T, rec libdns.Record) {
				address, ok := rec.(libdns.Address)
				require.True(t, ok)
				assert.True(t, address.IP.Is6())
			},
		},
		{
			name: "TXT",
			item: RecordListItem{Name: "_acme-challenge", Type: "TXT", Value: "token", TTL: 60},
			check: func(t *testing.T, rec libdns.Record) {
				txt, ok := rec.(libdns.TXT)
				require.True(t, ok)
				assert.Equal(t, "token", txt.Text)
			},
		},
		{
			name: "MX",
			item: RecordListItem{Name: "@", Type: "MX", Value: "mail.example.com", MX: 10, TTL: 600},
			check: func(t *testing.T, rec libdns.Record) {
				mx, ok := rec.(libdns.MX)
				require.True(t, ok)
				assert.Equal(t, uint16(10), mx.Preference)
				assert.Equal(t, "mail.example.com", mx.Target)
			},
		},
		{
			name: "HTTPS",
			item: RecordListItem{Name: "www", Type: "HTTPS", Value: ". alpn=h2", MX: 1, TTL: 60},
			check: func(t *testing.T, rec libdns.Record) {
				sb, ok := rec.(libdns.ServiceBinding)
				require.True(t, ok)
				assert.Equal(t, uint16(1), sb.Priority)
				assert.Equal(t, ".", sb.Target)
			},
		},
		{
			name: "SVCB fallback",
			item: RecordListItem{Name: "www", Type: "SVCB", Value: ". alpn=dot", MX: 1, TTL: 60},
			check: func(t *testing.T, rec libdns.Record) {
				rr, ok := rec.(libdns.RR)
				require.True(t, ok)
				assert.Equal(t, "1 . alpn=dot", rr.Data)
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			test.check(t, test.item.libdnsRecord())
		})
	}
}

func TestRecordToRequest(t *testing.T) {
	cases := []struct {
		name      string
		rr        libdns.RR
		wantValue string
		wantMX    int
	}{
		{"A", libdns.Address{Name: "www", IP: netip.MustParseAddr("192.0.2.1")}.RR(), "192.0.2.1", 0},
		{"MX", libdns.MX{Name: "@", Preference: 10, Target: "mail.example.com"}.RR(), "mail.example.com", 10},
		{"HTTPS", libdns.RR{Name: "www", Type: "HTTPS", Data: "1 . alpn=h2"}, ". alpn=h2", 1},
		{"HTTPS parameterless", libdns.RR{Name: "www", Type: "HTTPS", Data: "1 . "}, ".", 1},
		{"SVCB", libdns.RR{Name: "_dns", Type: "SVCB", Data: "2 . alpn=dot"}, ". alpn=dot", 2},
		{"TXT keeps spaces", libdns.RR{Name: "txt", Type: "TXT", Data: "  hello  "}, "  hello  ", 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			value, mx := recordToRequest(test.rr)
			assert.Equal(t, test.wantValue, value)
			assert.Equal(t, test.wantMX, mx)
		})
	}
}

func TestRRValuesEqual(t *testing.T) {
	cases := []struct {
		name string
		a, b libdns.RR
		want bool
	}{
		{
			name: "HTTPS params order",
			a:    libdns.RR{Name: "www", Type: "HTTPS", Data: "1 . alpn=h2 port=443"},
			b:    libdns.RR{Name: "www", Type: "HTTPS", Data: "1 . port=443 alpn=h2"},
			want: true,
		},
		{
			name: "HTTPS different target",
			a:    libdns.RR{Name: "www", Type: "HTTPS", Data: "1 . alpn=h2"},
			b:    libdns.RR{Name: "www", Type: "HTTPS", Data: "1 example.net. alpn=h2"},
			want: false,
		},
		{
			name: "SVCB params order and names",
			a:    libdns.RR{Name: "service", Type: "SVCB", Data: "1 . alpn=h2 port=443"},
			b:    libdns.RR{Name: "other", Type: "SVCB", Data: "1 . port=443 alpn=h2"},
			want: true,
		},
		{
			name: "MX",
			a:    libdns.MX{Name: "@", Preference: 10, Target: "mail.example.com"}.RR(),
			b:    libdns.RR{Name: "@", Type: "MX", Data: "10 mail.example.com"},
			want: true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, rrValuesEqual(test.a, test.b))
		})
	}
}

func TestMatchDeleteRecord(t *testing.T) {
	const domain = "example.com"
	item := RecordListItem{RecordId: 1, Name: "_acme-challenge", Type: "TXT", Value: "token", TTL: 600}
	cases := []struct {
		name string
		rr   libdns.RR
		want bool
	}{
		{"name and type only", libdns.RR{Name: "_acme-challenge", Type: "TXT"}, true},
		{"matching value and ttl", libdns.RR{Name: "_acme-challenge", Type: "TXT", Data: "token", TTL: 600 * time.Second}, true},
		{"wrong value", libdns.RR{Name: "_acme-challenge", Type: "TXT", Data: "other"}, false},
		{"wrong ttl", libdns.RR{Name: "_acme-challenge", Type: "TXT", TTL: 60 * time.Second}, false},
		{"fully qualified name", libdns.RR{Name: "_acme-challenge.example.com.", Type: "txt"}, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, matchDeleteRecord(domain, item, test.rr))
		})
	}
}
