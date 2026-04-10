package types_test

import (
	"encoding/json"
	"testing"

	"github.com/Trashwbin/expo-server-sdk-go/types"
)

// --- Message ---

func TestMessageJSON(t *testing.T) {
	badge := 5
	msg := types.Message{
		To:       "ExponentPushToken[xxx]",
		Title:    "Hello",
		Subtitle: "Sub",
		Body:     "World",
		Sound:    types.DefaultSound(),
		Badge:    &badge,
		Priority: types.PriorityHigh,
		ChannelID: "default",
		InterruptionLevel: types.InterruptionTimeSensitive,
		MutableContent:    true,
		CollapseID:        "group-1",
		Tag:               "promo",
		Icon:              "ic_notification",
		RichContent:       &types.RichContent{Image: "https://example.com/img.png"},
	}

	b, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	json.Unmarshal(b, &decoded)

	if decoded["to"] != "ExponentPushToken[xxx]" {
		t.Errorf("to = %v", decoded["to"])
	}
	if decoded["subtitle"] != "Sub" {
		t.Errorf("subtitle = %v", decoded["subtitle"])
	}
	if decoded["interruptionLevel"] != "time-sensitive" {
		t.Errorf("interruptionLevel = %v", decoded["interruptionLevel"])
	}
	if decoded["mutableContent"] != true {
		t.Errorf("mutableContent = %v", decoded["mutableContent"])
	}
	if decoded["collapseId"] != "group-1" {
		t.Errorf("collapseId = %v", decoded["collapseId"])
	}
	if decoded["tag"] != "promo" {
		t.Errorf("tag = %v", decoded["tag"])
	}
	if decoded["icon"] != "ic_notification" {
		t.Errorf("icon = %v", decoded["icon"])
	}
}

func TestMessageOmitempty(t *testing.T) {
	msg := types.Message{To: "t", Body: "b"}
	b, _ := json.Marshal(msg)
	var decoded map[string]any
	json.Unmarshal(b, &decoded)

	// These should all be omitted
	for _, key := range []string{"subtitle", "sound", "badge", "interruptionLevel", "categoryId", "channelId", "icon", "tag", "collapseId", "richContent"} {
		if _, exists := decoded[key]; exists {
			t.Errorf("expected %q to be omitted, but it's present", key)
		}
	}
}

func TestSetData(t *testing.T) {
	msg := types.Message{To: "t"}
	msg.SetData(map[string]string{"action": "open"})

	var got map[string]string
	json.Unmarshal(msg.Data, &got)
	if got["action"] != "open" {
		t.Errorf("Data.action = %q, want open", got["action"])
	}
}

func TestBroadcastEnvelope(t *testing.T) {
	msg := types.Message{Title: "Hi", Body: "World", Priority: types.PriorityHigh}
	env := types.NewBroadcastEnvelope([]string{"a", "b", "c"}, msg)

	if len(env.To) != 3 {
		t.Errorf("To len = %d, want 3", len(env.To))
	}
	if env.Title != "Hi" {
		t.Errorf("Title = %q", env.Title)
	}
	if env.Priority != types.PriorityHigh {
		t.Errorf("Priority = %q", env.Priority)
	}
}

// --- Ticket ---

func TestTicket(t *testing.T) {
	ok := types.Ticket{Status: "ok", ID: "abc"}
	fail := types.Ticket{Status: "error", Message: "fail"}

	if !ok.IsOK() {
		t.Error("ok ticket should be OK")
	}
	if fail.IsOK() {
		t.Error("error ticket should not be OK")
	}
}

// --- Receipt ---

func TestReceiptOK(t *testing.T) {
	r := types.Receipt{Status: "ok"}
	if !r.IsOK() {
		t.Error("should be OK")
	}
	if r.ErrorCode() != "" {
		t.Errorf("ErrorCode = %q, want empty", r.ErrorCode())
	}
}

func TestReceiptErrors(t *testing.T) {
	tests := []struct {
		detail string
		code   types.ErrorCode
		method string
		check  func(types.Receipt) bool
	}{
		{`{"error":"DeviceNotRegistered"}`, types.ErrDeviceNotRegistered, "IsDeviceNotRegistered", func(r types.Receipt) bool { return r.IsDeviceNotRegistered() }},
		{`{"error":"InvalidCredentials"}`, types.ErrInvalidCredentials, "IsInvalidCredentials", func(r types.Receipt) bool { return r.IsInvalidCredentials() }},
		{`{"error":"MessageTooBig"}`, types.ErrMessageTooBig, "IsMessageTooBig", func(r types.Receipt) bool { return r.IsMessageTooBig() }},
		{`{"error":"MessageRateExceeded"}`, types.ErrMessageRateExceeded, "IsMessageRateExceeded", func(r types.Receipt) bool { return r.IsMessageRateExceeded() }},
	}

	for _, tt := range tests {
		r := types.Receipt{Status: "error", Details: json.RawMessage(tt.detail)}
		if r.ErrorCode() != tt.code {
			t.Errorf("ErrorCode() = %q, want %q", r.ErrorCode(), tt.code)
		}
		if !tt.check(r) {
			t.Errorf("%s() should be true", tt.method)
		}
	}
}

func TestReceiptBadDetails(t *testing.T) {
	r := types.Receipt{Status: "error", Details: json.RawMessage(`invalid json`)}
	if r.ErrorCode() != "" {
		t.Errorf("bad JSON details should return empty ErrorCode, got %q", r.ErrorCode())
	}
}

// --- ErrorCode ---

func TestErrorCodeIsTokenInvalid(t *testing.T) {
	invalid := []types.ErrorCode{types.ErrDeviceNotRegistered, types.ErrInvalidCredentials}
	valid := []types.ErrorCode{types.ErrMessageTooBig, types.ErrMessageRateExceeded, types.ErrProviderError}

	for _, c := range invalid {
		if !c.IsTokenInvalid() {
			t.Errorf("%q should be token invalid", c)
		}
	}
	for _, c := range valid {
		if c.IsTokenInvalid() {
			t.Errorf("%q should not be token invalid", c)
		}
	}
}

// --- APIError ---

func TestAPIErrorWithCode(t *testing.T) {
	e := &types.APIError{StatusCode: 400, Code: "PUSH_TOO_MANY_NOTIFICATIONS", Message: "too many"}
	want := "expo api [400] PUSH_TOO_MANY_NOTIFICATIONS: too many"
	if e.Error() != want {
		t.Errorf("Error() = %q, want %q", e.Error(), want)
	}
}

func TestAPIErrorWithoutCode(t *testing.T) {
	e := &types.APIError{StatusCode: 500, Message: "server error"}
	want := "expo api [500]: server error"
	if e.Error() != want {
		t.Errorf("Error() = %q, want %q", e.Error(), want)
	}
}
