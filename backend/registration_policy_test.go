package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignupPolicyFailsClosedAndRereads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registration")
	p := newSignupControl(path)
	if p.open() || newSignupControl("").open() || newSignupControl("relative").open() {
		t.Fatal("closed default")
	}
	write := func(contents string, mode os.FileMode) {
		t.Helper()
		tmp := filepath.Join(dir, "next")
		if e := os.WriteFile(tmp, []byte(contents), mode); e != nil {
			t.Fatal(e)
		}
		if e := os.Chmod(tmp, mode); e != nil {
			t.Fatal(e)
		}
		if e := os.Rename(tmp, path); e != nil {
			t.Fatal(e)
		}
	}
	write("open\n", 0644)
	if !p.open() {
		t.Fatal("regular open")
	}
	write("closed\n", 0644)
	if p.open() {
		t.Fatal("close on replacement")
	}
	for _, bad := range []string{"open", "OPEN\n", " open\n", "open\n\n", "open\r\n", "other"} {
		write(bad, 0644)
		if p.open() {
			t.Fatal("invalid contents cannot open")
		}
	}
	write("open\n", 0666)
	if p.open() {
		t.Fatal("group/world-writable policy")
	}
	file := filepath.Join(dir, "other")
	if e := os.WriteFile(file, []byte("open\n"), 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(file, filepath.Join(dir, "link")); e != nil {
		t.Fatal(e)
	}
	if newSignupControl(filepath.Join(dir, "link")).open() || newSignupControl(dir).open() {
		t.Fatal("symlink or directory cannot open")
	}
}
func TestSignupLimitsIsolatedFromLogin(t *testing.T) {
	p := newSignupControl("")
	now := time.Unix(100, 0)
	for n := 0; n < 3; n++ {
		if !p.allowIP(now, "2001:db8:42::1") {
			t.Fatal(n)
		}
	}
	if p.allowIP(now, "2001:db8:42::2") {
		t.Fatal("IPv6 prefix limit")
	}
	for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		for i := 0; i < 3; i++ {
			if !p.allowIP(now, ip) {
				t.Fatal("before global limit")
			}
		}
	}
	if p.allowIP(now, "192.0.2.6") || !p.allowIP(now.Add(time.Minute), "192.0.2.6") {
		t.Fatal("global limit and rollover")
	}
	var login loginIPLimiter
	if !login.allow(now, "2001:db8:42::2") {
		t.Fatal("signup cannot consume login IP budget")
	}
	if !p.allowAccount(now, "a@example.test", "test") || !p.allowAccount(now, "b@example.test", "test") || p.allowAccount(now, "c@example.test", "test") {
		t.Fatal("username budget")
	}
	if !p.allowAccount(now, "a@example.test", "test2") || p.allowAccount(now, "a@example.test", "test3") {
		t.Fatal("email budget")
	}
	if cap(p.active) != 1 {
		t.Fatal("signup worker limit")
	}
}
