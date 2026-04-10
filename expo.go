// Package expox is a Go SDK for the Expo Push Notification Service.
//
// It provides a production-ready client with batching, gzip compression,
// rate limiting, 429 retry with exponential backoff, and receipt polling.
//
// Types live in expox/types, limiters in expox/limiter.
// For convenience, commonly used types are aliased here so callers can
// use expox.Message instead of types.Message.
package expox

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Trashwbin/expo-server-sdk-go/limiter"
	"github.com/Trashwbin/expo-server-sdk-go/types"
)

// ---- Constants ----

const (
	Version = "0.1.0"

	DefaultHost     = "https://exp.host"
	DefaultBasePath = "/--/api/v2"

	DefaultBatchSize        = 100
	DefaultReceiptBatchSize = 300
	DefaultMaxConcurrent    = 6
	DefaultHTTPTimeout      = 30 * time.Second
	DefaultRetryMinTimeout  = 1 * time.Second
	DefaultMaxRetries       = 3
	DefaultGzipThreshold    = 1024

	DefaultRateLimit = 600
	DefaultBurst     = 100

	// MaxPayloadSize is the maximum total notification payload size (bytes).
	MaxPayloadSize = 4096
)

var userAgent = "expo-server-sdk-go/" + Version

// ---- Type aliases for convenience ----

type (
	Message           = types.Message
	Sound             = types.Sound
	RichContent       = types.RichContent
	Priority          = types.Priority
	InterruptionLevel = types.InterruptionLevel
	Ticket            = types.Ticket
	Receipt           = types.Receipt
	SendResult        = types.SendResult
	BatchResult       = types.BatchResult
	ReceiptResult     = types.ReceiptResult
	ErrorCode         = types.ErrorCode
	APIError          = types.APIError
	APIErrorEntry     = types.APIErrorEntry
	Limiter           = limiter.Limiter
)

// Re-export constants and constructors.
var (
	DefaultSound = types.DefaultSound

	ErrDeviceNotRegistered  = types.ErrDeviceNotRegistered
	ErrInvalidCredentials   = types.ErrInvalidCredentials
	ErrMessageTooBig        = types.ErrMessageTooBig
	ErrMessageRateExceeded  = types.ErrMessageRateExceeded
	ErrMismatchSenderId     = types.ErrMismatchSenderId
	ErrInvalidProviderToken = types.ErrInvalidProviderToken
	ErrProviderError        = types.ErrProviderError
)

// ---- Client ----

// Client is an Expo push notification client.
type Client struct {
	host          string
	basePath      string
	accessToken   string
	httpClient    *http.Client
	batchSize     int
	receiptBatch  int
	maxRetries    int
	retryMin      time.Duration
	gzipThreshold int
	limiter       limiter.Limiter
	connSem       chan struct{}
}

// Option configures the Client.
type Option func(*Client)

func WithHost(host string) Option            { return func(c *Client) { c.host = host } }
func WithAccessToken(token string) Option     { return func(c *Client) { c.accessToken = token } }
func WithHTTPClient(hc *http.Client) Option   { return func(c *Client) { c.httpClient = hc } }
func WithMaxRetries(n int) Option             { return func(c *Client) { c.maxRetries = n } }
func WithRetryMinTimeout(d time.Duration) Option { return func(c *Client) { c.retryMin = d } }
func WithGzipThreshold(n int) Option          { return func(c *Client) { c.gzipThreshold = n } }
func WithLimiter(l limiter.Limiter) Option    { return func(c *Client) { c.limiter = l } }

func WithBatchSize(size int) Option {
	return func(c *Client) {
		if size > 0 {
			c.batchSize = size
		}
	}
}

func WithReceiptBatchSize(size int) Option {
	return func(c *Client) {
		if size > 0 {
			c.receiptBatch = size
		}
	}
}

func WithMaxConcurrent(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.connSem = make(chan struct{}, n)
		}
	}
}

