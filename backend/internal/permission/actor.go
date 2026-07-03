package permission

import "errors"

var ErrForbidden = errors.New("permission denied")

type Actor struct {
	UserID      string
	SubjectID   string
	Permissions map[string]bool
}

func (a Actor) Has(code string) bool {
	return a.Permissions[code]
}

func (a Actor) HasAny(codes ...string) bool {
	for _, code := range codes {
		if a.Has(code) {
			return true
		}
	}
	return false
}

func (a Actor) Require(code string) error {
	if !a.Has(code) {
		return ErrForbidden
	}
	return nil
}

func NewActor(userID string, permissions []string) Actor {
	bits := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		bits[permission] = true
	}
	return Actor{
		UserID:      userID,
		SubjectID:   "user:" + userID,
		Permissions: bits,
	}
}
