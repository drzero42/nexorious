package joblifecycle

import (
	"context"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
)

// UserScope says which log lines of a Job kind carry user_id: those about the
// Job, those about its items, both or neither. A Job names a user only when
// all its work is that user's; a Job owned by an admin on behalf of every user
// (or of shared data) leaves user_id off rather than name its owner.
type UserScope int

const (
	// UserScopeNone: no line names a user (shared work, such as the
	// metadata refresh).
	UserScopeNone UserScope = iota
	// UserScopeItems: item lines name the item's user, Job lines name
	// none (the store-link refresh: each item is one user's store).
	UserScopeItems
	// UserScopeJob: Job lines name the Job's user and item lines the item's
	// (sync, import, export, whose items are their Job's user's).
	UserScopeJob
)

// jobLogCtx returns ctx carrying the Job's id and, when the kind says so, its
// user.
func (k *Kind) jobLogCtx(ctx context.Context, job *models.Job) context.Context {
	ctx = logging.WithJobID(ctx, job.ID)
	if k != nil && k.UserScope == UserScopeJob {
		ctx = logging.WithUserID(ctx, job.UserID)
	}
	return ctx
}

// itemLogCtx returns ctx carrying the item's Job id and, when the kind says
// so, the item's user.
func (k *Kind) itemLogCtx(ctx context.Context, jobID, itemUserID string) context.Context {
	ctx = logging.WithJobID(ctx, jobID)
	if k != nil && k.UserScope != UserScopeNone {
		ctx = logging.WithUserID(ctx, itemUserID)
	}
	return ctx
}
