package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// SbomifyClient calls the sbomify v2 REST API with a workspace-bound personal access token.
type SbomifyClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
	userAgent  string
}

// APIError is a non-2xx answer from sbomify.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (apiError *APIError) Error() string {
	return fmt.Sprintf("sbomify %s %s answered %d: %s", apiError.Method, apiError.Path, apiError.StatusCode, apiError.Body)
}

func isNotFound(err error) bool {
	apiError, isAPIError := err.(*APIError)
	return isAPIError && apiError.StatusCode == http.StatusNotFound
}

// sendJSON sends requestBody (if non-nil) as JSON and decodes a JSON answer into responseBody (if non-nil).
func (client *SbomifyClient) sendJSON(ctx context.Context, method, path string, requestBody, responseBody any) error {
	var payload io.Reader
	if requestBody != nil {
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(client.baseURL, "/")+"/api/v2"+path, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Accept", "application/json")
	// Cloudflare in front of app.sbomify.com refuses some default library user agents.
	request.Header.Set("User-Agent", client.userAgent)
	if requestBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &APIError{Method: method, Path: path, StatusCode: response.StatusCode, Body: string(answer)}
	}
	if responseBody == nil || len(answer) == 0 {
		return nil
	}
	return json.Unmarshal(answer, responseBody)
}
