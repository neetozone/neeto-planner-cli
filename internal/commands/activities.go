package commands

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/neetozone/neeto-cli-commons/v2/client"
	"github.com/neetozone/neeto-cli-commons/v2/output"
	"github.com/spf13/cobra"
)

func init() {
	register(func(root *cobra.Command) {
		activities := &cobra.Command{
			Use:   "activities",
			Short: "View workspace activities",
		}
		activities.AddCommand(newActivitiesListCmd())
		root.AddCommand(activities)
	})
}

func newActivitiesListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List activities visible to the signed-in user",
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		Long: `List activities without changing them or marking them as read. Run neetoplanner login first; use --subdomain to select a workspace when signed in to more than one. A workspace API key cannot be used.

Omit --project to view the workspace feed, regardless of the configured default project. Repeat --project or --member-email to match any value within that filter. Member emails filter who performed the activity, not who is signed in.

Use --from and --to with YYYY-MM-DD dates in your profile time zone or with ISO 8601 timestamps that include Z or an explicit offset. A --to date includes that whole day. For timestamps the start is inclusive and the end exclusive. Do not mix dates and timestamps. Use --involving-me to narrow results to tasks you created, are assigned to, or actively follow, plus events that assigned you to a task.

Kinds match the web tabs: all (default) lists general activity; mentions and reactions default to your unread items. Completed lists your read mentions and reactions, not completed tasks. Use --kind mentions --status any for both read and unread mentions. An explicit --status overrides the tab default, except completed cannot be combined with unread. A clicked but unnoted item is still unread.

Use --task with exactly one explicit --project for task-page history, including task renames that are not shown in the workspace feed. Task mode only accepts --kind all (or an omitted kind). The default terminal table shows the time (UTC), actor, action, and target. Use --verbose for detailed terminal output or --json for structured change details and pagination. The API caps pages at 100 entries.`,
		Example: `  $ neetoplanner activities list --kind mentions --status any
  $ neetoplanner activities list --involving-me --from 2026-03-08T12:00:00-04:00 --to 2026-03-08T17:00:00Z
  $ neetoplanner activities list --project <project-sid> --task 42 --status unread --verbose`,
	}
	flags := cmd.Flags()
	projects := flags.StringArray("project", nil, "Filter by project SID (repeatable)")
	emails := flags.StringArray("member-email", nil, "Filter by activity actor's email (repeatable)")
	flags.String("from", "", "Start date (YYYY-MM-DD) or inclusive ISO 8601 timestamp with an offset or Z")
	flags.String("to", "", "Inclusive end date (YYYY-MM-DD) or exclusive ISO 8601 timestamp with an offset or Z")
	flags.Bool("involving-me", false, "Only activities on tasks you created, are assigned to, or follow, plus assignments to you")
	flags.String("kind", "", "Activity tab: all (default), mentions, reactions, or completed")
	flags.String("status", "", "Read status: read, unread, or any (mentions only)")
	flags.String("task", "", "Numeric task handle; requires exactly one --project")
	addPaginationFlags(cmd)
	addVerboseFlag(cmd)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		// Use the bound values: GetStringArray can turn a single empty value into an omitted filter.
		return listActivities(cmd, *projects, *emails)
	}
	return cmd
}

func listActivities(cmd *cobra.Command, projects, emails []string) error {
	flags := cmd.Flags()
	if flags.Changed("task") && (len(projects) != 1 || strings.TrimSpace(projects[0]) == "") {
		return fmt.Errorf("--task requires exactly one --project SID")
	}

	c, err := getClient(cmd)
	if err != nil {
		return err
	}

	params := url.Values{}
	page, _ := flags.GetInt("page")
	pageSize, _ := flags.GetInt("page-size")
	// Send the requested size so the activities endpoint can report when it applies the cap.
	client.AddPaginationParams(params, page, pageSize)
	for _, project := range projects {
		params.Add("project_sids[]", project)
	}
	for _, email := range emails {
		params.Add("member_emails[]", email)
	}
	// Leave omitted filters to the API defaults and let the API validate supplied values.
	for flag, key := range map[string]string{"kind": "kind", "status": "status", "task": "task_handle"} {
		if flags.Changed(flag) {
			value, _ := flags.GetString(flag)
			params.Set(key, value)
		}
	}
	for _, bound := range []string{"from", "to"} {
		if flags.Changed(bound) {
			value, _ := flags.GetString(bound)
			key := bound + "_date"
			if strings.Contains(value, "T") {
				key = bound
			}
			params.Set(key, value)
		}
	}
	if flags.Changed("involving-me") {
		involving, _ := flags.GetBool("involving-me")
		params.Set("involving_me", strconv.FormatBool(involving))
	}

	data, err := c.Get("/activities", params)
	if err != nil {
		return activityListError(err)
	}
	printer := app.Printer
	terminal := !printer.UseJSON() && !printer.Toon
	if !terminal || printer.Verbose || !printActivitiesTable(*printer, data) {
		printList(data, "activities", nil)
	}
	if terminal {
		printActivityPageCap(cmd, data)
	}
	return nil
}

