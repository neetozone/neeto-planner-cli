package commands

import (
	"fmt"
	"io"
	"os"

	"github.com/neetozone/neeto-cli-commons/v2/output"
	"github.com/spf13/cobra"
)

var messagesCmd = &cobra.Command{
	Use:   "messages",
	Short: "Manage message board messages (write-ups)",
}

var messagesListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List messages in a project",
	Aliases: []string{"ls"},
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}
		c, err := getClient(cmd)
		if err != nil {
			return err
		}

		params := paginationParams(cmd)
		if board, _ := cmd.Flags().GetString("board"); board != "" {
			params.Add("message_board_sid", board)
		}
		data, err := c.Get(fmt.Sprintf("/projects/%s/messages", projectSid), params)
		if err != nil {
			return err
		}

		breadcrumbs := []output.Breadcrumb{
			{Label: "Show message", Command: fmt.Sprintf("neetoplanner messages show <sid> --project %s", projectSid)},
		}
		printList(data, "messages", breadcrumbs)
		if verbose, _ := cmd.Flags().GetBool("verbose"); verbose {
			printMetadata(data)
		}
		return nil
	},
}

var messagesShowCmd = &cobra.Command{
	Use:   "show <sid>",
	Short: "Show a message and its body",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}
		c, err := getClient(cmd)
		if err != nil {
			return err
		}

		data, err := c.Get(fmt.Sprintf("/projects/%s/messages/%s", projectSid, args[0]), nil)
		if err != nil {
			return err
		}

		printResource(data, messageBreadcrumbs(projectSid, args[0]))
		return nil
	},
}

var messagesCreateCmd = &cobra.Command{
	Use:   "create <title>",
	Short: "Post a message on a project's message board",
	Long:  "Post a message on a message board of an active project. Project members are notified according to their preferences. Every successful call, including a retry, posts another message.",
	Args:  cobra.ExactArgs(1),
	Example: "  $ neetoplanner messages create \"Release notes\" --body \"<p>We shipped it.</p>\" --project <project-sid>\n" +
		"  $ neetoplanner messages create \"Release notes\" --body-file notes.html --project <project-sid>",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}
		body, err := messageBody(cmd)
		if err != nil {
			return err
		}
		c, err := getClient(cmd)
		if err != nil {
			return err
		}

		message := map[string]interface{}{"title": args[0], "body": body}
		if board, _ := cmd.Flags().GetString("board"); board != "" {
			message["message_board_sid"] = board
		}
		data, err := c.Post(fmt.Sprintf("/projects/%s/messages", projectSid), map[string]interface{}{"message": message})
		if err != nil {
			return err
		}

		breadcrumbs := []output.Breadcrumb{
			{Label: "List messages", Command: fmt.Sprintf("neetoplanner messages list --project %s", projectSid)},
		}
		printActionResult(data, breadcrumbs)
		return nil
	},
}

var messagesUpdateCmd = &cobra.Command{
	Use:   "update <sid>",
	Short: "Update a message's title or body",
	Long:  "Update a message's title or body. Only its author and project admins can update it. The new body replaces the whole body, so pass the updated_at of the copy you edited with --updated-at. The update fails if the message changed since.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}

		message := map[string]interface{}{}
		if cmd.Flags().Changed("title") {
			message["title"], _ = cmd.Flags().GetString("title")
		}
		if cmd.Flags().Changed("body") || cmd.Flags().Changed("body-file") {
			if message["body"], err = messageBody(cmd); err != nil {
				return err
			}
			if updatedAt, _ := cmd.Flags().GetString("updated-at"); updatedAt == "" {
				return fmt.Errorf("Pass --updated-at with the updated_at from 'neetoplanner messages show %s --json' to replace the body.", args[0])
			}
		}
		if len(message) == 0 {
			return fmt.Errorf("No fields to update. Pass --title, --body, or --body-file.")
		}
		if updatedAt, _ := cmd.Flags().GetString("updated-at"); updatedAt != "" {
			message["updated_at"] = updatedAt
		}

		c, err := getClient(cmd)
		if err != nil {
			return err
		}
		data, err := c.Put(fmt.Sprintf("/projects/%s/messages/%s", projectSid, args[0]), map[string]interface{}{"message": message})
		if err != nil {
			return err
		}

		printActionResult(data, messageBreadcrumbs(projectSid, args[0]))
		return nil
	},
}

var messageCommentsCmd = &cobra.Command{
	Use:   "comments",
	Short: "Manage comments on a message",
}

