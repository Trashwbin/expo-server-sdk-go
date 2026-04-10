package types

import "encoding/json"

// Priority defines the push notification delivery priority.
type Priority string

const (
	PriorityDefault Priority = "default"
	PriorityNormal  Priority = "normal"
	PriorityHigh    Priority = "high"
)

// InterruptionLevel controls how iOS 15+ displays the notification.
type InterruptionLevel string

const (
	InterruptionActive        InterruptionLevel = "active"
	InterruptionCritical      InterruptionLevel = "critical"
	InterruptionPassive       InterruptionLevel = "passive"
	InterruptionTimeSensitive InterruptionLevel = "time-sensitive"
)

// Message represents an Expo push notification.
// Field names and semantics match the official Expo Push API.
type Message struct {
	To   string          `json:"to"`
	Data json.RawMessage `json:"data,omitempty"`

	// Content
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Body     string `json:"body,omitempty"`

	// Delivery
	TTL        int      `json:"ttl,omitempty"`
	Expiration int64    `json:"expiration,omitempty"`
	Priority   Priority `json:"priority,omitempty"`

	// iOS
	Sound             *Sound            `json:"sound,omitempty"`
	Badge             *int              `json:"badge,omitempty"`
	InterruptionLevel InterruptionLevel `json:"interruptionLevel,omitempty"`
	CategoryID        string            `json:"categoryId,omitempty"`
	MutableContent    bool              `json:"mutableContent,omitempty"`
	ContentAvailable  bool              `json:"_contentAvailable,omitempty"`

	// Android
	ChannelID string `json:"channelId,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Tag       string `json:"tag,omitempty"`

	// Shared
	CollapseID  string       `json:"collapseId,omitempty"`
	RichContent *RichContent `json:"richContent,omitempty"`
}

// Sound configures the notification sound.
type Sound struct {
	Critical bool    `json:"critical,omitempty"`
	Name     string  `json:"name,omitempty"`
	Volume   float64 `json:"volume,omitempty"`
}

// DefaultSound returns a Sound that plays the default system notification sound.
func DefaultSound() *Sound {
	return &Sound{Name: "default"}
}

// RichContent contains rich media for the notification.
type RichContent struct {
	Image string `json:"image,omitempty"`
}

// SetData is a convenience method to set Data from any JSON-serializable value.
func (m *Message) SetData(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	m.Data = b
	return nil
}

// BroadcastEnvelope wraps a Message with a []string To field for the
// Expo broadcast API (same content to multiple recipients).
type BroadcastEnvelope struct {
	To   []string        `json:"to"`
	Data json.RawMessage `json:"data,omitempty"`

	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Body     string `json:"body,omitempty"`

	TTL        int      `json:"ttl,omitempty"`
	Expiration int64    `json:"expiration,omitempty"`
	Priority   Priority `json:"priority,omitempty"`

	Sound             *Sound            `json:"sound,omitempty"`
	Badge             *int              `json:"badge,omitempty"`
	InterruptionLevel InterruptionLevel `json:"interruptionLevel,omitempty"`
	CategoryID        string            `json:"categoryId,omitempty"`
	MutableContent    bool              `json:"mutableContent,omitempty"`
	ContentAvailable  bool              `json:"_contentAvailable,omitempty"`

	ChannelID string `json:"channelId,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Tag       string `json:"tag,omitempty"`

	CollapseID  string       `json:"collapseId,omitempty"`
	RichContent *RichContent `json:"richContent,omitempty"`
}

// NewBroadcastEnvelope creates a BroadcastEnvelope from a Message and token list.
func NewBroadcastEnvelope(tokens []string, m Message) BroadcastEnvelope {
	return BroadcastEnvelope{
		To:                tokens,
		Data:              m.Data,
		Title:             m.Title,
		Subtitle:          m.Subtitle,
		Body:              m.Body,
		TTL:               m.TTL,
		Expiration:        m.Expiration,
		Priority:          m.Priority,
		Sound:             m.Sound,
		Badge:             m.Badge,
		InterruptionLevel: m.InterruptionLevel,
		CategoryID:        m.CategoryID,
		MutableContent:    m.MutableContent,
		ContentAvailable:  m.ContentAvailable,
		ChannelID:         m.ChannelID,
		Icon:              m.Icon,
		Tag:               m.Tag,
		CollapseID:        m.CollapseID,
		RichContent:       m.RichContent,
	}
}
