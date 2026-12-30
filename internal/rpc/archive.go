package rpc

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/johnlindquist/gmkit/internal/store"
	gmsync "github.com/johnlindquist/gmkit/internal/sync"
)

type archiveParams struct {
	ConversationID string `json:"conversation_id"`
}

// MoveResult is what chats.archive and chats.unarchive return. Confirmed false: the phone took the move and has
// not shown it yet.
type MoveResult struct {
	Conversation store.Conversation `json:"conversation"`
	Confirmed    bool               `json:"confirmed"`
}

// handleSetArchived archives or unarchives a thread whatever the send mode: it sends nothing to anyone, so the one
// standing daemon serves it.
func (s *Server) handleSetArchived(ctx context.Context, params json.RawMessage, archived bool) (any, *Error) {
	p, err := decode[archiveParams](params)
	if err != nil {
		return nil, err
	}
	if p.ConversationID == "" {
		return nil, &Error{Code: CodeInvalidParams, Message: "conversation_id is required"}
	}
	if e := s.phoneRefusal(); e != nil {
		return nil, e
	}
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	phoneCtx, cancel := context.WithTimeout(ctx, s.deps.LiveTimeout)
	defer cancel()
	conv, confirmed, moveErr := s.deps.Client.SetArchived(phoneCtx, p.ConversationID, archived)
	if moveErr != nil {
		return nil, &Error{Code: CodeUnavailable, Message: moveErr.Error()}
	}
	if confirmed {
		row, _ := gmsync.ConversationRow(conv, "gm")
		if saveErr := s.deps.Store.UpsertConversation(ctx, row); saveErr != nil {
			return nil, internalErr(fmt.Errorf("moved on phone but local save failed: %w", saveErr))
		}
	}
	// Unconfirmed, the stored row stays as it was until the phone's update reaches it.
	row, saveErr := s.deps.Store.GetConversation(ctx, p.ConversationID)
	if saveErr != nil {
		return nil, internalErr(saveErr)
	}
	if confirmed {
		s.Broadcast(EventConversationUpdated, map[string]any{"conversation": row})
	}
	return MoveResult{Conversation: row, Confirmed: confirmed}, nil
}
