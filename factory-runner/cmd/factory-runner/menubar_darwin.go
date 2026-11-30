//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "menubar_darwin.h"
*/
import "C"

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/selfupdate/notification"
)

// iconTemplate is a monochrome template image; macOS tints it.
//
//go:embed assets/menubar-template.png
var iconTemplate []byte

// menubarIconSize is the glyph's point size; without it AppKit draws the 2x
// PNG at pixel size, far too large.
const menubarIconSize = 18

// pairTimeout bounds the pairing request.
const pairTimeout = 30 * time.Second

// ui is runMenu's argument, for the //export callbacks. Only touched on the
// main thread after runMenu sets it.
//
//nolint:gochecknoglobals // the //export callbacks take no arguments.
var ui menuInfo

// init keeps main on the main OS thread, which AppKit requires (locking in main
// is too late).
//
//nolint:gochecknoinits //only way to lock the main thread before main runs
func init() {
	runtime.LockOSThread()
}

// runMenu shows the status item and runs work beside it. Must run on the main OS
// thread. Work ending, for any reason, quits the app.
func runMenu(
	ctx context.Context,
	info menuInfo,
	work func(context.Context) error,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ui = info
	info.Control.SetNotifier(notification.Post)

	done := make(chan error, 1)
	go func() {
		done <- work(ctx)
		C.frTerminate()
	}()

	if !C.frRunApp() {
		fmt.Fprintln(os.Stderr, "factory-runner: not on the main thread, no menu bar")
		cancel()
	}
	return <-done
}

//export goAppDidFinishLaunching
func goAppDidFinishLaunching() {
	buildStatusItem()
	notification.RequestAuth()
	refreshMenu()
}

//export goSystemDidWake
func goSystemDidWake() {
	buildStatusItem()
	refreshMenu()
}

//export goMenuWillOpen
func goMenuWillOpen() {
	refreshMenu()
}

//export goMenuAction
func goMenuAction(action C.int) {
	switch action {
	case C.FRActionToggleRunner:
		if err := ui.Control.SetPaused(!ui.Control.Paused()); err != nil {
			fmt.Fprintln(os.Stderr, "factory-runner: stop/start:", err)
		}
		refreshMenu()
	case C.FRActionCheckUpdates:
		ui.Control.RequestCheck()
	case C.FRActionToggleLogin:
		toggleLoginItem()
		refreshMenu()
	case C.FRActionQuit:
		quit()
	case C.FRActionModeOff:
		chooseMode(runner.ModeOff)
	case C.FRActionModeClaude:
		chooseMode(runner.ModeClaude)
	case C.FRActionModeOpenCode:
		chooseMode(runner.ModeOpenCode)
	case C.FRActionAddRepo:
		addRepo()
	case C.FRActionPair:
		pair()
	default:
		if i := int(action) - C.FRActionSignInMCP; i >= 0 && i < C.FR_MAX_MCP_SIGNINS {
			signInMCP(i)
			return
		}
		if i := int(action) - C.FRActionRemoveRepo; i >= 0 && i < len(ui.Repos()) {
			if err := ui.RemoveRepo(ui.Repos()[i]); err != nil {
				report("remove repo", err)
			}
			refreshMenu()
			return
		}
		if n := int(action) - C.FRActionMaxJobs; n >= 1 && n <= C.FR_MAX_JOBS_CHOICES {
			if err := ui.SetMaxJobs(n); err != nil {
				fmt.Fprintln(os.Stderr, "factory-runner: jobs at once:", err)
			}
			refreshMenu()
		}
	}
}

// report logs a failed menu action and tells the owner, who has no terminal.
func report(what string, err error) {
	fmt.Fprintf(os.Stderr, "factory-runner: %s: %v\n", what, err)
	ui.Control.Notify(what + ": " + err.Error())
}

func chooseMode(mode string) {
	if err := ui.SetMode(mode); err != nil {
		report("mode", err)
	}
	refreshMenu()
}

// prompt asks for a line of text; ok is false when the owner cancelled.
func prompt(title, message, initial string) (string, bool) {
	t, m, i := C.CString(title), C.CString(message), C.CString(initial)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(m))
	defer C.free(unsafe.Pointer(i))
	out := C.frPrompt(t, m, i)
	if out == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), true
}

func addRepo() {
	repo, ok := prompt("Add repo", "Allow jobs on this repo (owner/name).", "")
	if !ok {
		return
	}
	if err := ui.AddRepo(strings.TrimSpace(repo)); err != nil {
		report("add repo", err)
	}
	refreshMenu()
}

