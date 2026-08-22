package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"

	receipt "github.com/example/logistics-receipt-service"
)

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		log.Fatal("INFRAI_API_KEY is required")
	}
	sender := receipt.ReceiptSender{Mail: receipt.NewEmailClient(key)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /receipts", func(w http.ResponseWriter, r *http.Request) {
		var input receipt.ReceiptInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		outcome, err := sender.Process(r.Context(), input)
		if err != nil {
			var apiErr *receipt.APIError
			if errors.As(err, &apiErr) && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 {
				http.Error(w, apiErr.Error(), apiErr.HTTPStatus)
				return
			}
			http.Error(w, "email delivery failed", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(outcome)
	})
	log.Println("receipt service listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
