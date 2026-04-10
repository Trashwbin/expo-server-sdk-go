package types

import (
	"encoding/json"
	"fmt"
)

// ErrorCode enumerates known Expo push error codes.
type ErrorCode string

const (
	ErrDeviceNotRegistered  ErrorCode = "DeviceNotRegistered"
	ErrInvalidCredentials   ErrorCode = "InvalidCredentials"
	ErrMessageTooBig        ErrorCode = "MessageTooBig"
	ErrMessageRateExceeded  ErrorCode = "MessageRateExceeded"
	ErrMismatchSenderId     ErrorCode = "MismatchSenderId"
	ErrInvalidProviderToken ErrorCode = "InvalidProviderToken"
	ErrProviderError        ErrorCode = "ProviderError"
)

// IsTokenInvalid returns true if the error indicates the push token should
// be removed from the database.
func (c ErrorCode) IsTokenInvalid() bool {
	return c == ErrDeviceNotRegistered || c == ErrInvalidCredentials
}

// APIError represents an error returned by the Expo Push API.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Details    json.RawMessage
	Errors     []APIErrorEntry
}

// APIErrorEntry represents a single error entry in the API response.
type APIErrorEntry struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("expo api [%d] %s: %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("expo api [%d]: %s", e.StatusCode, e.Message)
}

// APIResponse is the generic Expo API response envelope.
type APIResponse[T any] struct {
	Data   T               `json:"data"`
	Errors []APIErrorEntry `json:"errors,omitempty"`
}
