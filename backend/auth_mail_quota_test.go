package main

import "testing"

func TestMailQuotaConfiguration(t *testing.T) {
	for _, name := range []string{"DIALOG_AUTH_MAIL_DAILY_CAP", "DIALOG_AUTH_MAIL_31DAY_CAP", "DIALOG_AUTH_MAIL_RESET_RESERVE"} {
		t.Setenv(name, "")
	}
	want := authMailQuota{50, 100, 20}
	got, e := authQuotaFromEnv()
	if e != nil || got != want {
		t.Fatalf("default quota %v (err=%t)", got, e != nil)
	}
	t.Setenv("DIALOG_AUTH_MAIL_31DAY_CAP", "10")
	got, e = authQuotaFromEnv()
	if e != nil || got != (authMailQuota{50, 10, 10}) {
		t.Fatal("conservative default reserve")
	}
	t.Setenv("DIALOG_AUTH_MAIL_31DAY_CAP", "0")
	got, e = authQuotaFromEnv()
	if e != nil || got != (authMailQuota{50, 0, 0}) {
		t.Fatal("zero-cap pause")
	}
	for _, v := range []string{"01", "-1", "100001", "abc", " 5", "+7"} {
		t.Setenv("DIALOG_AUTH_MAIL_31DAY_CAP", v)
		if _, e = authQuotaFromEnv(); e == nil {
			t.Fatalf("bad cap accepted: %q", v)
		}
	}
	t.Setenv("DIALOG_AUTH_MAIL_31DAY_CAP", "100")
	for _, v := range []string{"0", "101", "-2", "01", "abc"} {
		t.Setenv("DIALOG_AUTH_MAIL_RESET_RESERVE", v)
		if _, e = authQuotaFromEnv(); e == nil {
			t.Fatalf("bad reserve accepted: %q", v)
		}
	}
}