// NewClient creates a new Expo push notification client.
func NewClient(opts ...Option) *Client {
	c := &Client{
		host:          DefaultHost,
		basePath:      DefaultBasePath,
		httpClient:    &http.Client{Timeout: DefaultHTTPTimeout},
		batchSize:     DefaultBatchSize,
		receiptBatch:  DefaultReceiptBatchSize,
		maxRetries:    DefaultMaxRetries,
		retryMin:      DefaultRetryMinTimeout,
		gzipThreshold: DefaultGzipThreshold,
		limiter:       limiter.Noop{},
		connSem:       make(chan struct{}, DefaultMaxConcurrent),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ---- Token validation ----

var uuidRe = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

// IsValidPushToken checks whether the token is a valid Expo push token.
func IsValidPushToken(token string) bool {
	if token == "" {
		return false
	}
	if (strings.HasPrefix(token, "ExponentPushToken[") || strings.HasPrefix(token, "ExpoPushToken[")) &&
		strings.HasSuffix(token, "]") {
		return true
	}
	return uuidRe.MatchString(token)
}

// ---- Chunking helpers ----

// ChunkMessages splits messages into chunks of at most size n.
func ChunkMessages(msgs []Message, n int) [][]Message {
	if n <= 0 {
		n = DefaultBatchSize
	}
	return chunk(msgs, n)
}

// ChunkReceiptIDs splits receipt IDs into chunks of at most size n.
func ChunkReceiptIDs(ids []string, n int) [][]string {
	if n <= 0 {
		n = DefaultReceiptBatchSize
	}
	return chunk(ids, n)
}

func chunk[T any](items []T, size int) [][]T {
	var chunks [][]T
	for i := 0; i < len(items); i += size {
		end := i + size
		if end > len(items) {
			end = len(items)
		}
		chunks = append(chunks, items[i:end])
	}
	return chunks
}

// ---- HTTP transport (internal) ----

func (c *Client) url(path string) string {
	return fmt.Sprintf("%s%s%s", c.host, c.basePath, path)
}

func (c *Client) doRequest(ctx context.Context, path string, body any) (*http.Response, error) {
	jsonBytes, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	var reqBody io.Reader = bytes.NewReader(jsonBytes)
	contentEncoding := ""
	if c.gzipThreshold > 0 && len(jsonBytes) > c.gzipThreshold {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		if _, err := gz.Write(jsonBytes); err != nil {
			return nil, err
		}
		if err := gz.Close(); err != nil {
			return nil, err
		}
		reqBody = &buf
		contentEncoding = "gzip"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(path), reqBody)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", userAgent)
	if contentEncoding != "" {
		req.Header.Set("Content-Encoding", contentEncoding)
	}
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}

	if strings.Contains(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body = &gzipReadCloser{reader: gz, body: resp.Body}
	}

	return resp, nil
}

func (c *Client) doRequestWithRetry(ctx context.Context, path string, body any) (*http.Response, error) {
	var resp *http.Response
	var err error

	for attempt := 0; ; attempt++ {
		resp, err = c.doRequest(ctx, path, body)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			break
		}
		resp.Body.Close()
		if attempt >= c.maxRetries {
			return nil, &types.APIError{
				StatusCode: resp.StatusCode,
				Message:    fmt.Sprintf("rate limited after %d retries", c.maxRetries),
			}
		}
		backoff := parseRetryAfter(resp.Header.Get("Retry-After"), c.retryMin<<time.Duration(attempt))
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return nil, ctx.Err()
		case <-timer.C:
		}
	}

	return resp, nil
}

func decodeResponse[T any](resp *http.Response) (T, error) {
	var zero T
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		apiErr := &types.APIError{StatusCode: resp.StatusCode}
		var raw types.APIResponse[json.RawMessage]
		if json.Unmarshal(bodyBytes, &raw) == nil && len(raw.Errors) > 0 {
			apiErr.Code = raw.Errors[0].Code
			apiErr.Message = raw.Errors[0].Message
			apiErr.Errors = raw.Errors
		} else {
			apiErr.Message = string(bodyBytes)
		}
		return zero, apiErr
	}

	var result types.APIResponse[T]
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return zero, fmt.Errorf("expox: decode response: %w", err)
	}
	if len(result.Errors) > 0 {
		return zero, &types.APIError{
			StatusCode: resp.StatusCode,
			Code:       result.Errors[0].Code,
			Message:    result.Errors[0].Message,
			Errors:     result.Errors,
		}
	}

	return result.Data, nil
}

// parseRetryAfter parses the Retry-After header value.
// Supports both delay-seconds ("2") and HTTP-date formats.
// Falls back to fallback if the header is empty or unparseable.
func parseRetryAfter(header string, fallback time.Duration) time.Duration {
	if header == "" {
		return fallback
	}
	if secs, err := strconv.Atoi(header); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(header); err == nil {
		d := time.Until(t)
		if d > 0 {
			return d
		}
	}
	return fallback
}

// ValidatePayload checks that a message's JSON payload does not exceed MaxPayloadSize.
func ValidatePayload(msg Message) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(b) > MaxPayloadSize {
		return fmt.Errorf("expox: payload size %d exceeds max %d bytes", len(b), MaxPayloadSize)
	}
	return nil
}

func (c *Client) acquireSem(ctx context.Context) error {
	select {
	case c.connSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) releaseSem() { <-c.connSem }

type gzipReadCloser struct {
	reader *gzip.Reader
	body   io.Closer
}

func (g *gzipReadCloser) Read(p []byte) (int, error) { return g.reader.Read(p) }
func (g *gzipReadCloser) Close() error {
	readerErr := g.reader.Close()
	bodyErr := g.body.Close()
	if readerErr != nil {
		return readerErr
	}
	return bodyErr
}