func activityListError(err error) error {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnprocessableEntity {
		return err
	}
	for _, bound := range []string{"from", "to"} {
		switch apiErr.Message {
		case bound + "_date must be a date in YYYY-MM-DD format.",
			bound + " must be an ISO 8601 timestamp with an explicit offset or Z.",
			bound + "_date must be a non-blank string.", bound + " must be a non-blank string.":
			friendly := *apiErr
			friendly.Message = fmt.Sprintf("--%s must be a YYYY-MM-DD date or an ISO 8601 timestamp with T and an offset or Z (e.g. 2026-12-21T05:00Z).", bound)
			return &friendly
		}
	}
	return err
}

type activityTableEntry struct {
	CreatedAt        string `json:"created_at"`
	Action           string `json:"action"`
	CompletionChange string `json:"completion_change"`
	Actor            struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"actor"`
	Target struct {
		Type   string `json:"type"`
		Handle int64  `json:"handle"`
		Name   string `json:"name"`
	} `json:"target"`
	Details struct {
		PullRequest struct {
			State string `json:"state"`
		} `json:"pull_request"`
	} `json:"details"`
}

func (entry activityTableEntry) pullRequestState() string {
	if entry.Action == "activities.pull_request" {
		return entry.Details.PullRequest.State
	}
	return ""
}

func (entry activityTableEntry) summary() map[string]string {
	when := entry.CreatedAt
	if stamp, err := time.Parse(time.RFC3339Nano, when); err == nil {
		when = stamp.UTC().Format("2006-01-02 15:04Z")
	}
	actor := entry.Actor.Name
	if actor == "" {
		actor = entry.Actor.Email
	}
	action := strings.TrimPrefix(entry.Action, "activities.")
	if entry.CompletionChange != "" {
		action = strings.Replace(action, "updated.completed", entry.CompletionChange, 1)
	}
	if state := entry.pullRequestState(); state != "" {
		action += " " + state
	}
	action = strings.NewReplacer(".", " ", "_", " ").Replace(action)

	target := entry.Target.Name
	if entry.Target.Type == "task" && entry.Target.Handle > 0 {
		target = fmt.Sprintf("#%d %s", entry.Target.Handle, target)
	}

	return map[string]string{"time": when, "actor": actor, "action": action, "target": target}
}

func activityPreview(value string, limit int) string {
	value = output.SanitizeControlChars(value)
	if value == "" {
		return "-"
	}
	if runes := []rune(value); limit > 0 && len(runes) > limit {
		return string(runes[:limit-3]) + "..."
	}
	return value
}

func printActivitiesTable(printer output.Printer, data jsontext.Value) bool {
	var result struct {
		Activities []activityTableEntry `json:"activities"`
		Pagination jsontext.Value       `json:"pagination"`
	}
	if err := json.Unmarshal(data, &result); err != nil || len(result.Activities) == 0 {
		return false
	}
	// Keep the compact column budget at 80 columns and below. In wider terminals,
	// let the shared printer size the columns based on their contents.
	var limits map[string]int
	if output.TerminalWidth() <= 80 {
		limits = map[string]int{"time": 17, "actor": 15, "action": 18, "target": 21}
		for _, entry := range result.Activities {
			if state := entry.pullRequestState(); state != "" {
				limits["action"] = max(limits["action"], min(len("pull request ")+len(state), 21))
			}
		}
		// Borrow room from the target so the pull request state stays visible.
		limits["target"] -= limits["action"] - 18
	}
	rows := make([]map[string]string, 0, len(result.Activities))
	for _, entry := range result.Activities {
		row := entry.summary()
		for column, value := range row {
			row[column] = activityPreview(value, limits[column])
		}
		rows = append(rows, row)
	}
	items, err := json.Marshal(rows)
	if err != nil {
		return false
	}
	printer.PriorityFields = []string{"time", "actor", "action", "target"}
	printer.PrintWithPagination(items, result.Pagination, nil)
	return true
}

func printActivityPageCap(cmd *cobra.Command, data jsontext.Value) {
	var result struct {
		Pagination struct {
			PageSize int  `json:"page_size"`
			Capped   bool `json:"page_size_capped"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(data, &result); err == nil && result.Pagination.Capped {
		cmd.PrintErrf("Page size capped at %d.\n", result.Pagination.PageSize)
	}
}
