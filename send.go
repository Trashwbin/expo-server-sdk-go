package expox

import (
	"context"
	"fmt"

	"github.com/Trashwbin/expo-server-sdk-go/types"
)

// Send sends push notifications in batches and returns aggregated results.
// Partial batch failures are collected into the result rather than aborting.
func (c *Client) Send(ctx context.Context, messages []Message) (*BatchResult, error) {
	if len(messages) == 0 {
		return &BatchResult{}, nil
	}

	result := &BatchResult{
		Results: make([]SendResult, 0, len(messages)),
	}

	for _, batch := range ChunkMessages(messages, c.batchSize) {
		batchResults, err := c.sendBatch(ctx, batch)
		if err != nil {
			for _, msg := range batch {
				result.Results = append(result.Results, SendResult{
					Token:        msg.To,
					ErrorMessage: err.Error(),
				})
				result.FailureCount++
			}
			continue
		}
		for _, r := range batchResults {
			result.Results = append(result.Results, r)
			if r.Success {
				result.SuccessCount++
			} else {
				result.FailureCount++
			}
		}
	}

	return result, nil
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

// SendBroadcast sends the same notification content to many recipients.
// Tokens are batched and sent using Expo's array-to field for efficiency.
func (c *Client) SendBroadcast(ctx context.Context, tokens []string, msg Message) (*BatchResult, error) {
	if len(tokens) == 0 {
		return &BatchResult{}, nil
	}

	result := &BatchResult{
		Results: make([]SendResult, 0, len(tokens)),
	}

	for _, batch := range ChunkReceiptIDs(tokens, c.batchSize) {
		batchResults, err := c.sendBroadcastBatch(ctx, batch, msg)
		if err != nil {
			for _, token := range batch {
				result.Results = append(result.Results, SendResult{
					Token:        token,
					ErrorMessage: err.Error(),
				})
				result.FailureCount++
			}
			continue
		}
		for _, r := range batchResults {
			result.Results = append(result.Results, r)
			if r.Success {
				result.SuccessCount++
			} else {
				result.FailureCount++
			}
		}
	}

	return result, nil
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
