package rpc

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/johnlindquist/gmkit/internal/gm"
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
	move, moveErr := s.startMove(ctx, p.ConversationID, archived)
	if moveErr != nil {
		return nil, &Error{Code: CodeUnavailable, Message: moveErr.Error()}
	}
	// Only listening from here, so other phone requests go ahead. The sync pump stores and broadcasts the update.
	shownCtx, cancel := context.WithTimeout(ctx, s.deps.LiveTimeout)
	defer cancel()
	confirmed := move.Shown(shownCtx)
	row, saveErr := s.deps.Store.GetConversation(ctx, p.ConversationID)
	if saveErr != nil {
		return nil, internalErr(saveErr)
	}
	return MoveResult{Conversation: row, Confirmed: confirmed}, nil
}

// startMove holds the phone until it accepts the move, and stores a thread it finds already there.
func (s *Server) startMove(ctx context.Context, id string, archived bool) (*gm.Move, error) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	phoneCtx, cancel := context.WithTimeout(ctx, s.deps.LiveTimeout) // from here, not while queued
	defer cancel()
	move, err := s.deps.Client.StartMove(phoneCtx, id, archived)
	if err != nil || move.There == nil {
		return move, err
	}
	row, _ := gmsync.ConversationRow(move.There, "gm")
	if err := s.deps.Store.UpsertConversation(ctx, row); err != nil {
		return nil, fmt.Errorf("already moved on phone but local save failed: %w", err)
	}
	return move, nil
}
