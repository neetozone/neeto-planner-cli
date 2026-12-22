package commands

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/neetozone/neeto-planner-cli/internal/config"
)

func runActivitiesList(t *testing.T, args []string, handler http.HandlerFunc) (*bytes.Buffer, error) {
	t.Helper()
	root, out := testAuthenticatedRoot(t)
	t.Setenv(projectEnvVar, "env-project")
	store := &config.Store{}
	store.SetDefaultProject("acme", "saved-project")
	if err := config.Save(configDir, store); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("NEETOPLANNER_BASE_URL", server.URL)

	root.SetArgs(append([]string{"activities", "list"}, args...))
	return out, root.Execute()
}

func TestActivitiesList_UsesSignedInClientAndForwardsFilters(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want url.Values
	}{
		{
			name: "projects and actors with dates, tab, status, and pagination",
			args: []string{"--project", "one", "--project", "two", "--member-email", "Alice+work@example.com",
				"--member-email", "bob@example.com", "--from", "2028-02-01", "--to", "2028-02-29",
				"--kind", "mentions", "--status", "read", "--page", "2", "--page-size", "25"},
			want: url.Values{
				"project_sids[]": {"one", "two"}, "member_emails[]": {"Alice+work@example.com", "bob@example.com"},
				"from_date": {"2028-02-01"}, "to_date": {"2028-02-29"}, "kind": {"mentions"}, "status": {"read"},
				"page": {"2"}, "page_number": {"2"}, "page_size": {"25"},
			},
		},
		{
			name: "task history",
			args: []string{"--task", "42", "--project", "one", "--status", "unread"},
			want: url.Values{"task_handle": {"42"}, "project_sids[]": {"one"}, "status": {"unread"}},
		},
		{
			name: "workspace feed ignores project defaults",
			want: url.Values{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runActivitiesList(t, append([]string{"--json"}, tt.args...), func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/external/v1/activities" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Session-Token") != "test-session-token" {
					t.Error("missing CLI session token")
				}
				if got := r.URL.Query(); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("query = %v, want %v", got, tt.want)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"metadata":{},"activities":[{"id":42}],"pagination":{"total_pages":3}}`))
			})
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Data []struct {
					ID int `json:"id"`
				} `json:"data"`
				Pagination struct {
					TotalPages int `json:"total_pages"`
				} `json:"pagination"`
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Data) != 1 || result.Data[0].ID != 42 || result.Pagination.TotalPages != 3 {
				t.Errorf("unexpected list envelope: %s", out)
			}
		})
	}
}

func TestActivitiesList_RequiresExactlyOneExplicitTaskProject(t *testing.T) {
	for _, projects := range [][]string{nil, {"--project", "one", "--project", "two"}, {"--project", " "}} {
		name := strings.Join(projects, " ")
		if name == "" {
			name = "omitted"
		}
		t.Run(name, func(t *testing.T) {
			out, err := runActivitiesList(t, append([]string{"--task", "42"}, projects...), func(w http.ResponseWriter, r *http.Request) {
				t.Error("invalid task arguments should not send a request")
			})
			if err == nil || !strings.Contains(err.Error(), "--task requires exactly one --project SID") {
				t.Errorf("expected task project error, got %v", err)
			}
			if out.Len() != 0 {
				t.Errorf("unexpected success output: %q", out)
			}
		})
	}
}

func TestActivitiesList_QuietPrintsOnlyActivities(t *testing.T) {
	out, err := runActivitiesList(t, []string{"--quiet"}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"activities":[],"pagination":{"total_pages":0}}`))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "[]" {
		t.Errorf("quiet output = %q, want []", got)
	}
}

func TestActivitiesList_ReturnsAPIValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    url.Values
		message string
	}{
		{
			name:    "invalid tab and status combination",
			args:    []string{"--kind", "completed", "--status", "unread"},
			want:    url.Values{"kind": {"completed"}, "status": {"unread"}},
			message: "kind completed cannot be combined with status unread.",
		},
		{
			name:    "explicit empty filter is not omitted",
			args:    []string{"--member-email="},
			want:    url.Values{"member_emails[]": {""}},
			message: "member_emails must be a non-empty array of non-blank strings.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runActivitiesList(t, tt.args, func(w http.ResponseWriter, r *http.Request) {
				if q := r.URL.Query(); !reflect.DeepEqual(q, tt.want) {
					t.Errorf("query = %v, want %v", q, tt.want)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":"` + tt.message + `"}`))
			})
			if err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Errorf("expected API validation error, got %v", err)
			}
			if out.Len() != 0 {
				t.Errorf("unexpected success output: %q", out)
			}
		})
	}
}
