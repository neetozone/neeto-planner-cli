package commands

import (
	"fmt"
	"strings"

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

Kinds match the web tabs: all (default) lists general activity; mentions and reactions default to your unread items. Completed lists your read mentions and reactions, not completed tasks. An explicit --status overrides the tab default, except completed cannot be combined with unread. A clicked but unnoted item is still unread.

Use --task with exactly one explicit --project to list task-page activity instead of the workspace feed. Task mode only accepts --kind all (or an omitted kind) and still supports the member, date, and status filters.`,
		Example: `  $ neetoplanner activities list --kind mentions --status read
  $ neetoplanner activities list --project <project-sid> --task 42 --status unread`,
	}
	flags := cmd.Flags()
	projects := flags.StringArray("project", nil, "Filter by project SID (repeatable)")
	emails := flags.StringArray("member-email", nil, "Filter by activity actor's email (repeatable)")
	flags.String("from", "", "Start date (YYYY-MM-DD, in your time zone)")
	flags.String("to", "", "End date (YYYY-MM-DD, in your time zone)")
	flags.String("kind", "", "Activity tab: all (default), mentions, reactions, or completed")
	flags.String("status", "", "Read status: read or unread (defaults to the tab's behavior)")
	flags.String("task", "", "Numeric task handle; requires exactly one --project")
	addPaginationFlags(cmd)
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

	params := paginationParams(cmd)
	for _, project := range projects {
		params.Add("project_sids[]", project)
	}
	for _, email := range emails {
		params.Add("member_emails[]", email)
	}
	// Leave omitted filters to the API defaults and let the API validate supplied values.
	for flag, key := range map[string]string{
		"from": "from_date", "to": "to_date", "kind": "kind", "status": "status", "task": "task_handle",
	} {
		if flags.Changed(flag) {
			value, _ := flags.GetString(flag)
			params.Set(key, value)
		}
	}

	data, err := c.Get("/activities", params)
	if err != nil {
		return err
	}
	printList(data, "activities", nil)
	return nil
}
