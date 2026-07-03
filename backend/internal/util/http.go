package util

import (
	"encoding/json"
	"errors"
	"net/http"
)

type HTTPError struct {
	Status int
	Detail string
}

func (e HTTPError) Error() string {
	return e.Detail
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func Error(w http.ResponseWriter, err error) {
	var httpErr HTTPError
	if errors.As(err, &httpErr) {
		JSON(w, httpErr.Status, map[string]string{"detail": httpErr.Detail})
		return
	}
	if err != nil && err.Error() == "permission denied" {
		JSON(w, http.StatusForbidden, map[string]string{"detail": "permission denied"})
		return
	}
	JSON(w, http.StatusInternalServerError, map[string]string{"detail": "internal server error"})
}

func DecodeJSON(r *http.Request, out any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return HTTPError{Status: http.StatusBadRequest, Detail: "invalid json body"}
	}
	return nil
}
