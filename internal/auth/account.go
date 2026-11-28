package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/store"
)

type AccountUpdate struct {
	Name, Slug, Bio, Website, Location, Avatar *string
	Email                                      *string
	NewPassword                                *string
	CurrentPassword                            string
}

// ChangesCredentials reports whether this patch asks for password verification.
func (in AccountUpdate) ChangesCredentials(user store.User) bool {
	return in.NewPassword != nil || (in.Email != nil && !strings.EqualFold(*in.Email, user.Email))
}

// UpdateAccount verifies sensitive changes outside the write transaction. The
// session and verified credentials are rechecked before committing any fields.
func (s *Service) UpdateAccount(ctx context.Context, before store.User, token string, in AccountUpdate) (store.User, error) {
	changeEmail := in.Email != nil && !strings.EqualFold(*in.Email, before.Email)
	credentialChange := in.ChangesCredentials(before)
	if credentialChange {
		if in.CurrentPassword == "" {
			return store.User{}, ErrInvalidCredentials
		}
		ok, err := VerifyPassword(in.CurrentPassword, before.PasswordHash)
		if err != nil {
			return store.User{}, err
		}
		if !ok {
			return store.User{}, ErrInvalidCredentials
		}
	}
	var newHash string
	var err error
	if in.NewPassword != nil {
		newHash, err = HashPassword(*in.NewPassword)
		if err != nil {
			return store.User{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.User{}, err
	}
	defer tx.Rollback()
	sess, err := store.GetValidSessionByTokenHash(ctx, tx, hashToken(token), time.Now().UTC())
	if err != nil {
		return store.User{}, err
	}
	if sess.UserID != before.ID {
		return store.User{}, store.ErrNotFound
	}
	account, err := store.GetUserByID(ctx, tx, sess.UserID)
	if err != nil {
		return store.User{}, err
	}
	if credentialChange && (account.PasswordHash != before.PasswordHash || account.Email != before.Email) {
		return store.User{}, ErrInvalidCredentials
	}
	if changeEmail {
		_, err := store.GetUserByEmail(ctx, tx, *in.Email)
		if err == nil {
			return store.User{}, ErrEmailTaken
		}
		if !errors.Is(err, store.ErrNotFound) {
			return store.User{}, err
		}
		account.Email = *in.Email
	}
	if in.Name != nil {
		account.Name = *in.Name
	}
	if in.Slug != nil {
		slug := content.Slugify(*in.Slug)
		if slug == "" {
			return store.User{}, ErrSlugTaken
		}
		existing, err := store.GetUserBySlug(ctx, tx, slug)
		if err == nil && existing.ID != account.ID {
			return store.User{}, ErrSlugTaken
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return store.User{}, err
		}
		account.Slug = slug
	}
	if in.Bio != nil {
		account.Bio = strings.TrimSpace(*in.Bio)
	}
	if in.Website != nil {
		account.Website = strings.TrimSpace(*in.Website)
	}
	if in.Location != nil {
		account.Location = strings.TrimSpace(*in.Location)
	}
	if in.Avatar != nil {
		avatar := strings.TrimSpace(*in.Avatar)
		if avatar != "" {
			if _, err := store.GetMediaByID(ctx, tx, avatar); err != nil {
				return store.User{}, err
			}
		}
		account.Avatar = avatar
	}
	if newHash != "" {
		account.PasswordHash = newHash
	}
	account.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if _, err = tx.ExecContext(ctx, `UPDATE users SET name=?, email=?, password_hash=?, updated_at=?, slug=?, bio=?, website=?, location=?, avatar=NULLIF(?, '') WHERE id=?`,
		account.Name, account.Email, account.PasswordHash, account.UpdatedAt.Format(time.RFC3339), account.Slug, account.Bio, account.Website, account.Location, account.Avatar, account.ID); err != nil {
		return store.User{}, err
	}
	if credentialChange {
		if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=? AND id<>?`, account.ID, sess.ID); err != nil {
			return store.User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return store.User{}, err
	}
	return account, nil
}
