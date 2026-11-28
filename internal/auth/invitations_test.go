package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestInvitationIssueRotateAccept(t *testing.T) {
	svc, ctx := newTestService(t), t.Context()
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	inv, token, err := svc.CreateInvitation(ctx, "editor@example.com", store.RoleEditor, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || inv.Status != "pending" || inv.ExpiresAt.Sub(inv.CreatedAt) != 7*24*time.Hour {
		t.Fatalf("bad invitation metadata %+v", inv)
	}
	stored := ""
	if err := svc.db.QueryRowContext(ctx, "SELECT token_hash FROM user_invitations WHERE id=?", inv.ID).Scan(&stored); err != nil || stored != hashToken(token) {
		t.Fatal("invalid persisted invite hash", err)
	}
	if _, _, err := svc.CreateInvitation(ctx, "Editor@example.com", store.RoleOwner, owner.ID); !errors.Is(err, ErrInvitationPending) {
		t.Fatalf("duplicate invite = %v", err)
	}
	if _, _, err := svc.CreateInvitation(ctx, strings.ToUpper(owner.Email), store.RoleOwner, owner.ID); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("registered email = %v", err)
	}
	if _, err := svc.InvitationByToken(ctx, "invalid"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown token = %v", err)
	}
	if _, err := svc.InvitationByToken(ctx, stored); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("digest accepted: %v", err)
	}
	rotated, newToken, err := svc.RegenerateInvitation(ctx, inv.ID, owner.ID)
	if err != nil || newToken == token || rotated.ID != inv.ID {
		t.Fatalf("rotation failed: %v", err)
	}
	if _, _, err := svc.AcceptInvitation(ctx, token, "Old", "old-password"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("superseded invite = %v", err)
	}
	list, err := svc.ListInvitations(ctx)
	if err != nil || len(list) != 1 || list[0] != rotated {
		t.Fatalf("list = %+v, %v", list, err)
	}
	user, session, err := svc.AcceptInvitation(ctx, newToken, " Invited editor ", "chosen-password")
	if err != nil || user.Name != "Invited editor" || user.Email != inv.Email || user.Role != inv.Role {
		t.Fatalf("bad acceptance: %s %s %s, %v", user.Name, user.Email, user.Role, err)
	}
	got, err := svc.UserForSessionToken(ctx, session)
	if err != nil || got.ID != user.ID {
		t.Fatalf("missing session: %v", err)
	}
	if _, _, err := svc.Login(ctx, user.Email, "chosen-password"); err != nil {
		t.Fatalf("password unusable: %v", err)
	}
	if _, _, err := svc.AcceptInvitation(ctx, newToken, "Replay", "replay-password"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("replay = %v", err)
	}
	if list, err := svc.ListInvitations(ctx); err != nil || len(list) != 0 {
		t.Fatalf("list after accept = %v, %v", list, err)
	}
}

func TestInvitationExpiryRevocationAndDirectRegistration(t *testing.T) {
	svc, ctx := newTestService(t), t.Context()
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	email := "invitee@example.com"
	inv, token, err := svc.CreateInvitation(ctx, email, store.RoleEditor, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE user_invitations SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InvitationByToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired token = %v", err)
	}
	if list, err := svc.ListInvitations(ctx); err != nil || len(list) != 1 || list[0].Status != "expired" {
		t.Fatalf("expired list %v %v", list, err)
	}
	newInvite, token, err := svc.CreateInvitation(ctx, email, store.RoleOwner, owner.ID)
	if err != nil || newInvite.ID == inv.ID || newInvite.Role != store.RoleOwner {
		t.Fatalf("fresh invite after expiry: %v", err)
	}
	if err := svc.RevokeInvitation(ctx, newInvite.ID, "no-longer-an-owner"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoke without a current owner returned %v", err)
	}
	if err := svc.RevokeInvitation(ctx, newInvite.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InvitationByToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoked token = %v", err)
	}
	_, token, err = svc.CreateInvitation(ctx, email, store.RoleOwner, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	user, err := svc.CreateUser(ctx, NewUserInput{Name: "Manual", Email: strings.ToUpper(email), Role: store.RoleEditor, Password: "manual-password"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, "UPDATE users SET email=? WHERE id=?", "different@example.com", user.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AcceptInvitation(ctx, token, "Old link", "my-password"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("invite resurrected after existing registration changed address: %v", err)
	}
}

func TestInvitationConcurrentRedeemSingleAccount(t *testing.T) {
	svc, ctx := newTestService(t), t.Context()
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := svc.CreateInvitation(ctx, "team@example.com", store.RoleOwner, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, _, err := svc.AcceptInvitation(ctx, token, "Member", "team-password")
			results <- err
		}()
	}
	ok, missing := 0, 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			ok++
		case errors.Is(err, store.ErrNotFound):
			missing++
		default:
			t.Fatalf("unexpected redeem error %v", err)
		}
	}
	if ok != 1 || missing != 1 {
		t.Fatalf("redeem results %d successes, %d missing", ok, missing)
	}
	users, err := svc.ListUsers(ctx)
	if err != nil || len(users) != 2 {
		t.Fatalf("unexpected account count %d, %v", len(users), err)
	}
}

