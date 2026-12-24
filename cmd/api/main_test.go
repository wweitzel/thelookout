package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWelcome(t *testing.T) {
	w := httptest.NewRecorder()
	welcome(w, httptest.NewRequest("GET", "/", nil))

	want := `{"message":"Welcome to the lookout!"}`
	if got := strings.TrimSpace(w.Body.String()); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
