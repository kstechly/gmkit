package gm

import (
	"context"
	"fmt"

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

// SetArchived moves a phone conversation into the archive or back to the inbox.
// confirmed says the phone has shown the thread there: a phone that took the move
// and has not shown it by the time ctx ends gives a nil conversation, confirmed
// false and no error.
func (c *Client) SetArchived(ctx context.Context, id string, archived bool) (conv *gmproto.Conversation, confirmed bool, err error) {
	if err := c.WaitForReady(ctx); err != nil {
		return nil, false, err
	}
	// Watched from before the move, so the phone's own update of the thread
	// cannot arrive unseen.
	moved := make(chan *gmproto.Conversation, 1)
	defer c.watch(func(evt any) {
		if e, ok := evt.(*gmproto.Conversation); ok && e.GetConversationID() == id && inFolder(e.GetStatus(), archived) {
			select {
			case moved <- e:
			default:
			}
		}
	})()
	return setArchived(ctx, c.libgm, id, archived, moved)
}

// inFolder reports whether status is the one a move to the archive (or the inbox) ends in.
func inFolder(status gmproto.ConversationStatus, archived bool) bool {
	if archived {
		return status == gmproto.ConversationStatus_ARCHIVED || status == gmproto.ConversationStatus_KEEP_ARCHIVED
	}
	return status == gmproto.ConversationStatus_ACTIVE
}

func setArchived(ctx context.Context, api archiveAPI, id string, archived bool, moved <-chan *gmproto.Conversation) (*gmproto.Conversation, bool, error) {
	verb, action := "unarchive", actionUnarchive
	if archived {
		verb, action = "archive", actionArchive
	}
	if id == "" {
		return nil, false, fmt.Errorf("conversation id is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	conv, err := api.GetConversation(ctx, id)
	if err != nil {
		return nil, false, fmt.Errorf("read conversation: %w", err)
	}
	if conv.GetConversationID() != id {
		return nil, false, fmt.Errorf("conversation %s not found in phone response", id)
	}
	if inFolder(conv.GetStatus(), archived) {
		return conv, true, nil
	}
	if archived && conv.GetStatus() != gmproto.ConversationStatus_ACTIVE {
		return nil, false, fmt.Errorf("cannot archive conversation %s with status %s", id, conv.GetStatus())
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	resp, err := api.UpdateConversation(ctx, &gmproto.UpdateConversationRequest{ConversationID: id, Action: action})
	if err != nil {
		return nil, false, fmt.Errorf("%s request: %w", verb, err)
	}
	if !resp.GetSuccess() {
		return nil, false, fmt.Errorf("phone rejected %s of %s", verb, id)
	}
	// The phone took the move. It can show it later: read once, then wait for its
	// own update of the thread. Never resend because it is not visible yet.
	if conv, err = api.GetConversation(ctx, id); err == nil && conv.GetConversationID() == id && inFolder(conv.GetStatus(), archived) {
		return conv, true, nil
	}
	select {
	case conv = <-moved:
		return conv, true, nil
	case <-ctx.Done():
		return nil, false, nil
	}
}
