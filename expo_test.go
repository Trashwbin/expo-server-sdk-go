package expox_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	expox "github.com/Trashwbin/expo-server-sdk-go"
	"github.com/Trashwbin/expo-server-sdk-go/limiter"
	"github.com/Trashwbin/expo-server-sdk-go/types"
)

// --- Token validation ---

func TestIsValidPushToken(t *testing.T) {
	tests := []struct {
		token string
		valid bool
	}{
		{"ExponentPushToken[xxxxxxxxxxxxxxxxxxxxxx]", true},
		{"ExpoPushToken[xxxxxxxxxxxxxxxxxxxxxx]", true},
		{"a1234567-89ab-cdef-0123-456789abcdef", true},
		{"A1234567-89AB-CDEF-0123-456789ABCDEF", true},
		{"ExponentPushToken", false},
		{"ExpoPushToken[", false},
		{"invalid-token", false},
		{"", false},
	}
	for _, tt := range tests {
		got := expox.IsValidPushToken(tt.token)
		if got != tt.valid {
			t.Errorf("IsValidPushToken(%q) = %v, want %v", tt.token, got, tt.valid)
		}
	}
}

// --- Message ---

func TestMessageSetData(t *testing.T) {
	msg := expox.Message{To: "ExponentPushToken[xxx]", Body: "hello"}
	err := msg.SetData(map[string]any{"key": "value", "num": 42})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(msg.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got["key"] != "value" {
		t.Errorf("Data[key] = %v, want value", got["key"])
	}
}

func TestDefaultSound(t *testing.T) {
	s := types.DefaultSound()
	if s.Name != "default" {
		t.Errorf("DefaultSound().Name = %q, want %q", s.Name, "default")
	}
}

// --- Chunking ---

func TestChunkMessages(t *testing.T) {
	msgs := make([]expox.Message, 250)
	for i := range msgs {
		msgs[i] = expox.Message{To: fmt.Sprintf("token-%d", i)}
	}
	chunks := expox.ChunkMessages(msgs, 100)
	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}
	if len(chunks[0]) != 100 {
		t.Errorf("chunk[0] len = %d, want 100", len(chunks[0]))
	}
	if len(chunks[2]) != 50 {
		t.Errorf("chunk[2] len = %d, want 50", len(chunks[2]))
	}
}

func TestChunkReceiptIDs(t *testing.T) {
	ids := make([]string, 500)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%d", i)
	}
	chunks := expox.ChunkReceiptIDs(ids, 300)
	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if len(chunks[0]) != 300 {
		t.Errorf("chunk[0] len = %d, want 300", len(chunks[0]))
	}
}

// --- Ticket / Receipt helpers ---

func TestTicketIsOK(t *testing.T) {
	ok := expox.Ticket{Status: "ok", ID: "abc"}
	fail := expox.Ticket{Status: "error", Message: "bad"}
	if !ok.IsOK() {
		t.Error("expected ok ticket to be OK")
	}
	if fail.IsOK() {
		t.Error("expected error ticket not to be OK")
	}
}

func TestReceiptErrorCode(t *testing.T) {
	r := expox.Receipt{
		Status:  "error",
		Details: json.RawMessage(`{"error":"DeviceNotRegistered"}`),
	}
	if r.ErrorCode() != types.ErrDeviceNotRegistered {
		t.Errorf("ErrorCode() = %q, want %q", r.ErrorCode(), types.ErrDeviceNotRegistered)
	}
	if !r.IsDeviceNotRegistered() {
		t.Error("expected IsDeviceNotRegistered() to be true")
	}
}

func TestReceiptErrorCodeEmpty(t *testing.T) {
	r := expox.Receipt{Status: "ok"}
	if r.ErrorCode() != "" {
		t.Errorf("ErrorCode() = %q, want empty", r.ErrorCode())
	}
}

// --- ErrorCode ---

func TestErrorCodeIsTokenInvalid(t *testing.T) {
	if !types.ErrDeviceNotRegistered.IsTokenInvalid() {
		t.Error("DeviceNotRegistered should be token invalid")
	}
	if !types.ErrInvalidCredentials.IsTokenInvalid() {
		t.Error("InvalidCredentials should be token invalid")
	}
	if types.ErrMessageTooBig.IsTokenInvalid() {
		t.Error("MessageTooBig should not be token invalid")
	}
}

