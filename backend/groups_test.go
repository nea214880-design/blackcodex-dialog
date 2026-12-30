package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGroupTitle(t *testing.T) {
	for _, c := range []struct {
		name  string
		valid bool
	}{
		{"Группа", true}, {strings.Repeat("Я", 64), true}, {"", false}, {"Два\nряда", false}, {strings.Repeat("Я", 65), false},
	} {
		if validTitle(httptest.NewRecorder(), c.name) != c.valid {
			t.Errorf("%q", c.name)
		}
	}
}
func TestCreateGroupInput(t *testing.T) {
	for _, c := range []struct {
		body   string
		status int
	}{
		{`{"name":"Новая","memberIds":[]}`, 400},
		{`{"name":"Новая","memberIds":[1]}`, 400},
		{`{"name":"Новая","memberIds":[2,2]}`, 409},
		{`{"name":"   ","memberIds":[2]}`, 400},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://127.0.0.1:18780/api/groups", strings.NewReader(c.body))
		s := server{}
		s.createGroup(w, r, session{uid: 1})
		if w.Code != c.status {
			t.Errorf("%s: %d", c.body, w.Code)
		}
	}
}
