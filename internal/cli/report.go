package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/dl-alexandre/App-StoreKit-CLI/internal/api"
)

func newTransactionInvestigateCommand() *Command {
	var transactionID string
	cmd := &Command{
		Use:   "investigate",
		Short: "Combine transaction info, full history, and refund history",
		RunE: func(cmd *Command, args []string) error {
			if strings.TrimSpace(transactionID) == "" {
				return errors.New("transaction-id is required")
			}
			app, err := appOrExit(cmd)
			if err != nil {
				return err
			}
			id := url.PathEscape(transactionID)
			info, err := app.Client.Do(cmd.Context(), "GET", "/inApps/v1/transactions/"+id, nil, nil, "")
			if err != nil {
				return err
			}
			infoDecoded, err := decodeResponseJWS(info.Body, "signedTransactionInfo")
			if err != nil {
				return err
			}
			historyPages, historyTransactions, err := fetchHistoryPages(cmd.Context(), app.Client, id)
			if err != nil {
				return err
			}
			refunds, err := app.Client.Do(cmd.Context(), "GET", "/inApps/v2/refund/lookup/"+id, nil, nil, "")
			if err != nil {
				return err
			}
			refundTransactions, err := collectSignedTransactions(refunds.Body)
			if err != nil {
				return err
			}
			return writeResponse(app, transactionInvestigationReport{
				TransactionID:          transactionID,
				SignatureVerification:  "not-performed",
				TransactionInfo:        json.RawMessage(info.Body),
				TransactionInfoDecoded: infoDecoded,
				HistoryPages:           historyPages,
				HistoryTransactions:    historyTransactions,
				Events:                 transactionEvents(historyTransactions),
				RefundHistory:          json.RawMessage(refunds.Body),
				RefundTransactions:     refundTransactions,
			})
		},
	}
	cmd.Flags().StringVar(&transactionID, "transaction-id", "", "transaction ID, original transaction ID, or app transaction ID")
	return cmd
}

func newSubscriptionReportCommand() *Command {
	var transactionID string
	cmd := &Command{
		Use:   "report",
		Short: "Report current subscription status and transaction lifecycle",
		RunE: func(cmd *Command, args []string) error {
			if strings.TrimSpace(transactionID) == "" {
				return errors.New("transaction-id is required")
			}
			app, err := appOrExit(cmd)
			if err != nil {
				return err
			}
			id := url.PathEscape(transactionID)
			status, err := app.Client.Do(cmd.Context(), "GET", "/inApps/v1/subscriptions/"+id, nil, nil, "")
			if err != nil {
				return err
			}
			snapshots, err := parseSubscriptionSnapshots(status.Body)
			if err != nil {
				return err
			}
			historyPages, historyTransactions, err := fetchHistoryPages(cmd.Context(), app.Client, id)
			if err != nil {
				return err
			}
			return writeResponse(app, subscriptionLifecycleReport{
				TransactionID:         transactionID,
				SignatureVerification: "not-performed",
				StatusResponse:        json.RawMessage(status.Body),
				Subscriptions:         snapshots,
				HistoryPages:          historyPages,
				HistoryTransactions:   historyTransactions,
				Events:                transactionEvents(historyTransactions),
			})
		},
	}
	cmd.Flags().StringVar(&transactionID, "transaction-id", "", "transaction ID, original transaction ID, or app transaction ID")
	return cmd
}

type transactionInvestigationReport struct {
	TransactionID          string             `json:"transactionId"`
	SignatureVerification  string             `json:"signatureVerification"`
	TransactionInfo        json.RawMessage    `json:"transactionInfo"`
	TransactionInfoDecoded json.RawMessage    `json:"transactionInfoDecoded,omitempty"`
	HistoryPages           []json.RawMessage  `json:"historyPages"`
	HistoryTransactions    []signedJWS        `json:"historyTransactions"`
	Events                 []transactionEvent `json:"events"`
	RefundHistory          json.RawMessage    `json:"refundHistory"`
	RefundTransactions     []signedJWS        `json:"refundTransactions"`
}

type subscriptionLifecycleReport struct {
	TransactionID         string              `json:"transactionId"`
	SignatureVerification string              `json:"signatureVerification"`
	StatusResponse        json.RawMessage     `json:"statusResponse"`
	Subscriptions         []subscriptionEntry `json:"subscriptions"`
	HistoryPages          []json.RawMessage   `json:"historyPages"`
	HistoryTransactions   []signedJWS         `json:"historyTransactions"`
	Events                []transactionEvent  `json:"events"`
}

type transactionEvent struct {
	TransactionID         any `json:"transactionId,omitempty"`
	OriginalTransactionID any `json:"originalTransactionId,omitempty"`
	ProductID             any `json:"productId,omitempty"`
	Type                  any `json:"type,omitempty"`
	ProductType           any `json:"productType,omitempty"`
	PurchaseDate          any `json:"purchaseDate,omitempty"`
	ExpiresDate           any `json:"expiresDate,omitempty"`
	RevocationDate        any `json:"revocationDate,omitempty"`
	IsUpgraded            any `json:"isUpgraded,omitempty"`
	TransactionReason     any `json:"transactionReason,omitempty"`
	Environment           any `json:"environment,omitempty"`
}

type subscriptionEntry struct {
	SubscriptionGroupIdentifier string          `json:"subscriptionGroupIdentifier,omitempty"`
	Status                      any             `json:"status,omitempty"`
	SignedTransactionInfo       string          `json:"signedTransactionInfo,omitempty"`
	Transaction                 json.RawMessage `json:"transaction,omitempty"`
	SignedRenewalInfo           string          `json:"signedRenewalInfo,omitempty"`
	Renewal                     json.RawMessage `json:"renewal,omitempty"`
}