// --- Send with mock server ---

func TestSendSingle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"status": "ok", "id": "ticket-123"},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := client.SendSingle(ctx, expox.Message{
		To:    "ExponentPushToken[test]",
		Title: "Test",
		Body:  "Hello",
		Sound: types.DefaultSound(),
	})
	if err != nil {
		t.Fatalf("SendSingle: %v", err)
	}
	if !result.Success {
		t.Errorf("expected success, got error: %s", result.ErrorMessage)
	}
	if result.TicketID != "ticket-123" {
		t.Errorf("TicketID = %q, want %q", result.TicketID, "ticket-123")
	}
}

func TestSendSingleError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"status": "error", "message": "bad token"},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	result, err := client.SendSingle(context.Background(), expox.Message{To: "bad", Body: "hi"})
	if err != nil {
		t.Fatalf("SendSingle: %v", err)
	}
	if result.Success {
		t.Error("expected failure")
	}
	if result.ErrorMessage != "bad token" {
		t.Errorf("ErrorMessage = %q, want %q", result.ErrorMessage, "bad token")
	}
}

func TestSend429Retry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"status": "ok", "id": "retry-ticket"},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(
		expox.WithHost(srv.URL),
		expox.WithRetryMinTimeout(10*time.Millisecond),
	)
	result, err := client.SendSingle(context.Background(), expox.Message{To: "token", Body: "hi"})
	if err != nil {
		t.Fatalf("SendSingle: %v", err)
	}
	if !result.Success {
		t.Error("expected success after retry")
	}
	if calls.Load() != 3 {
		t.Errorf("expected 3 calls, got %d", calls.Load())
	}
}

// --- GetReceipts ---

func TestGetReceipts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"ticket-1": map[string]any{"status": "ok"},
				"ticket-2": map[string]any{
					"status":  "error",
					"message": "device gone",
					"details": map[string]any{"error": "DeviceNotRegistered"},
				},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	receipts, err := client.GetReceipts(context.Background(), []string{"ticket-1", "ticket-2"})
	if err != nil {
		t.Fatalf("GetReceipts: %v", err)
	}
	if !receipts["ticket-1"].IsOK() {
		t.Error("ticket-1 should be ok")
	}
	if receipts["ticket-2"].IsOK() {
		t.Error("ticket-2 should not be ok")
	}
	if !receipts["ticket-2"].IsDeviceNotRegistered() {
		t.Error("ticket-2 should be DeviceNotRegistered")
	}
}

func TestProcessReceipts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"t1": map[string]any{"status": "ok"},
				"t2": map[string]any{
					"status":  "error",
					"message": "gone",
					"details": map[string]any{"error": "DeviceNotRegistered"},
				},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	results, err := client.ProcessReceipts(context.Background(), []string{"t1", "t2", "t3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if !results[0].Delivered {
		t.Error("t1 should be delivered")
	}
	if !results[1].Failed {
		t.Error("t2 should be failed")
	}
	if results[1].Error != types.ErrDeviceNotRegistered {
		t.Errorf("t2 error = %q, want DeviceNotRegistered", results[1].Error)
	}
}

// --- Limiter ---

func TestNoopLimiter(t *testing.T) {
	l := limiter.Noop{}
	if err := l.Wait(context.Background(), 1000); err != nil {
		t.Fatal(err)
	}
}

func TestLocalLimiter(t *testing.T) {
	l := limiter.NewLocal(1000, 100)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := l.Wait(ctx, 50); err != nil {
		t.Fatal(err)
	}
}

// --- APIError ---

func TestAPIErrorFormat(t *testing.T) {
	e := &types.APIError{StatusCode: 429, Code: "TOO_MANY_REQUESTS", Message: "slow down"}
	got := e.Error()
	want := "expo api [429] TOO_MANY_REQUESTS: slow down"
	if got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}

	e2 := &types.APIError{StatusCode: 500, Message: "internal"}
	if got2 := e2.Error(); got2 != "expo api [500]: internal" {
		t.Errorf("Error() = %q, want %q", got2, "expo api [500]: internal")
	}
}

