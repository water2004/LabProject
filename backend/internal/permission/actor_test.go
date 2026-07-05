package permission

import (
	"errors"
	"testing"
)

func TestActorPermissionsAndSubject(t *testing.T) {
	actor := NewActor("usr_123", []string{"project.read.owned", "project.update.owned"})

	if actor.UserID != "usr_123" {
		t.Fatalf("UserID=%q, want usr_123", actor.UserID)
	}
	if actor.SubjectID != "user:usr_123" {
		t.Fatalf("SubjectID=%q, want user:usr_123", actor.SubjectID)
	}
	if !actor.Has("project.read.owned") {
		t.Fatal("Has(project.read.owned)=false, want true")
	}
	if actor.Has("project.read.any") {
		t.Fatal("Has(project.read.any)=true, want false")
	}
	if !actor.HasAny("project.read.any", "project.update.owned") {
		t.Fatal("HasAny missing then present=false, want true")
	}
	if actor.HasAny("project.read.any", "user.read.any") {
		t.Fatal("HasAny all missing=true, want false")
	}
	if err := actor.Require("project.update.owned"); err != nil {
		t.Fatalf("Require existing permission: %v", err)
	}
	if err := actor.Require("project.archive.any"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Require missing err=%v, want ErrForbidden", err)
	}
}