var messageCommentsListCmd = &cobra.Command{
	Use:     "list <message-sid>",
	Short:   "List comments on a message",
	Aliases: []string{"ls"},
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}
		c, err := getClient(cmd)
		if err != nil {
			return err
		}

		data, err := c.Get(fmt.Sprintf("/projects/%s/messages/%s/comments", projectSid, args[0]), paginationParams(cmd))
		if err != nil {
			return err
		}

		breadcrumbs := []output.Breadcrumb{
			{Label: "Add comment", Command: fmt.Sprintf("neetoplanner messages comments create %s <content> --project %s", args[0], projectSid)},
		}
		printList(data, "comments", breadcrumbs)
		if verbose, _ := cmd.Flags().GetBool("verbose"); verbose {
			printMetadata(data)
		}
		return nil
	},
}

var messageCommentsCreateCmd = &cobra.Command{
	Use:     "create <message-sid> <content>",
	Short:   "Add a comment to a message",
	Long:    "Add a comment to a message. HTML is accepted. Every successful call, including a retry, adds another comment.",
	Args:    cobra.ExactArgs(2),
	Example: "  $ neetoplanner messages comments create <message-sid> \"Great work\" --project <project-sid>",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectSid, err := resolveProject(cmd)
		if err != nil {
			return err
		}
		c, err := getClient(cmd)
		if err != nil {
			return err
		}

		data, err := c.Post(fmt.Sprintf("/projects/%s/messages/%s/comments", projectSid, args[0]), map[string]interface{}{
			"comment": map[string]interface{}{"content": args[1]},
		})
		if err != nil {
			return err
		}

		printActionResult(data, messageBreadcrumbs(projectSid, args[0]))
		return nil
	},
}

func messageBreadcrumbs(projectSid, messageSid string) []output.Breadcrumb {
	return []output.Breadcrumb{
		{Label: "List messages", Command: fmt.Sprintf("neetoplanner messages list --project %s", projectSid)},
		{Label: "List comments", Command: fmt.Sprintf("neetoplanner messages comments list %s --project %s", messageSid, projectSid)},
	}
}

func messageBody(cmd *cobra.Command) (string, error) {
	path, _ := cmd.Flags().GetString("body-file")
	if path == "" && cmd.Flags().Changed("body-file") {
		return "", fmt.Errorf("--body-file needs a file path, or - for standard input.")
	}
	if path == "" {
		return cmd.Flags().GetString("body")
	}

	var content []byte
	var err error
	if path == "-" {
		content, err = io.ReadAll(cmd.InOrStdin())
	} else {
		content, err = os.ReadFile(path)
	}
	if err != nil {
		return "", fmt.Errorf("Could not read the body: %w", err)
	}
	return string(content), nil
}

func addMessageBodyFlags(cmd *cobra.Command) {
	cmd.Flags().String("body", "", "Message body; HTML is accepted")
	cmd.Flags().String("body-file", "", "File to read the message body from (- for standard input)")
	cmd.MarkFlagsMutuallyExclusive("body", "body-file")
}

func init() {
	addProjectFlag(messagesListCmd)
	addPaginationFlags(messagesListCmd)
	addVerboseFlag(messagesListCmd)
	messagesListCmd.Flags().String("board", "", "Only messages on this message board (SID, the last part of its URL)")

	addProjectFlag(messagesShowCmd)

	addProjectFlag(messagesCreateCmd)
	addMessageBodyFlags(messagesCreateCmd)
	messagesCreateCmd.MarkFlagsOneRequired("body", "body-file")
	messagesCreateCmd.Flags().String("board", "", "Message board SID, the last part of its URL (defaults to the project's oldest message board)")

	addProjectFlag(messagesUpdateCmd)
	messagesUpdateCmd.Flags().String("title", "", "New title")
	addMessageBodyFlags(messagesUpdateCmd)
	messagesUpdateCmd.Flags().String("updated-at", "", "The updated_at of the copy you edited, from messages show; required with a new body")

	addProjectFlag(messageCommentsListCmd)
	addPaginationFlags(messageCommentsListCmd)
	addVerboseFlag(messageCommentsListCmd)

	addProjectFlag(messageCommentsCreateCmd)

	messageCommentsCmd.AddCommand(messageCommentsListCmd, messageCommentsCreateCmd)
	messagesCmd.AddCommand(messagesListCmd, messagesShowCmd, messagesCreateCmd, messagesUpdateCmd, messageCommentsCmd)

	register(func(root *cobra.Command) { root.AddCommand(messagesCmd) })
}
