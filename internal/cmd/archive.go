package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/johnlindquist/gmkit/internal/output"
	"github.com/johnlindquist/gmkit/internal/store"
)

func chatsArchiveCmd() *cobra.Command {
	return moveCmd("archive", "Archived", "Archive a phone conversation and read its status back (requires --read-only=false)")
}

func chatsUnarchiveCmd() *cobra.Command {
	return moveCmd("unarchive", "Unarchived", "Move an archived phone conversation back to the inbox and read its status back (requires --read-only=false)")
}

func moveCmd(verb, done, short string) *cobra.Command {
	return &cobra.Command{
		Use:   verb + " <conversation-id>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireWritable(); err != nil {
				return err
			}
			if chatSource != "live" {
				return fmt.Errorf("%s operates on the phone; --source must be live", verb)
			}
			var row store.Conversation
			ctx, cancel := context.WithTimeout(cmd.Context(), daemonCallTimeout)
			defer cancel()
			if err := callDaemon(ctx, "chats."+verb, map[string]string{"conversation_id": args[0]}, &row); err != nil {
				return fmt.Errorf("%s via daemon: %w", verb, err)
			}
			if flags.jsonOut {
				return output.JSON(os.Stdout, struct {
					Conversation store.Conversation `json:"conversation"`
					Scope        string             `json:"verification_scope"`
				}{row, "individual_remote_readback"})
			}
			fmt.Fprintf(os.Stdout, "%s %s (conversation_id %s; read back from the phone).\n", done, row.DisplayName(), row.ID)
			return nil
		},
	}
}
