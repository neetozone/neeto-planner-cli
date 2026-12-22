package commands

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/neetozone/neeto-planner-cli/internal/config"
	"github.com/spf13/cobra"
)

func runActivitiesList(t *testing.T, args []string, handler http.HandlerFunc) (*bytes.Buffer, error) {
	t.Helper()
	root, out := testActivitiesList(t, args, handler)
	return out, root.Execute()
}

func testActivitiesList(t *testing.T, args []string, handler http.HandlerFunc) (*cobra.Command, *bytes.Buffer) {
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
	return root, out
}

const activityTableResponse = `{"activities":[
	{"id":"event-1","kind":"general","created_at":"2026-12-22T18:49:10.683058Z","actor":{"name":"Avery Chan"},
	 "action":"activities.task.updated.completed","completion_change":"reopened","target":{"type":"task","handle":42,"name":"Ship the CLI"}},
	{"id":"event-2","kind":"general","created_at":"2026-12-22T19:00:00+01:00","actor":{"name":"Blake"},
	 "action":"activities.message.created","target":{"type":"message","name":"Launch notes"}},
	{"id":"event-3","kind":"general","created_at":"2026-12-22T12:30:00Z","actor":null,
	 "action":"activities.task.created","target":null},
	{"id":"event-4","kind":"general","created_at":"2026-12-22T12:00:00Z","actor":{"name":"An unusually long actor name"},
	 "action":"activities.task.updated.custom_field","target":{"type":"task","handle":211,"name":"A task name much longer than the table cell"}},
	{"id":"event-5","kind":"general","action":"activities.pull_request",
	 "target":{"type":"task","handle":12,"name":"Publish"},"details":{"pull_request":{"state":"opened"}}},
	{"id":"event-6","kind":"general","action":"activities.pull_request",
	 "target":{"type":"task","handle":12,"name":"Publish"},"details":{"pull_request":{"state":"merged"}}},
	{"id":"event-7","kind":"general","action":"activities.pull_request",
	 "target":{"type":"task","handle":12,"name":"Publish"},"details":{"pull_request":{"state":"reopened"}}},
	{"id":"event-8","kind":"general","action":"activities.pull_request","target":null,"details":null}
],"pagination":{"page":1,"total_pages":1,"total_count":8,"page_size":100,"page_size_capped":true}}`

func TestActivitiesList_DefaultTable(t *testing.T) {
	const terminalMode = "NEETOPLANNER_TEST_ACTIVITIES_TERMINAL"
	switch mode := os.Getenv(terminalMode); mode {
	case "default", "uncapped", "verbose":
		args := []string{"--page-size", "150"}
		response := activityTableResponse
		switch mode {
		case "uncapped":
			args[1] = "100"
			response = strings.Replace(response, `"page_size_capped":true`, `"page_size_capped":false`, 1)
		case "verbose":
			args = append(args, "--verbose")
		}
		root, _ := testActivitiesList(t, args, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(response))
		})
		app.Printer.Out = os.Stdout
		root.SetErr(os.Stderr)
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		return
	}
	// Run the real command in a terminal. The Linux util-linux script
	// arguments differ from BSD script; machine-output tests don't require it.
	if runtime.GOOS != "linux" {
		t.Skip("requires util-linux script to allocate a terminal")
	}
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script is unavailable")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		mode  string
		width int
	}{
		{"default", "default", 80},
		{"wide", "default", 140},
		{"uncapped", "uncapped", 80},
		{"verbose", "verbose", 80},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), script, "-qec",
				`stty cols "$NEETOPLANNER_TEST_COLUMNS" rows 24 && exec "$NEETOPLANNER_TEST_BINARY" -test.run '^TestActivitiesList_DefaultTable$'`, "/dev/null")
			cmd.Env = append(os.Environ(), "NEETOPLANNER_TEST_BINARY="+binary, terminalMode+"="+tt.mode, "NEETOPLANNER_TEST_COLUMNS="+strconv.Itoa(tt.width))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("run in terminal: %v\n%s", err, output)
			}
			got := string(output)
			if capped := strings.Contains(got, "Page size capped at 100."); capped != (tt.mode != "uncapped") {
				t.Errorf("unexpected page cap notice (mode %s):\n%s", tt.mode, got)
			}
			if tt.mode == "verbose" {
				if !strings.Contains(got, "event-1") || !strings.Contains(got, "activities.task.updated.completed") {
					t.Fatalf("verbose output lost raw activity fields:\n%s", got)
				}
				return
			}
			rows := []string{
				"TIME ACTOR ACTION TARGET", "2026-12-22 18:49Z Avery Chan task reopened #42 Ship the CLI",
				"2026-12-22 18:00Z Blake message created Launch notes", "2026-12-22 12:30Z - task created -",
				"pull request opened #12 Publish", "pull request merged #12 Publish", "pull request reopened #12 Publish",
				"- - pull request -", "Page 1 of 1 (8 total records)",
			}
			if tt.width > 80 {
				rows = append(rows, "An unusually long actor name task updated custom field #211 A task name much longer than the table cell")
			} else {
				rows = append(rows, "#211 A task nam...")
			}
			for _, row := range rows {
				if !strings.Contains(strings.Join(strings.Fields(got), " "), row) {
					t.Errorf("missing %q from terminal output:\n%s", row, got)
				}
			}
			_, table, _ := strings.Cut(got, "TIME")
			table, _, _ = strings.Cut("TIME"+table, "\r\n\r\n")
			for _, line := range strings.Split(table, "\n") {
				if len([]rune(strings.TrimSuffix(line, "\r"))) > tt.width {
					t.Errorf("table line exceeds %d columns: %q", tt.width, line)
				}
			}
		})
	}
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
			name: "a single timestamp bound and explicit false involvement",
			args: []string{"--to", "2028-02-01T08:30+0000", "--involving-me=false"},
			want: url.Values{"to": {"2028-02-01T08:30+0000"}, "involving_me": {"false"}},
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

