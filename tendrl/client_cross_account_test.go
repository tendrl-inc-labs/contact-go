package tendrl

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Contact accepts only heartbeat, publish, state_new, state_update and
// client_cmd_resp. PublishCrossAccount used to send "cmd", which Contact never
// stored (and now rejects with 400), so every cross-account send was lost.
func TestPublishCrossAccountSendsPublishWithDestination(t *testing.T) {
	allowed := map[string]bool{"heartbeat": true, "publish": true, "state_new": true, "state_update": true, "client_cmd_resp": true}

	var mu sync.Mutex
	var sent []Message
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/entities/messages") {
			w.WriteHeader(http.StatusOK)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var batch []Message
		if err := json.Unmarshal(body, &batch); err != nil {
			t.Errorf("cross-account send is not a JSON batch: %v (%s)", err, body)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		sent = append(sent, batch...)
		mu.Unlock()
		for _, m := range batch {
			if !allowed[m.MsgType] {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"code":400,"content":"No message in the batch was accepted"}`)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"code":200,"content":["id-1"]}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("TENDRL_APP_URL", srv.URL)

	client, err := NewClient(false, "test-key-not-real")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	dest := "123:us_east:entity:target-entity"
	if err := client.PublishCrossAccount(map[string]any{"command": "restart"}, dest, []string{"urgent"}); err != nil {
		t.Fatalf("PublishCrossAccount: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 1 {
		t.Fatalf("expected 1 message sent, got %d", len(sent))
	}
	m := sent[0]
	if m.MsgType != "publish" {
		t.Errorf("msg_type = %q, want publish", m.MsgType)
	}
	if m.Destination != dest {
		t.Errorf("destination = %q, want %q", m.Destination, dest)
	}
	if m.Context == nil || len(m.Context.Tags) != 1 || m.Context.Tags[0] != "urgent" {
		t.Errorf("tags not carried: %+v", m.Context)
	}
}
