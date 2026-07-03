package database

import (
	"errors"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

func validateCreateUserInput(input CreateUserInput) error {
	if err := validateEmail(input.Email); err != nil {
		return err
	}
	if err := validatePassword(input.Password); err != nil {
		return err
	}
	if strings.TrimSpace(input.DisplayName) == "" {
		return ErrInvalidDisplayName
	}
	if input.RoleID != RoleProjectLeader && input.RoleID != RoleAdmin {
		return ErrInvalidRole
	}
	return nil
}

func validateEmail(email string) error {
	trimmed := strings.TrimSpace(email)
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return ErrInvalidEmail
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return ErrInvalidPassword
	}
	return nil
}

func mapUserWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "email") {
			return ErrDuplicateEmail
		}
	}
	return err
}
