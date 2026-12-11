// Copyright 2020 CleverGo. All rights reserved.
// Use of this source code is governed by a MIT style license that can be found
// in the LICENSE file.

package dnspodcn

import "fmt"

// Response is an interface.
type Response interface {
	// Error returns the error of the status of request.
	Error() error
}

// StatusResponse contains the infomation of status field.
type StatusResponse struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

// Error returns the error of the response.
func (resp StatusResponse) Error() error {
	if resp.Code == CodeSuccess {
		return nil
	}
	return fmt.Errorf("%s, code %s", resp.Message, resp.Code)
}

// APIError is an error returned by Tencent Cloud API 3.0.
type APIError struct {
	Code    string `json:"Code"`
	Message string `json:"Message"`
}

// Error returns the error message and code.
func (e APIError) Error() string {
	return fmt.Sprintf("%s, code %s", e.Message, e.Code)
}

// BasicResponse contains the basic fields of response.
type BasicResponse struct {
	Status      StatusResponse `json:"status"`
	ErrorDetail *APIError      `json:"Error,omitempty"`
}

// Error returns the error of the response.
func (resp BasicResponse) Error() error {
	if resp.ErrorDetail != nil {
		return resp.ErrorDetail
	}
	if resp.Status.Code == "" || resp.Status.Code == CodeSuccess {
		return nil
	}
	return resp.Status.Error()
}
