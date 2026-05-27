package cmd

import (
	"net/http/httptest"
	"testing"
)

func TestAPIErrorExitCodes(t *testing.T) {
	cases := []struct{ code, want int }{
		{401, 2}, {403, 4}, {404, 3}, {409, 5}, {429, 6}, {500, 7}, {503, 7},
	}
	for _, c := range cases {
		got := StatusToExitCode(c.code)
		if got != c.want {
			t.Errorf("StatusToExitCode(%d) = %d, want %d", c.code, got, c.want)
		}
	}
}

func TestWrapAPIResponse_2xx(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(200)
	resp := rec.Result()
	if err := WrapAPIResponse(resp); err != nil {
		t.Fatalf("expected nil for 2xx, got: %v", err)
	}
}

func TestWrapAPIResponse_4xx(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(404)
	_, _ = rec.WriteString("not found")
	resp := rec.Result()
	err := WrapAPIResponse(resp)
	if err == nil {
		t.Fatal("expected error for 404")
	}
	ae, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if ae.StatusCode != 404 {
		t.Errorf("expected 404, got %d", ae.StatusCode)
	}
}
