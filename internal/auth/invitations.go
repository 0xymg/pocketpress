package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

const InvitationTTL = 7 * 24 * time.Hour

var ErrInvitationPending = errors.New("auth: there is already a pending invitation for this email")

func (s *Service) ListInvitations(ctx context.Context) ([]store.Invitation, error) {
	return store.ListInvitations(ctx, s.db, time.Now().UTC())
}

func (s *Service) CreateInvitation(ctx context.Context, email, role, issuerID string) (store.Invitation, string, error) {
	token, err := newSessionToken()
	if err != nil {
		return store.Invitation{}, "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Invitation{}, "", err
	}
	defer tx.Rollback()
	email = strings.TrimSpace(email)
	_, err = store.GetUserByEmail(ctx, tx, email)
	if err == nil {
		return store.Invitation{}, "", ErrEmailTaken
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.Invitation{}, "", err
	}
	now := time.Now().UTC()
	old, err := store.GetInvitationByEmail(ctx, tx, email, now)
	switch {
	case err == nil:
		if old.Status == "pending" {
			return store.Invitation{}, "", ErrInvitationPending
		}
		if err := store.DeleteInvitation(ctx, tx, old.ID); err != nil {
			return store.Invitation{}, "", err
		}
	case !errors.Is(err, store.ErrNotFound):
		return store.Invitation{}, "", err
	}
	inv, err := store.InsertInvitation(ctx, tx, email, role, issuerID, hashToken(token), now, now.Add(InvitationTTL))
	if err != nil {
		return store.Invitation{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return store.Invitation{}, "", err
	}
	return inv, token, nil
}

func (s *Service) RegenerateInvitation(ctx context.Context, id, issuerID string) (store.Invitation, string, error) {
	token, err := newSessionToken()
	if err != nil {
		return store.Invitation{}, "", err
	}
	now := time.Now().UTC()
	inv, err := store.RotateInvitation(ctx, s.db, id, issuerID, hashToken(token), now, now.Add(InvitationTTL))
	if err != nil {
		return store.Invitation{}, "", err
	}
	return inv, token, nil
}

func (s *Service) RevokeInvitation(ctx context.Context, id, issuerID string) error {
	return store.RevokeInvitation(ctx, s.db, id, issuerID)
}

func (s *Service) InvitationByToken(ctx context.Context, token string) (store.Invitation, error) {
	return store.GetInvitationByTokenHash(ctx, s.db, hashToken(token), time.Now().UTC())
}

// AcceptInvitation never accepts client-supplied email or role. Check the
// token before hashing the password and again inside the mutation transaction.
func (s *Service) AcceptInvitation(ctx context.Context, token, name, password string) (store.User, string, error) {
	if _, err := s.InvitationByToken(ctx, token); err != nil {
		return store.User{}, "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return store.User{}, "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.User{}, "", err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	inv, err := store.GetInvitationByTokenHash(ctx, tx, hashToken(token), now)
	if err != nil {
		return store.User{}, "", err
	}
	// The database also invalidates invitations on ordinary account creation
	// or change of email. This delete names the credential being consumed.
	if err := store.DeleteInvitation(ctx, tx, inv.ID); err != nil {
		return store.User{}, "", err
	}
	user, err := store.CreateUser(ctx, tx, store.NewUser{Email: inv.Email, Role: inv.Role, Name: strings.TrimSpace(name), PasswordHash: hash})
	if err != nil {
		return store.User{}, "", err
	}
	if err := store.UpdateUserLastLogin(ctx, tx, user.ID, now); err != nil {
		return store.User{}, "", err
	}
	session, err := createSession(ctx, tx, user.ID)
	if err != nil {
		return store.User{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return store.User{}, "", err
	}
	user.LastLoginAt = &now
	return user, session, nil
}
