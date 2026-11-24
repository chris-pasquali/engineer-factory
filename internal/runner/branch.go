package runner

import (
	"fmt"
	"strings"
)

// BranchName is the factory branch for one run. M3 pushes this and does not open a PR.
func BranchName(taskID string, attempt int) string {
	if attempt <= 0 {
		attempt = 1
	}
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, taskID)
	safe = strings.Trim(safe, "-")
	if safe == "" {
		safe = "task"
	}
	return fmt.Sprintf("factory/%s-r%d", safe, attempt)
}
