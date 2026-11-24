package ops

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// CheckMigrations requires each numbered up migration to have a matching down file.
func CheckMigrations(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	ups := map[string]bool{}
	downs := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			ups[strings.TrimSuffix(name, ".up.sql")] = true
		case strings.HasSuffix(name, ".down.sql"):
			downs[strings.TrimSuffix(name, ".down.sql")] = true
		}
	}
	if len(ups) == 0 {
		return fmt.Errorf("no migrations in %s", dir)
	}
	var names []string
	for name := range ups {
		names = append(names, name)
		if !downs[name] {
			return fmt.Errorf("migration %s is missing a down file", name)
		}
	}
	sort.Strings(names)
	prev := ""
	for _, name := range names {
		num := strings.SplitN(name, "_", 2)[0]
		if prev != "" && num <= prev {
			return fmt.Errorf("migration %s is not after %s", name, prev)
		}
		prev = num
	}
	return nil
}
