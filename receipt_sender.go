package receipt

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"
)

type ShipmentEvent struct {
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
	Detail     string    `json:"detail,omitempty"`
}

type ProofOfDelivery struct {
	Name      string `json:"name"`
	SignedURL string `json:"signed_url"`
}

type ReceiptInput struct {
	OrderID        string            `json:"order_id"`
	RecipientEmail string            `json:"recipient_email"`
	AmountCents    int64             `json:"amount_cents"`
	Currency       string            `json:"currency"`
	Events         []ShipmentEvent   `json:"events"`
	Proofs         []ProofOfDelivery `json:"proofs"`
}

type Decision string

const (
	DecisionSend   Decision = "send_receipt"
	DecisionWait   Decision = "wait_for_delivery"
	DecisionReview Decision = "review_exception"
)

type ReceiptOutcome struct {
	Decision  Decision `json:"decision"`
	MessageID string   `json:"message_id,omitempty"`
}

type MailSender interface {
	Send(context.Context, EmailRequest, string) (EmailResult, error)
}

type ReceiptSender struct{ Mail MailSender }

func DecideReceipt(input ReceiptInput) Decision {
	delivered := false
	for _, event := range input.Events {
		switch event.Type {
		case "exception":
			return DecisionReview
		case "delivered":
			delivered = true
		}
	}
	if delivered && len(input.Proofs) > 0 {
		return DecisionSend
	}
	return DecisionWait
}

func (s ReceiptSender) Process(ctx context.Context, input ReceiptInput) (ReceiptOutcome, error) {
	decision := DecideReceipt(input)
	if decision != DecisionSend {
		return ReceiptOutcome{Decision: decision}, nil
	}
	if strings.TrimSpace(input.OrderID) == "" || strings.TrimSpace(input.RecipientEmail) == "" {
		return ReceiptOutcome{}, fmt.Errorf("order_id and recipient_email are required")
	}
	result, err := s.Mail.Send(ctx, buildReceiptEmail(input), "receipt:"+input.OrderID)
	if err != nil {
		return ReceiptOutcome{}, err
	}
	return ReceiptOutcome{Decision: decision, MessageID: result.MessageID}, nil
}

func buildReceiptEmail(input ReceiptInput) EmailRequest {
	var proofs strings.Builder
	for _, proof := range input.Proofs {
		fmt.Fprintf(&proofs, `<li><a href="%s">%s</a></li>`, html.EscapeString(proof.SignedURL), html.EscapeString(proof.Name))
	}
	amount := fmt.Sprintf("%s %.2f", strings.ToUpper(input.Currency), float64(input.AmountCents)/100)
	body := fmt.Sprintf(`<h1>Delivery receipt</h1><p>Order %s was delivered.</p><p>Total: %s</p><p>Proof of delivery:</p><ul>%s</ul>`, html.EscapeString(input.OrderID), html.EscapeString(amount), proofs.String())
	return EmailRequest{To: input.RecipientEmail, Subject: "Delivery receipt for order " + input.OrderID, HTML: body}
}
