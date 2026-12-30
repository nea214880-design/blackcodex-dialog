package main

import (
	"strconv"
	"strings"
)

type pollInput struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Multiple bool     `json:"multiple"`
}
type pollState struct {
	pollInput
	Closed bool             `json:"closed"`
	Votes  map[string][]int `json:"votes"`
}
type option struct {
	Text  string `json:"text"`
	Votes int    `json:"votes"`
}
type pollView struct {
	Voters   int      `json:"voters"`
	Question string   `json:"question"`
	Multiple bool     `json:"multiple"`
	Closed   bool     `json:"closed"`
	Options  []option `json:"options"`
	Choices  []int    `json:"choices"`
}

func (p *pollInput) valid() bool {
	p.Question = strings.TrimSpace(p.Question)
	if p.Question == "" || !validText(p.Question, 250) || len(p.Options) < 2 || len(p.Options) > 10 {
		return false
	}
	seen := map[string]bool{}
	for i, v := range p.Options {
		v = strings.TrimSpace(v)
		key := strings.ToLower(v)
		if v == "" || !validText(v, 120) || seen[key] {
			return false
		}
		seen[key] = true
		p.Options[i] = v
	}
	return true
}
func (p *pollState) vote(uid int64, choices []int) bool {
	if p.Closed || len(choices) == 0 || (!p.Multiple && len(choices) > 1) {
		return false
	}
	seen := map[int]bool{}
	for _, v := range choices {
		if v < 0 || v >= len(p.Options) || seen[v] {
			return false
		}
		seen[v] = true
	}
	p.Votes[strconv.FormatInt(uid, 10)] = choices
	return true
}
func (p *pollState) view(uid int64) *pollView {
	v := &pollView{Voters: len(p.Votes), Question: p.Question, Closed: p.Closed, Multiple: p.Multiple, Choices: []int{}}
	for _, name := range p.Options {
		v.Options = append(v.Options, option{Text: name})
	}
	for who, choices := range p.Votes {
		if who == strconv.FormatInt(uid, 10) {
			v.Choices = choices
		}
		for _, n := range choices {
			v.Options[n].Votes++
		}
	}
	return v
}
