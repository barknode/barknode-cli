package cmd

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.StatusCode, e.Body)
}

func StatusToExitCode(statusCode int) int {
	switch {
	case statusCode == 401:
		return 2
	case statusCode == 404:
		return 3
	case statusCode == 403:
		return 4
	case statusCode == 409:
		return 5
	case statusCode == 429:
		return 6
	case statusCode >= 500:
		return 7
	default:
		return 1
	}
}

func WrapAPIResponse(resp *http.Response) error {
	if resp == nil {
		return fmt.Errorf("nil response")
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return &APIError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
}
