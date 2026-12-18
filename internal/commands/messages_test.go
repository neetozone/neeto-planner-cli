package commands

import (
	json "encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const messageResponse = `{"sid":"message-sid","title":"News","body":"<p>Hi</p>"}`

func TestMessages_SendTheExpectedRequests(t *testing.T) {
	bodyFile := filepath.Join(t.TempDir(), "body.html")
	if err := os.WriteFile(bodyFile, []byte("<p>From file</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		command  string
		args     []string
		method   string
		path     string
		query    string
		payload  string
		response string
	}{
		{"list", "list", []string{"--board", "board-sid", "--page", "2"}, http.MethodGet, "", "message_board_sid=board-sid", "", `{"messages":[` + messageResponse + `]}`},
		{"show", "show", []string{"message-sid"}, http.MethodGet, "/message-sid", "", "", messageResponse},
		{"create", "create", []string{"News", "--body", "<p>Hi</p>", "--board", "board-sid"}, http.MethodPost, "", "", `{"message":{"title":"News","body":"<p>Hi</p>","message_board_sid":"board-sid"}}`, messageResponse},
		{"create from a file", "create", []string{"News", "--body-file", bodyFile}, http.MethodPost, "", "", `{"message":{"title":"News","body":"<p>From file</p>"}}`, messageResponse},
		{"create from standard input", "create", []string{"News", "--body-file", "-"}, http.MethodPost, "", "", `{"message":{"title":"News","body":"<p>From stdin</p>"}}`, messageResponse},
		{"update the title only", "update", []string{"message-sid", "--title", "Renamed"}, http.MethodPut, "/message-sid", "", `{"message":{"title":"Renamed"}}`, messageResponse},
		{"update the body from a file", "update", []string{"message-sid", "--body-file", bodyFile, "--updated-at", "2026-12-18T07:17:57.430Z"}, http.MethodPut, "/message-sid", "", `{"message":{"body":"<p>From file</p>","updated_at":"2026-12-18T07:17:57.430Z"}}`, messageResponse},
		{"list comments", "comments", []string{"list", "message-sid"}, http.MethodGet, "/message-sid/comments", "", "", `{"comments":[{"id":"comment-id","content":"Nice"}]}`},
		{"create a comment", "comments", []string{"create", "message-sid", "Nice"}, http.MethodPost, "/message-sid/comments", "", `{"comment":{"content":"Nice"}}`, `{"id":"comment-id","content":"Nice"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			root, out := testResourceCommand(t, "messages", tt.command, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.Method != tt.method || r.URL.Path != "/api/external/v1/projects/project-sid/messages"+tt.path {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if !strings.Contains(r.URL.RawQuery, tt.query) {
					t.Errorf("query = %q, want it to contain %q", r.URL.RawQuery, tt.query)
				}
				if tt.payload != "" {
					var got, want any
					if err := json.UnmarshalRead(r.Body, &got); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal([]byte(tt.payload), &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("payload = %#v, want %#v", got, want)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.response))
			})
			root.SetIn(strings.NewReader("<p>From stdin</p>"))
			root.SetArgs(append(append([]string{"messages", tt.command}, tt.args...), "--project", "project-sid", "--json"))
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			if requests != 1 {
				t.Errorf("requests = %d, want 1", requests)
			}
			if !strings.Contains(out.String(), "message-sid") {
				t.Errorf("unexpected output: %q", out.String())
			}
		})
	}
}

func TestMessages_RejectInvalidArgumentsBeforeRequest(t *testing.T) {
	tests := []struct {
		command   string
		args      []string
		wantError string
	}{
		{"create", []string{"News"}, "at least one of the flags in the group [body body-file] is required"},
		{"create", []string{"News", "--body", "Hi", "--body-file", "notes.html"}, "none of the others can be"},
		{"create", []string{"News", "--body-file", "missing.html"}, "Could not read the body"},
		{"create", []string{"News", "--body-file", ""}, "--body-file needs a file path"},
		{"update", []string{"message-sid"}, "No fields to update"},
		{"update", []string{"message-sid", "--body-file", ""}, "--body-file needs a file path"},
		{"update", []string{"message-sid", "--body", "Hi"}, "Pass --updated-at"},
	}
	for _, tt := range tests {
		t.Run(tt.command+" "+strings.Join(tt.args, " "), func(t *testing.T) {
			root, _ := testResourceCommand(t, "messages", tt.command, func(w http.ResponseWriter, r *http.Request) {
				t.Error("invalid arguments should not send a request")
			})
			root.SetArgs(append(append([]string{"messages", tt.command}, tt.args...), "--project", "project-sid"))
			if err := root.Execute(); err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Errorf("expected error containing %q, got %v", tt.wantError, err)
			}
		})
	}
}
