package svn

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// Only the filename encoding should vary. Keep every other category in C as
// before: in particular, revert and patch parse svn's English notifications.
func svnEnvironment(env []string, ctype string) []string {
	env = slices.DeleteFunc(env, func(entry string) bool { return strings.HasPrefix(entry, "LC_") })
	return append(env, "LANG=C", "LANGUAGE=C", "LC_MESSAGES=C", "LC_CTYPE="+ctype)
}

// Locale names vary across systems. Discover them once, not on every status poll.
var svnPathLocale = sync.OnceValues(func() (string, error) {
	inherited := cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_CTYPE"), os.Getenv("LANG"), "C")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "locale", "-a")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		// Minimal systems may omit locale(1). Keep the user's effective filename
		// encoding rather than guessing which locale names libc accepts.
		return inherited, nil
	}
	if err != nil {
		return "", fmt.Errorf("list installed locales: %w", err)
	}
	return choosePathLocale(string(out), inherited), nil
})

func choosePathLocale(installed, inherited string) string {
	var fallback string
	for name := range strings.FieldsSeq(installed) {
		base, _, _ := strings.Cut(name, "@")
		key := strings.ToLower(strings.ReplaceAll(base, "-", ""))
		if key != "utf8" && !strings.HasSuffix(key, ".utf8") {
			continue
		}
		if strings.EqualFold(name, inherited) {
			return name
		}
		if fallback == "" || key == "c.utf8" {
			fallback = name
		}
	}
	return cmp.Or(fallback, inherited)
}
