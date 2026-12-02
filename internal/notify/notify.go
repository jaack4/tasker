// Package notify sends best-effort desktop notifications.
package notify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Send rings the terminal bell and shows a desktop notification when the
// platform supports one (osascript on macOS, notify-send on Linux). Failures are
// ignored: a missing notifier must never interrupt the app.
func Send(title, body string) {
	fmt.Fprint(os.Stderr, "\a")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		// Pass text as argv so titles containing quotes cannot break the script.
		cmd = exec.CommandContext(ctx, "osascript",
			"-e", "on run argv",
			"-e", `display notification (item 2 of argv) with title (item 1 of argv) sound name "Glass"`,
			"-e", "end run",
			title, body)
	case "linux", "freebsd", "openbsd", "netbsd":
		if _, err := exec.LookPath("notify-send"); err != nil {
			return
		}
		cmd = exec.CommandContext(ctx, "notify-send", "--app-name=tasker", title, body)
	default:
		return
	}
	_ = cmd.Run()
}
