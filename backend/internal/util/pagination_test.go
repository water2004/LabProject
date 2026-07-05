package util

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestParsePageSizeDefaultsClampsAndParses(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want int
	}{
		{name: "missing", url: "/items", want: DefaultPageSize},
		{name: "invalid", url: "/items?limit=abc", want: DefaultPageSize},
		{name: "zero", url: "/items?limit=0", want: DefaultPageSize},
		{name: "negative", url: "/items?limit=-1", want: DefaultPageSize},
		{name: "valid", url: "/items?limit=37", want: 37},
		{name: "clamped", url: "/items?limit=1000", want: MaxPageSize},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			if got := ParsePageSize(req); got != tc.want {
				t.Fatalf("ParsePageSize(%s)=%d, want %d", tc.url, got, tc.want)
			}
		})
	}
}

func TestCursorRoundTripEmptyAndInvalidInputs(t *testing.T) {
	type cursor struct {
		UpdatedAt int64  `json:"u"`
		ID        string `json:"i"`
	}
	want := cursor{UpdatedAt: 12345, ID: "prj_abc"}
	raw, err := EncodeCursor(want)
	if err != nil {
		t.Fatalf("EncodeCursor: %v", err)
	}
	var got cursor
	ok, err := DecodeCursor(raw, &got)
	if err != nil || !ok {
		t.Fatalf("DecodeCursor valid ok=%v err=%v, want ok", ok, err)
	}
	if got != want {
		t.Fatalf("decoded cursor=%#v, want %#v", got, want)
	}

	got = cursor{UpdatedAt: 9, ID: "keep"}
	ok, err = DecodeCursor("", &got)
	if err != nil || ok {
		t.Fatalf("DecodeCursor empty ok=%v err=%v, want false nil", ok, err)
	}
	if got != (cursor{UpdatedAt: 9, ID: "keep"}) {
		t.Fatalf("empty cursor mutated output to %#v", got)
	}

	for _, raw := range []string{"not base64", base64.RawURLEncoding.EncodeToString([]byte("{"))} {
		ok, err := DecodeCursor(raw, &got)
		var httpErr HTTPError
		if ok || !errors.As(err, &httpErr) {
			t.Fatalf("DecodeCursor invalid %q ok=%v err=%v, want HTTPError", raw, ok, err)
		}
		if httpErr.Status != http.StatusBadRequest || httpErr.Detail != "invalid cursor" {
			t.Fatalf("DecodeCursor invalid %q HTTPError=%#v, want 400 invalid cursor", raw, httpErr)
		}
	}
}

func TestPageJSONEnvelope(t *testing.T) {
	items := []string{"a", "b"}
	got := PageJSON(items, "next", 30)
	want := map[string]any{
		"items":       items,
		"has_next":    true,
		"next_cursor": "next",
		"page_size":   30,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PageJSON with next=%#v, want %#v", got, want)
	}

	got = PageJSON([]string{}, "", 20)
	if got["has_next"] != false || got["next_cursor"] != "" || got["page_size"] != 20 {
		t.Fatalf("PageJSON empty next=%#v, want no next and page_size 20", got)
	}
}
