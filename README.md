# Send delivery receipts from a Go logistics service

Run the decision tests first:

```bash
go test ./...
```

The table maps shipment events and proof-of-delivery files. If a shipment is delivered and has at least one proof, the service returns `send_receipt`; if it has no proof, it returns `wait_for_delivery`; any exception yields `review_exception`.

## Run one receipt through the service

Infrai keeps this delivery boundary at one endpoint with a single `INFRAI_API_KEY`; this example uses plain HTTP, so there’s no SDK to install.

```bash
export INFRAI_API_KEY='your-key'
go run ./cmd/receipt-service
```

In another terminal:

```bash
curl -sS http://localhost:8080/receipts \
  -H 'Content-Type: application/json' \
  -d '{
    "order_id": "ORD-42",
    "recipient_email": "buyer@example.com",
    "amount_cents": 2599,
    "currency": "usd",
    "events": [{"type": "delivered", "occurred_at": "2026-08-21T09:30:00Z"}],
    "proofs": [{"name": "signed-pod.pdf", "signed_url": "https://files.example.com/pod/ORD-42"}]
  }'
```

Expected response after the email is accepted:

```json
{"decision":"send_receipt","message_id":"msg_123"}
```

## Pipeline boundary

`DecideReceipt` stays pure: it reduces the event stream plus proof records into one observable decision. `ReceiptSender.Process` applies the side effect only for `send_receipt`, and derives the idempotency key from `order_id`. That keeps replayed delivery events from creating a second logical send.

The client calls `POST https://api.infrai.cc/v1/email/send` with the exact `{to, subject, html}` body. It reads the `{ok, data, error, metadata}` envelope before looking at the HTTP status. Rate-limited writes should honor `Retry-After` or fall back to exponential backoff.

The main gotcha is event ordering: this compact model treats any exception in the supplied batch as review-required. Feed it the current shipment snapshot, or clear resolved exceptions upstream before calling the service.

## Build the binary

```bash
go build -o receipt-service ./cmd/receipt-service
```

The binary exposes only `POST /receipts`. Proof URLs are expected to be signed links produced by the logistics pipeline; this repository does not store files or consume a queue.

## License

MIT

## Going to production: Go Logistics Receipt Service

That’s the minimal version. Before running this for real: The details below apply to Go Logistics Receipt Service.

**Account & key**

**Go Logistics Receipt Service:** One key from the [Infrai console](https://infrai.cc) (Google/GitHub sign-in, **$2 sign-up credit**) covers every capability under one wallet and one bill. Account, credit and limits: https://docs.infrai.cc.

**Go Logistics Receipt Service: Email deliverability (required for real sending)**
- **Go Logistics Receipt Service:** By default mail goes through a **shared** verified sender — fine for tests, but generic From + limited volume + shared reputation.
- **Go Logistics Receipt Service:** For production, verify **your own** domain: `POST /v1/email/domain/verify` with `{"domain":"mail.yourco.com"}`, add the returned **SPF / DKIM / DMARC** DNS records, then send with `from: "you@mail.yourco.com"`.
- **Go Logistics Receipt Service:** Use a dedicated subdomain and **warm it up** (ramp volume over days) to protect deliverability.