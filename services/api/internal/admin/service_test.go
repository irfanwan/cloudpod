package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"clouddeck/api/internal/admin"
)

type stubAdminRepo struct {
	deletedID uuid.UUID
}

func (s *stubAdminRepo) GetOverview(_ context.Context) (admin.PlatformOverview, error) {
	return admin.PlatformOverview{}, nil
}
func (s *stubAdminRepo) ListUsers(_ context.Context) ([]admin.UserSummary, error) { return nil, nil }
func (s *stubAdminRepo) UpdateUserRole(_ context.Context, id uuid.UUID, role string) (admin.UserSummary, error) {
	return admin.UserSummary{ID: id, Role: role}, nil
}
func (s *stubAdminRepo) UpdateUserStatus(_ context.Context, id uuid.UUID, isActive bool) (admin.UserSummary, error) {
	return admin.UserSummary{ID: id, IsActive: isActive}, nil
}
func (s *stubAdminRepo) ListUserRuntimeIDs(_ context.Context, _ uuid.UUID) ([]string, error) {
	return nil, nil
}
func (s *stubAdminRepo) DeleteUserCascade(_ context.Context, id uuid.UUID) error {
	s.deletedID = id
	return nil
}
func (s *stubAdminRepo) PromoteAdminByEmail(_ context.Context, _ string) error { return nil }

func TestAdminServiceGuards(t *testing.T) {
	repo := &stubAdminRepo{}
	svc := admin.NewService(repo, nil)
	ctx := context.Background()

	adminID := uuid.New()
	otherID := uuid.New()

	if err := svc.DeleteUser(ctx, adminID, adminID); !errors.Is(err, admin.ErrCannotModifySelf) {
		t.Fatalf("expected ErrCannotModifySelf on self-delete, got %v", err)
	}

	if _, err := svc.UpdateUserRole(ctx, adminID, adminID, "user"); !errors.Is(err, admin.ErrCannotModifySelf) {
		t.Fatalf("expected ErrCannotModifySelf on self-demote, got %v", err)
	}

	if _, err := svc.UpdateUserRole(ctx, adminID, otherID, "superroot"); !errors.Is(err, admin.ErrInvalidRole) {
		t.Fatalf("expected ErrInvalidRole for invalid role, got %v", err)
	}

	if err := svc.DeleteUser(ctx, adminID, otherID); err != nil {
		t.Fatalf("expected DeleteUser to succeed for other user, got %v", err)
	}
	if repo.deletedID != otherID {
		t.Fatalf("expected deletedID %s, got %s", otherID, repo.deletedID)
	}
}
