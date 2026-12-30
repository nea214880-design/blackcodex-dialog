package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVoiceEndpointLoopback(t *testing.T) {
	for in, want := range map[string]string{
		"ws://127.0.0.1:17881":          "ws://127.0.0.1:17881",
		"ws://[::1]:17881":              "ws://[::1]:17881",
		"ws://127.0.0.1:65536":          "",
		"ws://example.org:17881":        "",
		"ws://127.0.0.1:17881/other":    "",
		"ws://x@127.0.0.1:17881":        "",
		"ws://127.0.0.1:17881?":         "",
		"ws://127.0.0.1:17881#fragment": "",
	} {
		if got := safeVoiceURL(in); got != want {
			t.Errorf("%q => %q, want %q", in, got, want)
		}
	}
	t.Setenv("DIALOG_LK_URL", "ws://127.0.0.1:17881")
	w := httptest.NewRecorder()
	guard("18780", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).
		ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:18780/", nil))
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "ws://127.0.0.1:18780") || strings.Contains(csp, ":17881") {
		t.Fatal("unexpected media CSP origin")
	}
}
func TestVoiceClosureDoesNotReleaseOtherLease(t *testing.T) {
	s := server{voice: voiceRuntime{leases: map[int64]voiceLease{3: {callID: 14}, 4: {callID: 15}}}}
	c := voiceCall{ID: 14, Caller: 3, Target: 4, Kind: "dm", Participants: []voiceMember{{ID: 3, State: "joined"}, {ID: 4, State: "invited"}}}
	if c.targetFor(3) != 4 || c.targetFor(4) != 3 {
		t.Fatal("DM peer identity")
	}
	s.markVoiceClosed(&c, "missed")
	if c.Ended == nil || c.Status != "missed" || c.member(3).State != "left" || c.member(4).State != "missed" || s.voice.leases[3].callID != 0 || s.voice.leases[4].callID != 15 {
		t.Fatal("incorrect closure or lease released")
	}
}
