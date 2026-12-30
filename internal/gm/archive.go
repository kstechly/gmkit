package gm

import (
	"context"
	"fmt"
	"time"

	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"
)

// Google's web client archives and unarchives with field 2 = 4 or 3 of its
// UpdateConversation request (observed 2026-09-10); the conversation ID is field
// 3. libgm's enum has neither. Setting UpdateConversationData.Status instead is
// acknowledged as successful but does not move the thread.
const (
	actionUnarchive gmproto.ConversationActionStatus = 3
	actionArchive   gmproto.ConversationActionStatus = 4
)

type archiveAPI interface {
	GetConversation(context.Context, string) (*gmproto.Conversation, error)
	UpdateConversation(context.Context, *gmproto.UpdateConversationRequest) (*gmproto.UpdateConversationResponse, error)
}

// SetArchived moves a phone conversation into the archive or back to the inbox
// and reads its status back. A successful write acknowledgment alone is insufficient.
func (c *Client) SetArchived(ctx context.Context, id string, archived bool) (*gmproto.Conversation, error) {
	if err := c.WaitForReady(ctx); err != nil {
		return nil, err
	}
	return setArchived(ctx, c.libgm, id, archived)
}

// inFolder reports whether status is the one a move to the archive (or the inbox) ends in.
func inFolder(status gmproto.ConversationStatus, archived bool) bool {
	if archived {
		return status == gmproto.ConversationStatus_ARCHIVED || status == gmproto.ConversationStatus_KEEP_ARCHIVED
	}
	return status == gmproto.ConversationStatus_ACTIVE
}

func setArchived(ctx context.Context, api archiveAPI, id string, archived bool) (*gmproto.Conversation, error) {
	verb, action := "unarchive", actionUnarchive
	if archived {
		verb, action = "archive", actionArchive
	}
	if id == "" {
		return nil, fmt.Errorf("conversation id is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conv, err := api.GetConversation(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	if conv.GetConversationID() != id {
		return nil, fmt.Errorf("conversation %s not found in phone response", id)
	}
	if inFolder(conv.GetStatus(), archived) {
		return conv, nil
	}
	if archived && conv.GetStatus() != gmproto.ConversationStatus_ACTIVE {
		return nil, fmt.Errorf("cannot archive conversation %s with status %s", id, conv.GetStatus())
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resp, err := api.UpdateConversation(ctx, &gmproto.UpdateConversationRequest{ConversationID: id, Action: action})
	if err != nil {
		return nil, fmt.Errorf("%s request: %w", verb, err)
	}
	if !resp.GetSuccess() {
		return nil, fmt.Errorf("phone rejected %s of %s", verb, id)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Acknowledgment and visible state can arrive separately. Poll reads only;
	// never resend a mutation merely because its result is not visible yet.
	verifyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for {
		conv, err = api.GetConversation(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("%s acknowledged but readback failed: %w", verb, err)
		}
		if conv.GetConversationID() != id {
			return nil, fmt.Errorf("%s acknowledged but readback returned wrong id %q", verb, conv.GetConversationID())
		}
		if inFolder(conv.GetStatus(), archived) {
			return conv, nil
		}
		select {
		case <-verifyCtx.Done():
			return nil, fmt.Errorf("%s acknowledged but not verified for %s: status=%s: %w", verb, id, conv.GetStatus(), verifyCtx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}