func TestInvitationInvalidatedOnEmailOrOwnerChange(t *testing.T) {
	svc, ctx := newTestService(t), t.Context()
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	next, err := svc.CreateUser(ctx, NewUserInput{Name: "New owner", Email: "next@example.com", Password: "owner-password", Role: store.RoleOwner})
	if err != nil {
		t.Fatal(err)
	}
	inv, token, err := svc.CreateInvitation(ctx, "future@example.com", store.RoleEditor, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE users SET email=? WHERE id=?`, inv.Email, next.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InvitationByToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("email change left live invite: %v", err)
	}
	_, token, err = svc.CreateInvitation(ctx, "team@example.com", store.RoleOwner, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	editor := store.RoleEditor
	if _, err := svc.UpdateUser(ctx, owner.ID, UpdateUserInput{Role: &editor}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InvitationByToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("former owner invite = %v", err)
	}
}

func TestInvitationAcceptRollbackAndRetry(t *testing.T) {
	ctx, svc := t.Context(), newTestService(t)
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	inv, token, err := svc.CreateInvitation(ctx, "retry@example.com", store.RoleEditor, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, "CREATE TRIGGER fail_session BEFORE INSERT ON sessions BEGIN SELECT RAISE(ABORT, 'test failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AcceptInvitation(ctx, token, "Retry", "retry-password"); err == nil {
		t.Fatal("redeemed when session creation failed")
	}
	if _, err := store.GetUserByEmail(ctx, svc.db, inv.Email); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("partial account survived: %v", err)
	}
	if _, err := svc.InvitationByToken(ctx, token); err != nil {
		t.Fatalf("lost invitation during rollback: %v", err)
	}
	if _, err := svc.db.ExecContext(ctx, "DROP TRIGGER fail_session"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AcceptInvitation(ctx, token, "Retry", "retry-password"); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
}

func TestInvitationConcurrentDirectRegistration(t *testing.T) {
	ctx, svc := t.Context(), newTestService(t)
	owner, _, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatal(err)
	}
	inv, token, err := svc.CreateInvitation(ctx, "parallel@example.com", store.RoleOwner, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	direct, accept := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := svc.CreateUser(ctx, NewUserInput{Name: "Manual", Email: inv.Email, Role: store.RoleEditor, Password: "manual-password"})
		direct <- err
	}()
	go func() {
		_, _, err := svc.AcceptInvitation(ctx, token, "Invited", "invite-password")
		accept <- err
	}()
	created, redeemed := <-direct, <-accept
	user, err := store.GetUserByEmail(ctx, svc.db, inv.Email)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case created == nil && errors.Is(redeemed, store.ErrNotFound):
		if user.Role != store.RoleEditor {
			t.Fatal("invite overwrote manually assigned role")
		}
	case redeemed == nil && errors.Is(created, ErrEmailTaken):
		if user.Role != store.RoleOwner {
			t.Fatal("manual update overwrote invited role")
		}
	default:
		t.Fatalf("direct creation returned %v, invitation acceptance returned %v", created, redeemed)
	}
	if _, err := svc.InvitationByToken(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("link still usable: %v", err)
	}
}
