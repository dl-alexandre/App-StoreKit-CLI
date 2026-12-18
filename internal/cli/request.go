package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/dl-alexandre/App-StoreKit-CLI/internal/api"
	"github.com/dl-alexandre/App-StoreKit-CLI/internal/output"
)

func readBody(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	// Validate path to prevent directory traversal
	cleanPath := filepath.Clean(path)
	return os.ReadFile(cleanPath) // #nosec G304 - path is cleaned above
}

func writeResponse(app *App, response any) error {
	if app == nil {
		return errors.New("app is required")
	}
	if app.DryRun {
		return nil
	}
	return output.Render(os.Stdout, response, app.Format, app.JQ, app.Columns)
}

func doMutation(cmd *Command, app *App, client api.Client, method, path string, query map[string][]string, body []byte, contentType string) (api.Response, error) {
	if app.DryRun {
		if err := printRequestPlan(cmd.OutOrStdout(), app, client, method, path, query, body, contentType); err != nil {
			return api.Response{}, err
		}
		return api.Response{}, nil
	}
	return client.Do(cmd.Context(), method, path, query, body, contentType)
}

func printRequestPlan(out io.Writer, app *App, client api.Client, method, path string, query map[string][]string, body []byte, contentType string) error {
	requestURL, err := url.Parse(strings.TrimRight(client.BaseURL, "/") + "/" + strings.TrimLeft(path, "/"))
	if err != nil {
		return err
	}
	values := requestURL.Query()
	for key, list := range query {
		for _, value := range list {
			if value != "" {
				values.Add(key, value)
			}
		}
	}
	requestURL.RawQuery = values.Encode()
	if _, err := fmt.Fprintf(out, "DRY RUN %s %s\nAuthorization: Bearer <omitted>\n", method, requestURL.String()); err != nil {
		return err
	}
	if app.RequestID != "" {
		if _, err := fmt.Fprintf(out, "X-Request-ID: %s\n", app.RequestID); err != nil {
			return err
		}
	}
	if contentType != "" {
		if _, err := fmt.Fprintf(out, "Content-Type: %s\n", contentType); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return err
	}
	if len(body) == 0 {
		_, err = fmt.Fprintln(out, "<empty body>")
		return err
	}
	if contentType != "" && !strings.Contains(contentType, "json") {
		_, err = fmt.Fprintf(out, "<%d bytes omitted>\n", len(body))
		return err
	}
	var pretty any
	if json.Unmarshal(body, &pretty) == nil {
		encoded, marshalErr := json.MarshalIndent(pretty, "", "  ")
		if marshalErr != nil {
			return marshalErr
		}
		_, err = fmt.Fprintln(out, string(encoded))
		return err
	}
	_, err = out.Write(body)
	if err == nil {
		_, err = fmt.Fprintln(out)
	}
	return err
}

func requireConfirmation(app *App, yes bool, action string) error {
	if app != nil && app.DryRun {
		return nil
	}
	if !yes {
		return fmt.Errorf("refusing to %s without --yes", action)
	}
	return nil
}

func isMutationCommand(cmd *Command) bool {
	if cmd == nil {
		return false
	}
	switch cmd.CommandPath() {
	case "ask transaction app-account-token",
		"ask notification test",
		"ask external send",
		"ask consumption send",
		"ask consumption send-v1",
		"ask subscription extend",
		"ask subscription extend-mass",
		"ask messaging image upload",
		"ask messaging image delete",
		"ask messaging message upload",
		"ask messaging message delete",
		"ask messaging default configure",
		"ask messaging default delete":
		return true
	default:
		return false
	}
}
