package axonopsClient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetTopic_ServerNotFoundBody_ReturnsNil(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"topic with name: gone not found"}`))
	}))
	defer server.Close()

	topic, err := newTestClient(t, server).GetTopic(context.Background(), "gone", "kcluster")
	if err != nil {
		t.Fatalf("expected no error for a missing topic, got %v", err)
	}
	if topic != nil {
		t.Fatalf("expected nil topic, got %+v", topic)
	}
}

func TestIsTopicNotFound(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"server not-found body", 500, `{"error":"topic with name: t1 not found"}`, true},
		{"other topic named", 500, `{"error":"topic with name: t2 not found"}`, false},
		{"other 500 error", 500, `{"error":"no kafka node available"}`, false},
		{"not json", 500, `topic with name: t1 not found`, false},
		{"different status", 400, `{"error":"topic with name: t1 not found"}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTopicNotFound(tt.status, []byte(tt.body), "t1"); got != tt.want {
				t.Errorf("isTopicNotFound = %v, want %v", got, tt.want)
			}
		})
	}
}
