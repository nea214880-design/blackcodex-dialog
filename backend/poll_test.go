package main

import "testing"

func TestPollVisibilityAndReplacement(t *testing.T) {
	p := pollState{pollInput: pollInput{Question: "Выберите время", Options: []string{"Утром", "Вечером"}, Multiple: true}, Votes: map[string][]int{}}
	if !p.valid() || !p.vote(1, []int{0, 1}) || !p.vote(2, []int{1}) || !p.vote(1, []int{0}) {
		t.Fatal("normal voting rejected")
	}
	view := p.view(1)
	if len(view.Choices) != 1 || view.Choices[0] != 0 || len(p.view(3).Choices) != 0 || view.Options[0].Votes != 1 || view.Options[1].Votes != 1 {
		t.Fatal("private selection or aggregate mismatch")
	}
	p.Closed = true
	if p.vote(1, []int{1}) {
		t.Fatal("closed poll accepted a change")
	}
}
func TestPollInput(t *testing.T) {
	p := pollState{pollInput: pollInput{Question: "Какой вариант?", Options: []string{"Один", "один "}}, Votes: map[string][]int{}}
	if p.valid() {
		t.Fatal("duplicate option")
	}
	p.Options[1] = "Другой"
	if !p.valid() || p.vote(2, nil) || p.vote(2, []int{0, 1}) || p.vote(2, []int{2}) || !p.vote(2, []int{1}) {
		t.Fatal("single selection constraint")
	}
}
