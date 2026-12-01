package skills

import (
	"errors"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// OutdatedSchema stamps the upgrade-check report.
const OutdatedSchema = "beacon-executor-outdated.v1"

// OutdatedReport answers one question: is a newer upstream tag available than
// the one this project pinned? It is read-only and degrades to known=false when
// the remote cannot be reached, rather than guessing a version.
type OutdatedReport struct {
	Schema    string   `json:"schema"`
	Remote    string   `json:"remote,omitempty"`
	Current   string   `json:"current_version,omitempty"`
	Commit    string   `json:"commit,omitempty"`
	Latest    string   `json:"latest_version,omitempty"`
	Available []string `json:"available_versions,omitempty"`
	UpToDate  bool     `json:"up_to_date"`
	Known     bool     `json:"known"`
	Reason    string   `json:"reason,omitempty"`
}

// ExecutorOutdated compares the pinned version with the tags the upstream
// repository advertises. current may be empty, in which case the checkout's own
// version stamp is used.
func ExecutorOutdated(root, current string) OutdatedReport {
	report := OutdatedReport{Schema: OutdatedSchema}
	if strings.TrimSpace(current) == "" {
		lock, err := BuildExecutorLock(root)
		if err != nil {
			report.Reason = "executor not readable: " + err.Error()
			return report
		}
		current = lock.Version
	}
	report.Current = current
	remote, err := executorRemote(root)
	if err != nil {
		report.Reason = "git remote unavailable: " + err.Error()
		return report
	}
	report.Remote = remote
	tags, err := fetchExecutorTags(remote)
	if err != nil {
		report.Reason = "upstream tags unavailable: " + err.Error()
		return report
	}
	report.Available = NewestTags(tags, 10)
	if len(report.Available) > 0 {
		report.Latest = report.Available[0]
	}
	report.Known = true
	report.UpToDate = report.Latest == "" || compareVersions(current, report.Latest) >= 0
	return report
}

func executorRemote(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "remote", "get-url", "origin").Output()
	if err != nil {
		return "", err
	}
	remote := strings.TrimSpace(string(out))
	if remote == "" {
		return "", errors.New("origin has no url")
	}
	return remote, nil
}

// fetchExecutorTags reads the advertised tags. --refs drops the peeled ^{}
// duplicates so one release does not appear twice.
func fetchExecutorTags(remote string) ([]string, error) {
	out, err := exec.Command("git", "ls-remote", "--tags", "--refs", remote).Output()
	if err != nil {
		return nil, err
	}
	var tags []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		tags = append(tags, strings.TrimPrefix(fields[1], "refs/tags/"))
	}
	if len(tags) == 0 {
		return nil, errors.New("upstream advertises no tags")
	}
	return tags, nil
}

// NewestTags keeps tags that carry a numeric version and returns at most limit
// of them, newest first. Tags without a number (a rolling branch) are ignored.
func NewestTags(tags []string, limit int) []string {
	type versioned struct {
		tag string
		v   []int
	}
	var list []versioned
	seen := map[string]bool{}
	for _, tag := range tags {
		v, ok := parseVersion(tag)
		if !ok {
			continue
		}
		key := versionKey(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		list = append(list, versioned{tag: tag, v: v})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return compareVersionSlices(list[i].v, list[j].v) > 0
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, item.tag)
	}
	return out
}

// parseVersion reads the leading dotted number of a tag. A suffix such as
// "-rc1" is not a version component, so 2.0.0-rc1 does not outrank 2.0.0.
func parseVersion(s string) ([]int, bool) {
	i := 0
	for i < len(s) && (s[i] < '0' || s[i] > '9') {
		i++
	}
	if i == len(s) {
		return nil, false
	}
	var parts []int
	cur := ""
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			cur += string(c)
		case c == '.' && cur != "":
			n, err := strconv.Atoi(cur)
			if err != nil {
				return nil, false
			}
			parts = append(parts, n)
			cur = ""
		default:
			i = len(s)
		}
	}
	if cur != "" {
		n, err := strconv.Atoi(cur)
		if err != nil {
			return nil, false
		}
		parts = append(parts, n)
	}
	if len(parts) < 2 {
		return nil, false
	}
	return parts, true
}

func compareVersions(a, b string) int {
	av, aok := parseVersion(a)
	bv, bok := parseVersion(b)
	switch {
	case !aok && !bok:
		return 0
	case !aok:
		return -1
	case !bok:
		return 1
	}
	return compareVersionSlices(av, bv)
}

func compareVersionSlices(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func versionKey(v []int) string {
	parts := make([]string, 0, len(v))
	for _, n := range v {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ".")
}
