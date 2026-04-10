package types

import "encoding/json"

// Ticket is returned by the Expo push/send endpoint.
// Status "ok" means Expo accepted the message; use the ID to query receipts later.
type Ticket struct {
	Status  string          `json:"status"`
	ID      string          `json:"id,omitempty"`
	Message string          `json:"message,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

func (t Ticket) IsOK() bool { return t.Status == "ok" }

// Receipt is returned by the Expo push/getReceipts endpoint.
// Status "ok" means APNs/FCM accepted the notification.
type Receipt struct {
	Status  string          `json:"status"`
	Message string          `json:"message,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

func (r Receipt) IsOK() bool { return r.Status == "ok" }

// ErrorCode returns the error code from Details, or empty string.
func (r Receipt) ErrorCode() ErrorCode {
	if len(r.Details) == 0 {
		return ""
	}
	var d struct {
		Error ErrorCode `json:"error"`
	}
	if json.Unmarshal(r.Details, &d) != nil {
		return ""
	}
	return d.Error
}

func (r Receipt) IsDeviceNotRegistered() bool { return r.ErrorCode() == ErrDeviceNotRegistered }
func (r Receipt) IsInvalidCredentials() bool  { return r.ErrorCode() == ErrInvalidCredentials }
func (r Receipt) IsMessageTooBig() bool       { return r.ErrorCode() == ErrMessageTooBig }
func (r Receipt) IsMessageRateExceeded() bool { return r.ErrorCode() == ErrMessageRateExceeded }

// SendResult represents the outcome of sending a single notification.
type SendResult struct {
	Token        string
	Success      bool
	TicketID     string
	ErrorMessage string
}

// BatchResult represents the outcome of sending multiple notifications.
type BatchResult struct {
	Results      []SendResult
	SuccessCount int
	FailureCount int
}

// ReceiptResult represents the processed delivery status for one ticket.
type ReceiptResult struct {
	TicketID  string
	Delivered bool
	Failed    bool
	Error     ErrorCode
	Message   string
	Details   json.RawMessage
}
