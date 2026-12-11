// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	cases := []struct {
		secretId, secretKey string
	}{
		{"foo", "bar"},
		{"fizz", "buzz"},
	}

	for _, test := range cases {
		c := NewClient(test.secretId, test.secretKey)
		assert.Equal(t, test.secretId, c.SecretId)
		assert.Equal(t, test.secretKey, c.SecretKey)
		assert.Equal(t, apiBaseURL, c.BaseURL)
	}
}

func TestNewRequestIntFields(t *testing.T) {
	c := NewClient("id", "key")
	req := NewUpdateRecordRequest("example.com", 123, "A", "192.0.2.1")
	req.TTL = 600
	req.MX = 10

	httpReq, err := c.newRequest(context.Background(), req)
	require.NoError(t, err)

	body, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"RecordId":123`)
	assert.Contains(t, string(body), `"TTL":600`)
	assert.Contains(t, string(body), `"MX":10`)
}
