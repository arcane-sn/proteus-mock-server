package realtime

import "encoding/json"

// EventTemplate is a ready-made event payload for the dashboard to offer.
type EventTemplate struct {
	Name  string          `json:"name"`
	Label string          `json:"label"`
	Data  json.RawMessage `json:"data"`
}

// SequenceStep is one event of a sequence, sent DelayMs after the previous one.
type SequenceStep struct {
	Event   string          `json:"event"`
	Data    json.RawMessage `json:"data"`
	DelayMs int             `json:"delay_ms"`
}

// SequenceTemplate is a ready-made list of steps.
type SequenceTemplate struct {
	Name  string         `json:"name"`
	Label string         `json:"label"`
	Steps []SequenceStep `json:"steps"`
}

// Templates is the response of GET /realtime/templates.
type Templates struct {
	Events    []EventTemplate    `json:"events"`
	Sequences []SequenceTemplate `json:"sequences"`
}

func payment(status string, extra string) json.RawMessage {
	s := `{"payment_id":"{{uuid}}","order_id":"ORD-{{timestamp}}","amount":150000,"currency":"IDR",` +
		`"method":"qris","status":"` + status + `"` + extra + `,"updated_at":"{{now}}"}`
	return json.RawMessage(s)
}

// paymentTemplates returns the payment presets (the only domain for now).
func paymentTemplates() Templates {
	pending := payment("pending", `,"expires_at":"{{now}}"`)
	success := payment("success", `,"paid_at":"{{now}}"`)
	failed := payment("failed", `,"failure_code":"insufficient_funds","failure_message":"Insufficient funds"`)
	expired := payment("expired", `,"expired_at":"{{now}}"`)
	refunded := payment("refunded", `,"refund_id":"{{uuid}}","refunded_at":"{{now}}"`)
	return Templates{
		Events: []EventTemplate{
			{Name: "payment.pending", Label: "Payment pending", Data: pending},
			{Name: "payment.success", Label: "Payment success", Data: success},
			{Name: "payment.failed", Label: "Payment failed", Data: failed},
			{Name: "payment.expired", Label: "Payment expired", Data: expired},
			{Name: "payment.refunded", Label: "Payment refunded", Data: refunded},
		},
		Sequences: []SequenceTemplate{
			{Name: "payment.flow.success", Label: "Pending, then success after 3s", Steps: []SequenceStep{
				{Event: "payment.pending", Data: pending, DelayMs: 0},
				{Event: "payment.success", Data: success, DelayMs: 3000},
			}},
			{Name: "payment.flow.failed", Label: "Pending, then failed after 3s", Steps: []SequenceStep{
				{Event: "payment.pending", Data: pending, DelayMs: 0},
				{Event: "payment.failed", Data: failed, DelayMs: 3000},
			}},
		},
	}
}
