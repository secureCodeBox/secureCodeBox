// SPDX-FileCopyrightText: the secureCodeBox authors
//
// SPDX-License-Identifier: Apache-2.0

package hooksdk

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveFindings serves the given findings payload over HTTP, mirroring how the
// file service serves findings to the real (non-stub) file client.
func serveFindings(t *testing.T, payload string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(payload)); err != nil {
			t.Errorf("write findings payload: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func downloadFindings(t *testing.T, url string) ([]Finding, error) {
	t.Helper()
	client := NewFileClient(slog.Default())
	var findings []Finding
	err := client.DownloadJSON(context.Background(), url, &findings)
	return findings, err
}

func TestDownloadJSONRejectsUnknownTopLevelFields(t *testing.T) {
	data, err := json.Marshal(validFinding())
	if err != nil {
		t.Fatal(err)
	}
	// Add a scanner-specific value at the top level instead of inside attributes.
	data = []byte(strings.TrimSuffix(string(data), "}") + `,"port":22}`)
	payload := "[" + string(data) + "]"

	_, err = downloadFindings(t, serveFindings(t, payload))
	if err == nil {
		t.Fatal("accepted unknown top-level field")
	}
	if !strings.Contains(err.Error(), `unknown field "port"`) {
		t.Fatalf("expected error to name the unknown top-level field port, got: %v", err)
	}
}

func TestDownloadJSONAcceptsScannerSpecificAttributes(t *testing.T) {
	// validFinding already keeps its scanner-specific port inside attributes.
	data, err := json.Marshal([]Finding{validFinding()})
	if err != nil {
		t.Fatal(err)
	}

	findings, err := downloadFindings(t, serveFindings(t, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected exactly one finding, got %d", len(findings))
	}
	port, ok := findings[0].Attributes["port"].(float64)
	if !ok || port != 23 {
		t.Fatalf("expected attribute port to survive decoding, got: %v", findings[0].Attributes["port"])
	}
}
