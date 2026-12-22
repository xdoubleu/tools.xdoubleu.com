package services

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

var (
	// dependsLine finds a "Depends on" line, or a "Depends on:" sentence later on one.
	dependsLine = regexp.MustCompile(
		`(?im)^\W*depends on\b:?(.*)$|[.;!?]\s+\W*depends on\s*:(.*)$`)
	dependsTask  = regexp.MustCompile(`\bT-(\d+)\b`)
	dependsSlice = regexp.MustCompile(`(?i)\bslice\s+\d+\s*/\s*\d+`)
)

// checkDependencies refuses Ready for a task whose "Depends on" text names work no
// task tracks: a T-number that doesn't exist, or a slice by position ("slice 1/5"),
// which no task answers to. Pickup could never tell when either is met.
func (s *TaskService) checkDependencies(ctx context.Context, body string) error {
	var nums []int64
	var untracked []string
	for _, m := range dependsLine.FindAllStringSubmatch(body, -1) {
		text := m[1] + m[2]
		for _, t := range dependsTask.FindAllStringSubmatch(text, -1) {
			if n, err := strconv.ParseInt(t[1], 10, 64); err == nil {
				nums = append(nums, n)
			}
		}
		untracked = append(untracked, dependsSlice.FindAllString(text, -1)...)
	}
	if len(nums) > 0 {
		found, err := s.repo.ByKeys(ctx, nil, nums)
		if err != nil {
			return err
		}
		untracked = append(untracked, droppedMissing(nums, found)...)
	}
	if len(untracked) == 0 {
		return nil
	}
	return badRequest("it depends on " + strings.Join(untracked, ", ") +
		", which no task tracks; file the task and name it as T-n, or drop the line")
}

// droppedMissing names the numbers no found task carries.
func droppedMissing(nums []int64, found []models.Task) []string {
	have := make(map[int64]bool, len(found))
	for i := range found {
		have[found[i].Number] = true
	}
	var out []string
	seen := map[int64]bool{}
	for _, n := range nums {
		if !have[n] && !seen[n] {
			seen[n] = true
			out = append(out, models.TaskRef(n))
		}
	}
	return out
}
