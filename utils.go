// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"strings"
	"time"
)

// formatDomain removes the dot suffix of a domain.
func formatDomain(domain string) string {
	if domain == "" {
		return ""
	}
	if domain[len(domain)-1] == '.' {
		return domain[:len(domain)-1]
	}

	return domain
}

// formatSubdomain removes the dot suffix and root domain of subdomain. The
// domain is only stripped at a label boundary, so "myexample.com" is not
// treated as relative to "example.com".
func formatSubdomain(domain, subdomain string) string {
	domain = formatDomain(domain)
	subdomain = formatDomain(subdomain)
	if subdomain == domain {
		return ""
	}
	if strings.HasSuffix(subdomain, "."+domain) {
		return strings.TrimSuffix(subdomain, "."+domain)
	}
	return subdomain
}

// normalizeName returns a record name relative to the zone, using "@" for the
// zone root.
func normalizeName(name string) string {
	name = formatDomain(name)
	if name == "" {
		return "@"
	}
	return name
}

// normalizeSubdomain returns the DNSPod subdomain relative to domain, using
// "@" for the zone root.
func normalizeSubdomain(domain, name string) string {
	name = formatSubdomain(domain, name)
	if name == "" {
		return "@"
	}
	return name
}

// formatTTL returns an int that represents the seconds of ttl.
func formatTTL(ttl time.Duration) int {
	return int(ttl.Seconds())
}
