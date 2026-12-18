package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dl-alexandre/App-StoreKit-CLI/internal/api"
)

func TestDoMutationDryRunPrintsRequestAndDoesNotSend(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var output bytes.Buffer
	cmd := newCommand()
	cmd.SetOut(&output)
	cmd.SetContext(context.Background())
	app := &App{DryRun: true, RequestID: "trace-123"}
	client := api.Client{BaseURL: server.URL}
	response, err := doMutation(cmd, app, client, http.MethodPut, "/inApps/v1/change", map[string][]string{"locale": {"en US"}}, []byte(`{"enabled":true}`), "application/json")
	if err != nil {
		t.Fatalf("doMutation() error = %v", err)
	}
	if response.Status != 0 || requests != 0 {
		t.Fatalf("response status = %d, requests = %d; want no request", response.Status, requests)
	}
	for _, want := range []string{"DRY RUN PUT " + server.URL + "/inApps/v1/change?locale=en+US", "Authorization: Bearer <omitted>", "X-Request-ID: trace-123", `"enabled": true`} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("dry-run output %q does not contain %q", output.String(), want)
		}
	}
}

func TestRequireConfirmation(t *testing.T) {
	if err := requireConfirmation(&App{}, false, "delete the item"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("requireConfirmation() error = %v; want --yes error", err)
	}
	if err := requireConfirmation(&App{}, true, "delete the item"); err != nil {
		t.Fatalf("requireConfirmation(--yes) error = %v", err)
	}
	if err := requireConfirmation(&App{DryRun: true}, false, "delete the item"); err != nil {
		t.Fatalf("requireConfirmation(--dry-run) error = %v", err)
	}
}

func TestDryRunBulkMutationNeedsNoCredentialsAndShowsPayload(t *testing.T) {
	bodyFile := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(bodyFile, []byte(`{"extendByDays":7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	root := newRootCommand()
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetArgs([]string{"--dry-run", "subscription", "extend-mass", "--body", bodyFile})
	if err := root.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !strings.Contains(output.String(), "DRY RUN POST https://api.storekit.itunes.apple.com/inApps/v1/subscriptions/extend/mass") || !strings.Contains(output.String(), `"extendByDays": 7`) {
		t.Fatalf("dry-run output = %q", output.String())
	}
}