func TestActivitiesList_SummaryWindow(t *testing.T) {
	args := []string{"--quiet", "--kind", "mentions", "--status", "any", "--involving-me",
		"--from", "2028-02-01T09:00:00+05:30", "--to", "2028-02-01T08:30:00Z"}
	wantQuery := url.Values{
		"kind": {"mentions"}, "status": {"any"}, "involving_me": {"true"},
		"from": {"2028-02-01T09:00:00+05:30"}, "to": {"2028-02-01T08:30:00Z"},
	}
	const activities = `[{"id":"event-1","kind":"mention","details":{"comment":{"text":"Ready for review","url":"https://acme.example/projects/one/tasks/42?commentId=comment-1"}}}]`
	out, err := runActivitiesList(t, args, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/external/v1/activities" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query(); !reflect.DeepEqual(got, wantQuery) {
			t.Errorf("query = %v, want %v", got, wantQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"activities":` + activities + `,"pagination":{"page":1}}`))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != activities {
		t.Errorf("quiet output = %q, want %s", got, activities)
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

func TestActivitiesList_PreservesActivityDetailsAndPagination(t *testing.T) {
	const details = `"target":{"type":"task","handle":42,"name":"Ship it","trashed":true,"url":"https://acme.example/projects/one/trash"},"details":{"pull_request":{"number":11,"state":"merged","url":"https://github.com/example/project/pull/11"}}`
	const legacyPagination = `{"total_records":101,"total_pages":2,"current_page_number":2,"page_size":100}`
	const currentPagination = `{"total_records":101,"total_count":101,"total_pages":2,"current_page_number":2,"page":2,"page_size":100,"page_size_capped":true}`

	for _, tt := range []struct {
		name       string
		flags      []string
		pageSize   string
		pagination string
	}{
		{"legacy JSON", []string{"--json", "--page-size", "100"}, "100", legacyPagination},
		{"current JSON", []string{"--json", "--page-size", "150"}, "150", currentPagination},
		{"piped stdout", []string{"--page-size", "150"}, "150", currentPagination},
		{"current TOON", []string{"--toon", "--page-size", "150"}, "150", currentPagination},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runActivitiesList(t, tt.flags, func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("page_size"); got != tt.pageSize {
					t.Errorf("page_size = %q, want %q", got, tt.pageSize)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"activities":[{"id":"activity-id",` + details + `}],"pagination":` + tt.pagination + `}`))
			})
			if err != nil {
				t.Fatal(err)
			}
			if tt.flags[0] == "--toon" {
				for _, field := range []string{"pull_request", "merged", "trashed", "page_size_capped: true", "total_count: 101"} {
					if !strings.Contains(out.String(), field) {
						t.Errorf("missing %q from TOON output: %s", field, out)
					}
				}
				return
			}
			var result struct {
				Data []struct {
					Target struct {
						Trashed bool `json:"trashed"`
					} `json:"target"`
					Details struct {
						PullRequest struct {
							Number int `json:"number"`
						} `json:"pull_request"`
					} `json:"details"`
				} `json:"data"`
				Pagination map[string]any `json:"pagination"`
			}
			var wantPagination map[string]any
			if err := json.Unmarshal([]byte(tt.pagination), &wantPagination); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Data) != 1 || !result.Data[0].Target.Trashed || result.Data[0].Details.PullRequest.Number != 11 ||
				!reflect.DeepEqual(result.Pagination, wantPagination) {
				t.Errorf("unexpected list result: %s", out)
			}
		})
	}
}

func TestActivitiesList_InvalidTimeBoundNamesCLIFlag(t *testing.T) {
	for _, tt := range []struct{ bound, value, key, message string }{
		{"from", "2026-12-21 05:00Z", "from_date", "from_date must be a date in YYYY-MM-DD format."},
		{"to", "2026-12-21T05:00", "to", "to must be an ISO 8601 timestamp with an explicit offset or Z."},
		{"to", "", "to_date", "to_date must be a non-blank string."},
	} {
		t.Run(tt.bound+"="+tt.value, func(t *testing.T) {
			_, err := runActivitiesList(t, []string{"--" + tt.bound, tt.value}, func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query()[tt.key]; !reflect.DeepEqual(got, []string{tt.value}) {
					t.Errorf("query = %v, want %s=%q", r.URL.Query(), tt.key, tt.value)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":"` + tt.message + `"}`))
			})
			want := "--" + tt.bound + " must be a YYYY-MM-DD date or an ISO 8601 timestamp with T and an offset or Z"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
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
			name:    "a mixed date and time range is not rewritten",
			args:    []string{"--from", "2028-02-01", "--to", "2028-02-02T00:00:00Z"},
			want:    url.Values{"from_date": {"2028-02-01"}, "to": {"2028-02-02T00:00:00Z"}},
			message: "Use from/to or from_date/to_date, not both.",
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
