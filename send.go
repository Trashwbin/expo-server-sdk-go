package expox

import (
	"context"
	"fmt"
	"sync"

	"github.com/Trashwbin/expo-server-sdk-go/types"
)

// batchOutcome holds the result of a single batch send, keyed by chunk index
// to preserve ordering when batches are sent concurrently.
type batchOutcome struct {
	index   int
	results []SendResult
}

// Send sends push notifications in batches concurrently.
// Concurrency is bounded by the Client's connection semaphore (MaxConcurrent).
// Partial batch failures are collected into the result rather than aborting.
func (c *Client) Send(ctx context.Context, messages []Message) (*BatchResult, error) {
	if len(messages) == 0 {
		return &BatchResult{}, nil
	}

	chunks := ChunkMessages(messages, c.batchSize)
	outcomes := make([]batchOutcome, len(chunks))

	var wg sync.WaitGroup
	for i, batch := range chunks {
		wg.Add(1)
		go func(idx int, msgs []Message) {
			defer wg.Done()
			results, err := c.sendBatch(ctx, msgs)
			if err != nil {
				results = make([]SendResult, len(msgs))
				for j, msg := range msgs {
					results[j] = SendResult{
						Token:        msg.To,
						ErrorMessage: err.Error(),
					}
				}
			}
			outcomes[idx] = batchOutcome{index: idx, results: results}
		}(i, batch)
	}
	wg.Wait()

	return aggregateResults(outcomes), nil
}

// SendSingle sends a push notification to a single recipient.
func (c *Client) SendSingle(ctx context.Context, msg Message) (*SendResult, error) {
	result, err := c.Send(ctx, []Message{msg})
	if err != nil {
		return nil, err
	}
	if len(result.Results) == 0 {
		return nil, fmt.Errorf("expox: no result returned")
	}
	return &result.Results[0], nil
}

// SendBroadcast sends the same notification content to many recipients concurrently.
// Tokens are batched and sent using Expo's array-to field for efficiency.
func (c *Client) SendBroadcast(ctx context.Context, tokens []string, msg Message) (*BatchResult, error) {
	if len(tokens) == 0 {
		return &BatchResult{}, nil
	}

	chunks := ChunkReceiptIDs(tokens, c.batchSize)
	outcomes := make([]batchOutcome, len(chunks))

	var wg sync.WaitGroup
	for i, batch := range chunks {
		wg.Add(1)
		go func(idx int, toks []string) {
			defer wg.Done()
			results, err := c.sendBroadcastBatch(ctx, toks, msg)
			if err != nil {
				results = make([]SendResult, len(toks))
				for j, tok := range toks {
					results[j] = SendResult{
						Token:        tok,
						ErrorMessage: err.Error(),
					}
				}
			}
			outcomes[idx] = batchOutcome{index: idx, results: results}
		}(i, batch)
	}
	wg.Wait()

	return aggregateResults(outcomes), nil
}

func aggregateResults(outcomes []batchOutcome) *BatchResult {
	total := 0
	for _, o := range outcomes {
		total += len(o.results)
	}

	result := &BatchResult{Results: make([]SendResult, 0, total)}
	for _, o := range outcomes {
		for _, r := range o.results {
			result.Results = append(result.Results, r)
			if r.Success {
				result.SuccessCount++
			} else {
				result.FailureCount++
			}
		}
	}
	return result
}

func (c *Client) sendBatch(ctx context.Context, messages []Message) ([]SendResult, error) {
	if err := c.limiter.Wait(ctx, len(messages)); err != nil {
		return nil, err
	}
	if err := c.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer c.releaseSem()

	resp, err := c.doRequestWithRetry(ctx, "/push/send", messages)
	if err != nil {
		return nil, err
	}

	tickets, err := decodeResponse[[]Ticket](resp)
	if err != nil {
		return nil, err
	}

	if len(tickets) != len(messages) {
		return nil, fmt.Errorf("expox: response count mismatch: expected %d, got %d", len(messages), len(tickets))
	}

	return ticketsToResults(tickets, func(i int) string { return messages[i].To }), nil
}

func (c *Client) sendBroadcastBatch(ctx context.Context, tokens []string, msg Message) ([]SendResult, error) {
	if err := c.limiter.Wait(ctx, len(tokens)); err != nil {
		return nil, err
	}
	if err := c.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer c.releaseSem()

	envelope := types.NewBroadcastEnvelope(tokens, msg)

	resp, err := c.doRequestWithRetry(ctx, "/push/send", []types.BroadcastEnvelope{envelope})
	if err != nil {
		return nil, err
	}

	tickets, err := decodeResponse[[]Ticket](resp)
	if err != nil {
		return nil, err
	}

	if len(tickets) != len(tokens) {
		return nil, fmt.Errorf("expox: response count mismatch: expected %d, got %d", len(tokens), len(tickets))
	}

	return ticketsToResults(tickets, func(i int) string { return tokens[i] }), nil
}

func ticketsToResults(tickets []Ticket, tokenAt func(int) string) []SendResult {
	results := make([]SendResult, len(tickets))
	for i, t := range tickets {
		results[i] = SendResult{
			Token:   tokenAt(i),
			Success: t.IsOK(),
		}
		if t.IsOK() {
			results[i].TicketID = t.ID
		} else {
			results[i].ErrorMessage = t.Message
		}
	}
	return results
}
