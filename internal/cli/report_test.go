package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/dl-alexandre/App-StoreKit-CLI/internal/api"
)

func TestDecodeJWSPayload(t *testing.T) {
	token := reportTestJWS(`{"transactionId":"tx-1"}`)
	decoded, err := decodeJWSPayload(token)
	if err != nil {
		t.Fatalf("decodeJWSPayload() error = %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(decoded, &payload); err != nil {
		t.Fatalf("decoded payload is invalid JSON: %v", err)
	}
	if payload["transactionId"] != "tx-1" {
		t.Fatalf("transactionId = %v", payload["transactionId"])
	}
	if _, err := decodeJWSPayload("not-a-jws"); err == nil {
		t.Fatal("decodeJWSPayload() accepted malformed JWS")
	}
}

func TestParseSubscriptionSnapshots(t *testing.T) {
	transaction := reportTestJWS(`{"transactionId":"tx-1"}`)
	renewal := reportTestJWS(`{"autoRenewStatus":1}`)
	body, err := json.Marshal(map[string]any{
		"data": []any{map[string]any{
			"subscriptionGroupIdentifier": "group-1",
			"lastTransactions": []any{map[string]any{
				"status":                1,
				"signedTransactionInfo": transaction,
				"signedRenewalInfo":     renewal,
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshots, err := parseSubscriptionSnapshots(body)
	if err != nil {
		t.Fatalf("parseSubscriptionSnapshots() error = %v", err)
	}
	if len(snapshots) != 1 || snapshots[0].SubscriptionGroupIdentifier != "group-1" || snapshots[0].Status != float64(1) {
		t.Fatalf("snapshots = %#v", snapshots)
	}
	if string(snapshots[0].Transaction) != `{"transactionId":"tx-1"}` || string(snapshots[0].Renewal) != `{"autoRenewStatus":1}` {
		t.Fatalf("decoded snapshot = %#v", snapshots[0])
	}
}

func TestCollectSignedTransactions(t *testing.T) {
	token := reportTestJWS(`{"transactionId":"tx-1"}`)
	body, err := json.Marshal(map[string]any{"signedTransactions": []string{token}})
	if err != nil {
		t.Fatal(err)
	}
	transactions, err := collectSignedTransactions(body)
	if err != nil {
		t.Fatalf("collectSignedTransactions() error = %v", err)
	}
	if len(transactions) != 1 || transactions[0].Signed != token || string(transactions[0].Decoded) != `{"transactionId":"tx-1"}` {
		t.Fatalf("transactions = %#v", transactions)
	}
}

func TestTransactionEventsSummarizeDecodedTransactions(t *testing.T) {
	events := transactionEvents([]signedJWS{{Decoded: json.RawMessage(`{"transactionId":"tx-1","productId":"premium","purchaseDate":1700000000000,"environment":"Production"}`)}})
	if len(events) != 1 || events[0].TransactionID != "tx-1" || events[0].ProductID != "premium" || events[0].Environment != "Production" {
		t.Fatalf("events = %#v", events)
	}
}

func TestFetchHistoryPagesPaginatesWithRevision(t *testing.T) {
	first := reportTestJWS(`{"transactionId":"tx-1"}`)
	second := reportTestJWS(`{"transactionId":"tx-2"}`)
	reader := &fakeHistoryReader{responses: map[string]api.Response{
		"":     {Body: []byte(`{"hasMore":true,"revision":"next","signedTransactions":["` + first + `"]}`)},
		"next": {Body: []byte(`{"hasMore":false,"revision":"done","signedTransactions":["` + second + `"]}`)},
	}}
	pages, transactions, err := fetchHistoryPages(context.Background(), reader, "tx-1")
	if err != nil {
		t.Fatalf("fetchHistoryPages() error = %v", err)
	}
	if len(pages) != 2 || len(transactions) != 2 || len(reader.queries) != 2 {
		t.Fatalf("pages = %d, transactions = %d, requests = %d", len(pages), len(transactions), len(reader.queries))
	}
	if reader.queries[1]["revision"][0] != "next" || reader.queries[0]["sort"][0] != "ASCENDING" || reader.queries[1]["sort"][0] != "ASCENDING" {
		t.Fatalf("queries = %#v", reader.queries)
	}
}

type fakeHistoryReader struct {
	responses map[string]api.Response
	queries   []map[string][]string
}

func (f *fakeHistoryReader) Do(_ context.Context, method, path string, query map[string][]string, _ []byte, _ string) (api.Response, error) {
	if method != "GET" || path != "/inApps/v2/history/tx-1" {
		return api.Response{}, fmt.Errorf("unexpected request: %s %s", method, path)
	}
	copyQuery := make(map[string][]string, len(query))
	for key, values := range query {
		copyQuery[key] = append([]string(nil), values...)
	}
	f.queries = append(f.queries, copyQuery)
	revision := ""
	if values := query["revision"]; len(values) > 0 {
		revision = values[0]
	}
	response, ok := f.responses[revision]
	if !ok {
		return api.Response{}, fmt.Errorf("missing revision: %s", revision)
	}
	return response, nil
}

func reportTestJWS(payload string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
}
