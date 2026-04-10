# expo-server-sdk-go

[![Go Reference](https://pkg.go.dev/badge/github.com/Trashwbin/expo-server-sdk-go.svg)](https://pkg.go.dev/github.com/Trashwbin/expo-server-sdk-go)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Server-side Go SDK for [Expo Push Notifications](https://docs.expo.dev/push-notifications/overview/).

## Features

- Full Expo Push API coverage (send, broadcast, receipts)
- Concurrent batch sending with configurable parallelism
- Gzip compression (request & response, conditional on payload size)
- 429 rate limit retry with `Retry-After` header support
- Pluggable rate limiting: Noop (default), Local token bucket, Redis distributed
- Payload validation (4KB limit)
- Complete message field support (iOS, Android, shared)

## Install

```bash
go get github.com/Trashwbin/expo-server-sdk-go
```

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "log"

    expox "github.com/Trashwbin/expo-server-sdk-go"
    "github.com/Trashwbin/expo-server-sdk-go/types"
)

func main() {
    client := expox.NewClient(
        expox.WithAccessToken("your-expo-access-token"),
    )

    result, err := client.SendSingle(context.Background(), expox.Message{
        To:    "ExponentPushToken[xxxxxxxxxxxxxxxxxxxxxx]",
        Title: "Hello",
        Body:  "World!",
        Sound: types.DefaultSound(),
    })
    if err != nil {
        log.Fatal(err)
    }

    fmt.Printf("Success: %v, TicketID: %s\n", result.Success, result.TicketID)
}
```

## Usage

### Send to multiple recipients

```go
messages := []expox.Message{
    {To: "ExponentPushToken[aaa]", Title: "Hi", Body: "Message 1"},
    {To: "ExponentPushToken[bbb]", Title: "Hi", Body: "Message 2"},
}

result, err := client.Send(context.Background(), messages)
// result.SuccessCount, result.FailureCount, result.Results
```

### Broadcast (same content, many tokens)

```go
tokens := []string{"ExponentPushToken[aaa]", "ExponentPushToken[bbb]", "ExponentPushToken[ccc]"}

result, err := client.SendBroadcast(context.Background(), tokens, expox.Message{
    Title: "Announcement",
    Body:  "Hello everyone!",
})
```

### Check receipts

```go
// Collect ticket IDs from send results, wait ~15 minutes, then:
receipts, err := client.GetReceipts(context.Background(), ticketIDs)
for id, receipt := range receipts {
    if receipt.IsDeviceNotRegistered() {
        // Remove this token from your database
    }
}

// Or use ProcessReceipts for structured results:
results, err := client.ProcessReceipts(context.Background(), ticketIDs)
for _, r := range results {
    if r.Failed && r.Error.IsTokenInvalid() {
        // Token should be removed
    }
}
```

### Validate payload size

```go
msg := expox.Message{To: token, Title: "Big", Body: largeContent}
if err := expox.ValidatePayload(msg); err != nil {
    // Payload exceeds 4KB
}
```

### Token validation

```go
expox.IsValidPushToken("ExponentPushToken[xxx]") // true
expox.IsValidPushToken("ExpoPushToken[xxx]")      // true
expox.IsValidPushToken("a1234567-89ab-cdef-0123-456789abcdef") // true (UUID)
expox.IsValidPushToken("invalid")                 // false
```

## Rate Limiting

Three built-in modes:

```go
import "github.com/Trashwbin/expo-server-sdk-go/limiter"

// 1. No limit (default)
client := expox.NewClient()

// 2. Local token bucket (single process)
client := expox.NewClient(
    expox.WithLimiter(limiter.NewLocal(600, 100)), // 600/s, burst 100
)

// 3. Distributed Redis limiter (multi-pod)
import redislimiter "github.com/Trashwbin/expo-server-sdk-go/limiter/redis"

client := expox.NewClient(
    expox.WithLimiter(redislimiter.New(redisClient, "", 600, 100)),
)
```

## Client Options

```go
expox.NewClient(
    expox.WithAccessToken("token"),      // Expo access token
    expox.WithHost("https://exp.host"),  // API host
    expox.WithBatchSize(100),            // Messages per batch
    expox.WithMaxConcurrent(6),          // Concurrent HTTP requests
    expox.WithMaxRetries(3),             // 429 retry attempts
    expox.WithRetryMinTimeout(time.Second), // Initial retry backoff
    expox.WithGzipThreshold(1024),       // Gzip if payload > N bytes
    expox.WithLimiter(l),                // Rate limiter
    expox.WithHTTPClient(hc),            // Custom http.Client
)
```

## Uber Fx Integration

```go
import "github.com/Trashwbin/expo-server-sdk-go/expofx"

fx.New(
    fx.Provide(func() expofx.Config {
        return expofx.Config{
            AccessToken: os.Getenv("EXPO_ACCESS_TOKEN"),
            RateLimit:   600,
            Burst:       100,
        }
    }),
    expofx.Module,
)
```

## Package Structure

```
expo-server-sdk-go/
├── expo.go          # Client, options, transport
├── send.go          # Send, SendSingle, SendBroadcast
├── receipt.go       # GetReceipts, ProcessReceipts
├── types/           # Message, Ticket, Receipt, errors
├── limiter/         # Limiter interface, Noop, Local
│   └── redis/       # Distributed Redis limiter
└── expofx/          # Uber Fx integration
```

## License

[MIT](LICENSE)