// pair asks for the code and server, then pairs off the main thread so the menu
// stays responsive; the outcome is a notification.
func pair() {
	code, ok := prompt("Pair this Mac",
		"Pairing code from the board's Runners page.", "")
	if !ok || strings.TrimSpace(code) == "" {
		return
	}
	server, ok := prompt("Server", "API root to pair with.", ui.Server())
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), pairTimeout)
		defer cancel()
		if err := ui.Pair(ctx, strings.TrimSpace(code),
			strings.TrimSpace(server)); err != nil {
			report("pair", err)
			return
		}
		ui.Control.Notify("Paired. Choose a mode in the menu to start claiming jobs.")
	}()
}

// mcpSignInTimeout bounds the wait for the browser sign-in.
const mcpSignInTimeout = 6 * time.Minute

// signInMCP signs in the i-th server the menu offers, off the main thread so the
// menu stays responsive; the outcome is a notification.
func signInMCP(i int) {
	names := ui.MCPNeedingSignIn()
	if i >= len(names) {
		return
	}
	name := names[i]
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), mcpSignInTimeout)
		defer cancel()
		if err := ui.SignInMCP(ctx, name); err != nil {
			report("sign in to "+name, err)
			return
		}
		ui.Control.Notify("Signed in to " + name + ". The next job uses it.")
		refreshMenu()
	}()
}

// quit unloads the LaunchAgent, which stops this process and keeps launchd from
// starting it again until the next login. Run outside the agent (a terminal),
// there is nothing to unload, so it just terminates.
func quit() {
	target := fmt.Sprintf("gui/%d/%s", os.Getuid(), runner.LaunchAgentLabel)
	err := exec.CommandContext(context.Background(), "launchctl", "bootout", target).Run()
	if err != nil {
		C.frTerminate()
	}
}

func toggleLoginItem() {
	var err error
	if runner.LoginItemEnabled(ui.Home) {
		err = runner.DisableLoginItem(ui.Home)
	} else {
		_, err = runner.InstallLaunchAgent(ui.Home, ui.ExecPath)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "factory-runner: start at login:", err)
	}
}

func buildStatusItem() {
	var icon unsafe.Pointer
	if len(iconTemplate) > 0 {
		icon = unsafe.Pointer(&iconTemplate[0])
	}
	C.frBuildStatusItem(icon, C.size_t(len(iconTemplate)), C.double(menubarIconSize))
}

// refreshMenu writes the current status into the menu. Main thread only.
func refreshMenu() {
	s := ui.Control.Snapshot()
	lines := s.MenuLines(ui.Release, time.Now())

	header := C.CString(lines.Header)
	defer C.free(unsafe.Pointer(header))
	status := C.CString(lines.Status)
	defer C.free(unsafe.Pointer(status))
	beat := C.CString(lines.Heartbeat)
	defer C.free(unsafe.Pointer(beat))
	update := C.CString(lines.Update)
	defer C.free(unsafe.Pointer(update))

	mode := ui.Mode()
	C.frSetMenu(
		header, status, beat, update,
		C.bool(s.Paused), C.bool(runner.LoginItemEnabled(ui.Home)),
		C.int(ui.MaxJobs()),
		C.bool(mode == runner.ModeClaude), C.bool(mode == runner.ModeOpenCode),
		C.bool(s.Unpaired),
	)

	repos := ui.Repos()
	cRepos := make([]*C.char, len(repos))
	for i, r := range repos {
		cRepos[i] = C.CString(r)
	}
	defer func() {
		for _, p := range cRepos {
			C.free(unsafe.Pointer(p))
		}
	}()
	var first **C.char
	if len(cRepos) > 0 {
		first = &cRepos[0]
	}
	C.frSetRepos(first, C.int(len(cRepos)))

	mcp := ui.MCPNeedingSignIn()
	if len(mcp) > C.FR_MAX_MCP_SIGNINS {
		mcp = mcp[:C.FR_MAX_MCP_SIGNINS]
	}
	cMCP := make([]*C.char, len(mcp))
	for i, n := range mcp {
		cMCP[i] = C.CString(n)
	}
	defer func() {
		for _, p := range cMCP {
			C.free(unsafe.Pointer(p))
		}
	}()
	var firstMCP **C.char
	if len(cMCP) > 0 {
		firstMCP = &cMCP[0]
	}
	C.frSetMCPSignIns(firstMCP, C.int(len(cMCP)))
}
