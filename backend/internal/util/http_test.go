package util

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPErrorAndJSONResponses(t *testing.T) {
	err := HTTPError{Status: http.StatusTeapot, Detail: "short and stout"}
	if err.Error() != "short and stout" {
		t.Fatalf("HTTPError.Error()=%q, want detail", err.Error())
	}

	rec := httptest.NewRecorder()
	JSON(rec, http.StatusCreated, struct {
		OK bool `json:"ok"`
	}{OK: true})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusCreated)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type=%q, want json utf-8", got)
	}
	if got := rec.Body.String(); got != "{\"ok\":true}\n" {
		t.Fatalf("body=%q, want exact json", got)
	}
}

func TestErrorWritesPreciseStatusAndDetail(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "http error",
			err:        HTTPError{Status: http.StatusConflict, Detail: "version conflict"},
			wantStatus: http.StatusConflict,
			wantBody:   "{\"detail\":\"version conflict\"}\n",
		},
		{
			name:       "permission denied string",
			err:        errors.New("permission denied"),
			wantStatus: http.StatusForbidden,
			wantBody:   "{\"detail\":\"permission denied\"}\n",
		},
		{
			name:       "generic error",
			err:        errors.New("disk exploded"),
			wantStatus: http.StatusInternalServerError,
			wantBody:   "{\"detail\":\"internal server error\"}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Error(rec, tc.err)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d", rec.Code, tc.wantStatus)
			}
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body=%q, want %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestDecodeJSONRejectsMalformedAndUnknownFields(t *testing.T) {
	var ok struct {
		Name string `json:"name"`
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"Lab"}`))
	if err := DecodeJSON(req, &ok); err != nil {
		t.Fatalf("DecodeJSON valid body: %v", err)
	}
	if ok.Name != "Lab" {
		t.Fatalf("decoded name=%q, want Lab", ok.Name)
	}

	for _, body := range []string{`{"name":`, `{"name":"Lab","extra":true}`} {
		var out struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		err := DecodeJSON(req, &out)
		httpErr, ok := err.(HTTPError)
		if !ok {
			t.Fatalf("DecodeJSON(%q) err=%T %v, want HTTPError", body, err, err)
		}
		if httpErr.Status != http.StatusBadRequest || httpErr.Detail != "invalid json body" {
			t.Fatalf("DecodeJSON(%q) HTTPError=%#v, want 400 invalid json body", body, httpErr)
		}
	}
}