// --- SendBroadcast ---

func TestSendBroadcast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"status": "ok", "id": "b1"},
				{"status": "ok", "id": "b2"},
				{"status": "ok", "id": "b3"},
			},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	tokens := []string{"token-a", "token-b", "token-c"}
	result, err := client.SendBroadcast(context.Background(), tokens, expox.Message{
		Title: "Broadcast",
		Body:  "Hello all",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.SuccessCount != 3 {
		t.Errorf("SuccessCount = %d, want 3", result.SuccessCount)
	}
}

// --- User-Agent header ---

func TestUserAgentHeader(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"status": "ok", "id": "ua-test"}},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(expox.WithHost(srv.URL))
	client.SendSingle(context.Background(), expox.Message{To: "t", Body: "b"})

	if !strings.HasPrefix(gotUA, "expo-server-sdk-go/") {
		t.Errorf("User-Agent = %q, want prefix expo-server-sdk-go/", gotUA)
	}
}

// --- Retry-After header ---

func TestRetryAfterHeader(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"status": "ok", "id": "ra-test"}},
		})
	}))
	defer srv.Close()

	client := expox.NewClient(
		expox.WithHost(srv.URL),
		expox.WithRetryMinTimeout(10*time.Millisecond),
	)
	start := time.Now()
	result, err := client.SendSingle(context.Background(), expox.Message{To: "t", Body: "b"})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatal(err)
	}
	if !result.Success {
		t.Error("expected success")
	}
	// Retry-After: 1 means 1 second wait
	if elapsed < 900*time.Millisecond {
		t.Errorf("expected ~1s wait from Retry-After, got %v", elapsed)
	}
}

// --- Payload validation ---

func TestValidatePayload(t *testing.T) {
	small := expox.Message{To: "t", Body: "hello"}
	if err := expox.ValidatePayload(small); err != nil {
		t.Errorf("small payload should pass: %v", err)
	}

	big := expox.Message{To: "t", Body: strings.Repeat("x", 5000)}
	if err := expox.ValidatePayload(big); err == nil {
		t.Error("big payload should fail validation")
	}
}

// --- Concurrent batch sending ---

func TestSendConcurrentBatches(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		// Simulate some latency so concurrent requests overlap
		time.Sleep(50 * time.Millisecond)

		var msgs []json.RawMessage
		json.NewDecoder(r.Body).Decode(&msgs)

		tickets := make([]map[string]any, len(msgs))
		for i := range msgs {
			tickets[i] = map[string]any{"status": "ok", "id": fmt.Sprintf("t-%d", i)}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": tickets})
	}))
	defer srv.Close()

	client := expox.NewClient(
		expox.WithHost(srv.URL),
		expox.WithBatchSize(10),
		expox.WithMaxConcurrent(6),
	)

	// 50 messages with batch size 10 = 5 batches, should run concurrently
	msgs := make([]expox.Message, 50)
	for i := range msgs {
		msgs[i] = expox.Message{To: fmt.Sprintf("token-%d", i), Body: "test"}
	}

	start := time.Now()
	result, err := client.Send(context.Background(), msgs)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatal(err)
	}
	if result.SuccessCount != 50 {
		t.Errorf("SuccessCount = %d, want 50", result.SuccessCount)
	}
	if len(result.Results) != 50 {
		t.Errorf("Results len = %d, want 50", len(result.Results))
	}
	// 5 batches * 50ms each = 250ms sequential; concurrent should be ~50-100ms
	if elapsed > 200*time.Millisecond {
		t.Errorf("expected concurrent execution < 200ms, got %v", elapsed)
	}
	if calls.Load() != 5 {
		t.Errorf("expected 5 batch calls, got %d", calls.Load())
	}

	// Verify result ordering is preserved
	for i, r := range result.Results {
		expected := fmt.Sprintf("token-%d", i)
		if r.Token != expected {
			t.Errorf("result[%d].Token = %q, want %q", i, r.Token, expected)
			break
		}
	}
}
