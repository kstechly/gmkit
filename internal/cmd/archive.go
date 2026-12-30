package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/johnlindquist/gmkit/internal/output"
	"github.com/johnlindquist/gmkit/internal/rpc"
)

func chatsArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "archive <conversation-id>",
		Short: "Archive a phone conversation (requires --read-only=false)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireWritable(); err != nil {
				return err
			}
			if chatSource != "live" {
				return fmt.Errorf("archive operates on the phone; --source must be live")
			}
			return move(cmd, "archive", args[0])
		},
	}
}

func chatsUnarchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unarchive <conversation-id>",
		Short: "Move an archived phone conversation back to the inbox",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return move(cmd, "unarchive", args[0]) },
	}
}

// move has the daemon move the thread; the daemon says when to stop waiting for the phone.
func move(cmd *cobra.Command, verb, id string) error {
	var r rpc.MoveResult
	if err := callDaemon(cmd.Context(), "chats."+verb, map[string]string{"conversation_id": id}, &r); err != nil {
		return fmt.Errorf("%s via daemon: %w", verb, err)
	}
	if flags.jsonOut {
		return output.JSON(os.Stdout, r)
	}
	state := "confirmed by the phone"
	if !r.Confirmed {
		state = "moved, not confirmed yet"
	}
	fmt.Fprintf(os.Stdout, "%sd %s (conversation_id %s): %s.\n", verb, r.Conversation.DisplayName(), r.Conversation.ID, state)
	return nil
}
