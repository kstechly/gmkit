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

// Move is one archive or unarchive the phone has accepted, or that needed no write.
type Move struct {
	// There is the thread when it was already where the move ends, else nil.
	There *gmproto.Conversation
	shown chan struct{}
	stop  func()
}

// StartMove has the phone move a conversation into the archive or back to the inbox
// and returns once it accepts. Call Shown for whether it then shows the thread there.
func (c *Client) StartMove(ctx context.Context, id string, archived bool) (*Move, error) {
	if err := c.WaitForReady(ctx); err != nil {
		return nil, err
	}
	// Watched from before the move, so the phone's own update of the thread
	// cannot arrive unseen.
	m := &Move{shown: make(chan struct{}, 1)}
	m.stop = c.watch(func(evt any) {
		if e, ok := evt.(*gmproto.Conversation); ok && e.GetConversationID() == id && inFolder(e.GetStatus(), archived) {
			select {
			case m.shown <- struct{}{}:
			default:
			}
		}
	})
	var err error
	if m.There, err = setArchived(ctx, c.libgm, id, archived); err != nil {
		m.stop()
		return nil, err
	}
	return m, nil
}

// Shown waits until the phone's own update shows the thread where the move ends, or
// ctx ends. It only listens: nothing is sent to the phone. Subscribers, the store's
// pump among them, have had the update by the time it returns true.
func (m *Move) Shown(ctx context.Context) bool {
	defer m.stop()
	if m.There != nil {
		return true
	}
	select {
	case <-m.shown:
		return true
	case <-ctx.Done():
		return false
	}
}

// inFolder reports whether status is the one a move to the archive (or the inbox) ends in.
func inFolder(status gmproto.ConversationStatus, archived bool) bool {
	if archived {
		return status == gmproto.ConversationStatus_ARCHIVED || status == gmproto.ConversationStatus_KEEP_ARCHIVED
	}
	return status == gmproto.ConversationStatus_ACTIVE
}

// setArchived returns the thread when it is already there, or nil once the phone accepts the move.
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
	return nil, nil
}
