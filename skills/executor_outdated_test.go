package skills

import (
	"strings"
	"testing"
)

func TestNewestTagsOrdersNumericNotLexicographic(t *testing.T) {
	tags := []string{
		"v0.9.160", "0.9.161", "v0.10.0", "0.9.161", "release-1.0.0", "nightly", "before-1",
	}
	got := NewestTags(tags, 10)
	want := []string{"release-1.0.0", "v0.10.0", "0.9.161", "v0.9.160"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if n := len(NewestTags(tags, 2)); n != 2 {
		t.Fatalf("limit not applied: %d", n)
	}
	if len(NewestTags([]string{"nightly", "main"}, 5)) != 0 {
		t.Fatal("tags without a version must be ignored")
	}
}

func TestCompareVersionsIsNumeric(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.9.161", "0.10.0", -1},
		{"0.10.0", "0.9.161", 1},
		{"v1.2.3", "1.2.3", 0},
		{"1.2", "1.2.0", 0},
		{"2.0.0", "2.0.0-rc1", 0},
		{"", "1.0.0", -1},
		{"1.0.0", "", 1},
		{"", "", 0},
	}
	for _, tc := range cases {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareVersions(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestExecutorOutdatedDegradesOffline(t *testing.T) {
	// A plain directory has no git remote: the check must say unknown, not
	// guess that the pinned version is current.
	rep := ExecutorOutdated(executorFixture(t, false), "9.9.9")
	if rep.Known {
		t.Fatalf("no remote should leave the check unknown: %+v", rep)
	}
	if !strings.Contains(rep.Reason, "git remote unavailable") {
		t.Fatalf("reason: %q", rep.Reason)
	}
}
