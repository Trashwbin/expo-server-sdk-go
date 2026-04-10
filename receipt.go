package expox

import "context"

// GetReceipts fetches push notification delivery receipts by ticket IDs.
// IDs are automatically chunked into batches.
func (c *Client) GetReceipts(ctx context.Context, ticketIDs []string) (map[string]Receipt, error) {
	if len(ticketIDs) == 0 {
		return make(map[string]Receipt), nil
	}

	all := make(map[string]Receipt, len(ticketIDs))

	for _, batch := range ChunkReceiptIDs(ticketIDs, c.receiptBatch) {
		receipts, err := c.getReceiptsBatch(ctx, batch)
		if err != nil {
			return nil, err
		}
		for id, r := range receipts {
			all[id] = r
		}
	}

	return all, nil
}

func (c *Client) getReceiptsBatch(ctx context.Context, ids []string) (map[string]Receipt, error) {
	body := struct {
		IDs []string `json:"ids"`
	}{IDs: ids}

	resp, err := c.doRequestWithRetry(ctx, "/push/getReceipts", body)
	if err != nil {
		return nil, err
	}

	return decodeResponse[map[string]Receipt](resp)
}

// ProcessReceipts fetches receipts and returns structured results.
// Useful for identifying tokens to remove (DeviceNotRegistered) or
// credentials to refresh (InvalidCredentials).
func (c *Client) ProcessReceipts(ctx context.Context, ticketIDs []string) ([]ReceiptResult, error) {
	receipts, err := c.GetReceipts(ctx, ticketIDs)
	if err != nil {
		return nil, err
	}

	results := make([]ReceiptResult, 0, len(ticketIDs))
	for _, id := range ticketIDs {
		receipt, found := receipts[id]
		if !found {
			continue
		}
		r := ReceiptResult{
			TicketID: id,
			Details:  receipt.Details,
		}
		if receipt.IsOK() {
			r.Delivered = true
		} else {
			r.Failed = true
			r.Error = receipt.ErrorCode()
			r.Message = receipt.Message
		}
		results = append(results, r)
	}

	return results, nil
}