type signedJWS struct {
	Signed  string          `json:"signed"`
	Decoded json.RawMessage `json:"decoded,omitempty"`
}

type historyReader interface {
	Do(context.Context, string, string, map[string][]string, []byte, string) (api.Response, error)
}

func fetchHistoryPages(ctx context.Context, client historyReader, id string) ([]json.RawMessage, []signedJWS, error) {
	const maxPages = 10000
	path := "/inApps/v2/history/" + id
	query := map[string][]string{"sort": {"ASCENDING"}}
	seenRevisions := map[string]struct{}{}
	var pages []json.RawMessage
	var transactions []signedJWS
	for page := 0; page < maxPages; page++ {
		response, err := client.Do(ctx, "GET", path, query, nil, "")
		if err != nil {
			return nil, nil, err
		}
		var data map[string]any
		if err := json.Unmarshal(response.Body, &data); err != nil {
			return nil, nil, fmt.Errorf("decode transaction history response: %w", err)
		}
		pages = append(pages, append(json.RawMessage(nil), response.Body...))
		pageTransactions, err := collectSignedTransactions(response.Body)
		if err != nil {
			return nil, nil, err
		}
		transactions = append(transactions, pageTransactions...)
		if more, _ := data["hasMore"].(bool); !more {
			return pages, transactions, nil
		}
		revision, _ := data["revision"].(string)
		if revision == "" {
			return nil, nil, errors.New("transaction history hasMore is true but revision is missing")
		}
		if _, exists := seenRevisions[revision]; exists {
			return nil, nil, errors.New("transaction history returned a repeated revision token")
		}
		seenRevisions[revision] = struct{}{}
		query["revision"] = []string{revision}
	}
	return nil, nil, fmt.Errorf("transaction history exceeded %d pages", maxPages)
}

func collectSignedTransactions(body []byte) ([]signedJWS, error) {
	var response map[string]any
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode signed transaction response: %w", err)
	}
	values, _ := response["signedTransactions"].([]any)
	transactions := make([]signedJWS, 0, len(values))
	for _, value := range values {
		signed, ok := value.(string)
		if !ok {
			return nil, errors.New("signedTransactions contains a non-string value")
		}
		decoded, err := decodeJWSPayload(signed)
		if err != nil {
			return nil, fmt.Errorf("decode signed transaction payload: %w", err)
		}
		transactions = append(transactions, signedJWS{Signed: signed, Decoded: decoded})
	}
	return transactions, nil
}

func decodeResponseJWS(body []byte, field string) (json.RawMessage, error) {
	var response map[string]any
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode Apple response: %w", err)
	}
	signed, _ := response[field].(string)
	if signed == "" {
		return nil, nil
	}
	decoded, err := decodeJWSPayload(signed)
	if err != nil {
		return nil, fmt.Errorf("decode %s payload: %w", field, err)
	}
	return decoded, nil
}

func parseSubscriptionSnapshots(body []byte) ([]subscriptionEntry, error) {
	var response map[string]any
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode subscription status response: %w", err)
	}
	data, _ := response["data"].([]any)
	var snapshots []subscriptionEntry
	for _, item := range data {
		group, ok := item.(map[string]any)
		if !ok {
			continue
		}
		groupID, _ := group["subscriptionGroupIdentifier"].(string)
		entries, _ := group["lastTransactions"].([]any)
		for _, value := range entries {
			last, ok := value.(map[string]any)
			if !ok {
				continue
			}
			snapshot := subscriptionEntry{SubscriptionGroupIdentifier: groupID, Status: last["status"]}
			if signed, ok := last["signedTransactionInfo"].(string); ok {
				decoded, err := decodeJWSPayload(signed)
				if err != nil {
					return nil, fmt.Errorf("decode subscription transaction: %w", err)
				}
				snapshot.SignedTransactionInfo = signed
				snapshot.Transaction = decoded
			}
			if signed, ok := last["signedRenewalInfo"].(string); ok {
				decoded, err := decodeJWSPayload(signed)
				if err != nil {
					return nil, fmt.Errorf("decode subscription renewal: %w", err)
				}
				snapshot.SignedRenewalInfo = signed
				snapshot.Renewal = decoded
			}
			snapshots = append(snapshots, snapshot)
		}
	}
	return snapshots, nil
}

func transactionEvents(transactions []signedJWS) []transactionEvent {
	events := make([]transactionEvent, 0, len(transactions))
	for _, transaction := range transactions {
		var payload map[string]any
		if json.Unmarshal(transaction.Decoded, &payload) != nil {
			continue
		}
		events = append(events, transactionEvent{
			TransactionID:         payload["transactionId"],
			OriginalTransactionID: payload["originalTransactionId"],
			ProductID:             payload["productId"],
			Type:                  payload["type"],
			ProductType:           payload["productType"],
			PurchaseDate:          payload["purchaseDate"],
			ExpiresDate:           payload["expiresDate"],
			RevocationDate:        payload["revocationDate"],
			IsUpgraded:            payload["isUpgraded"],
			TransactionReason:     payload["transactionReason"],
			Environment:           payload["environment"],
		})
	}
	return events
}

// decodeJWSPayload decodes the payload segment for inspection; it does not verify the JWS signature.
func decodeJWSPayload(token string) (json.RawMessage, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("signed payload is not a compact JWS")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode JWS payload: %w", err)
	}
	if !json.Valid(payload) {
		return nil, errors.New("JWS payload is not valid JSON")
	}
	return json.RawMessage(payload), nil
}
