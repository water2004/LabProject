package database

import "errors"

const (
	RoleProjectLeader = "project_leader"
	RoleAdmin         = "admin"
)

var (
	ErrAlreadyInitialized = errors.New("system already initialized")
	ErrDuplicateEmail     = errors.New("email already exists")
	ErrInvalidEmail       = errors.New("invalid email")
	ErrInvalidPassword    = errors.New("password must be at least 8 characters")
	ErrInvalidRole        = errors.New("invalid user role")
	ErrInvalidStatus      = errors.New("invalid user status")
	ErrInvalidDisplayName = errors.New("display name is required")
	ErrInvalidCurrentPass = errors.New("current password is incorrect")
	ErrNoAccountChanges   = errors.New("no account changes provided")
	ErrUserNotFound       = errors.New("user not found")
)

type CreateUserInput struct {
	Email       string
	Password    string
	DisplayName string
	RoleID      string
}
