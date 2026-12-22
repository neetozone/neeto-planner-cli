package commands

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/neetozone/neeto-cli-commons/v2/client"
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

Use --from and --to with YYYY-MM-DD dates in your profile time zone or with ISO 8601 timestamps that include Z or an explicit offset. For timestamps the start is inclusive and the end exclusive. Do not mix dates and timestamps. Use --involving-me to narrow results to tasks you created, are assigned to, or actively follow, plus events that assigned you to a task.

Kinds match the web tabs: all (default) lists general activity; mentions and reactions default to your unread items. Completed lists your read mentions and reactions, not completed tasks. Use --kind mentions --status any for both read and unread mentions. An explicit --status overrides the tab default, except completed cannot be combined with unread. A clicked but unnoted item is still unread.

Use --task with exactly one explicit --project for task-page history. Task mode only accepts --kind all (or an omitted kind). Use --verbose for detailed terminal output or --json for structured change details and pagination. The API caps pages at 100 entries.`,
		Example: `  $ neetoplanner activities list --kind mentions --status any
  $ neetoplanner activities list --involving-me --from 2026-03-08T12:00:00-04:00 --to 2026-03-08T17:00:00Z
  $ neetoplanner activities list --project <project-sid> --task 42 --status unread --verbose`,
	}
	flags := cmd.Flags()
	projects := flags.StringArray("project", nil, "Filter by project SID (repeatable)")
	emails := flags.StringArray("member-email", nil, "Filter by activity actor's email (repeatable)")
	flags.String("from", "", "Start date (YYYY-MM-DD) or inclusive ISO 8601 timestamp with an offset or Z")
	flags.String("to", "", "End date (YYYY-MM-DD) or exclusive ISO 8601 timestamp with an offset or Z")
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
		return err
	}
	printList(data, "activities", nil)
	if !app.Printer.UseJSON() && !app.Printer.Toon {
		printActivityPageCap(cmd, data)
	}
	return nil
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
