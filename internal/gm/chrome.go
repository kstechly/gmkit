package gm

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

//go:embed chrome_profile_cookies.py
var chromeProfileCookieReader string

// ChromeProfileCookies reads one explicit profile's current cookie database.
// Browser-level CDP follows the last-used profile, which may be another account.
// browser-cookie3 owns SQLite snapshots and OS keyring decryption; this wrapper
// never opens a tab, changes browser focus, or caches a credential snapshot.
// required names the cookies the caller's request needs (pairing or relay).
// uv runs online: hog's cache reapers (scratch-reap, uv-cache-prune) remove cached
// environments and wheels on the premise that uv fetches them again, which --offline
// forbids (n2d05fd2dd7: a reap at 17:20 on 11-14 left this reader unable to start).
func ChromeProfileCookies(ctx context.Context, cookieFile string, required []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "uv", "run", "--no-project", "--with", "browser-cookie3==0.20.1", "python", "-c", chromeProfileCookieReader, cookieFile)
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("Chrome profile cookie source unavailable: %w: %s", err, lastLine(exit.Stderr))
		}
		return nil, fmt.Errorf("Chrome profile cookie source unavailable: %w", err)
	}
	var cookies map[string]string
	if err := json.Unmarshal(output, &cookies); err != nil {
		return nil, fmt.Errorf("decode Chrome profile cookies: %w", err)
	}
	cookies = filterGoogleCookies(cookies)
	if err := validateGoogleCookies(cookies, required); err != nil {
		return nil, err
	}
	return cookies, nil
}

// lastLine is the last non-empty line of a child's stderr: uv and Python put the cause there.
func lastLine(stderr []byte) string {
	lines := strings.Split(strings.TrimSpace(string(stderr)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
