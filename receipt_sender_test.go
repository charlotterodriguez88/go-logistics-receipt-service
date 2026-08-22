package receipt

import (
	"context"
	"testing"
	"time"
)

func TestDecideReceipt(t *testing.T) {
	delivered := ShipmentEvent{Type: "delivered", OccurredAt: time.Unix(100, 0)}
	proof := ProofOfDelivery{Name: "signature.pdf", SignedURL: "https://files.example.test/signature.pdf"}
	tests := []struct {
		name   string
		events []ShipmentEvent
		proofs []ProofOfDelivery
		want   Decision
	}{
		{name: "delivered with proof sends", events: []ShipmentEvent{delivered}, proofs: []ProofOfDelivery{proof}, want: DecisionSend},
		{name: "delivered without proof waits", events: []ShipmentEvent{delivered}, want: DecisionWait},
		{name: "in transit waits", events: []ShipmentEvent{{Type: "in_transit"}}, proofs: []ProofOfDelivery{proof}, want: DecisionWait},
		{name: "exception routes to review", events: []ShipmentEvent{delivered, {Type: "exception"}}, proofs: []ProofOfDelivery{proof}, want: DecisionReview},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := ReceiptInput{Events: tt.events, Proofs: tt.proofs}
			if got := DecideReceipt(input); got != tt.want {
				t.Fatalf("DecideReceipt() = %q, want %q", got, tt.want)
			}
		})
	}
}

type recordingMailer struct {
	calls int
	key   string
}

func (m *recordingMailer) Send(_ context.Context, _ EmailRequest, key string) (EmailResult, error) {
	m.calls++
	m.key = key
	return EmailResult{MessageID: "msg_123"}, nil
}

func TestProcessUsesOrderIdempotencyKey(t *testing.T) {
	mail := &recordingMailer{}
	sender := ReceiptSender{Mail: mail}
	input := ReceiptInput{
		OrderID: "ORD-42", RecipientEmail: "ops@example.test", AmountCents: 2599, Currency: "usd",
		Events: []ShipmentEvent{{Type: "delivered"}},
		Proofs: []ProofOfDelivery{{Name: "pod.pdf", SignedURL: "https://files.example.test/pod.pdf"}},
	}
	got, err := sender.Process(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Decision != DecisionSend || got.MessageID != "msg_123" || mail.calls != 1 || mail.key != "receipt:ORD-42" {
		t.Fatalf("unexpected outcome: %#v, calls=%d, key=%q", got, mail.calls, mail.key)
	}
}
