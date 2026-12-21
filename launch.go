package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
)

// An empty dir means the directory this command was itself started in.
type invocation struct {
	Args []string
	Dir  string
}

// root is used only by a build from source. A released build names the app's
// own latest release: the workbench repository carries no tags, so what this
// build was compiled beside says nothing about what the app has published since.
// `go run <module>@latest` also ignores whatever module the user is standing in,
// so it runs the same from anywhere.
//
// A build from source runs `go run .` inside the app's own directory. That
// resolves both under the workspace above the checkout and in a bare clone of
// this repository, because the app's own go.mod anchors the build either way.
// Naming the app from the root as `./<dir>` would resolve only under the
// workspace: a nested module is not part of its parent.
func appInvocation(app App, version, root string) invocation {
	if isRelease(version) {
		return invocation{Args: []string{"run", app.Module() + "@latest"}}
	}
	return invocation{Args: []string{"run", "."}, Dir: filepath.Join(root, app.Dir)}
}

func launchInvocation(app App) (invocation, error) {
	version := ownVersion()
	if isRelease(version) {
		return appInvocation(app, version, ""), nil
	}
	root, err := workbenchRoot()
	if err != nil {
		return invocation{}, err
	}
	return appInvocation(app, version, root), nil
}

// Go writes "(devel)" for a build made from source and leaves the version empty
// when build info was stripped; neither can be handed to @latest.
func isRelease(version string) bool {
	switch version {
	case "", "(devel)", "devel":
		return false
	}
	return true
}

// "" when the binary carries no build information at all.
func ownVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

// Each app's go.mod declares a module of its own, so no app directory can
// answer to this command's module.
func workbenchRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if declaresRootModule(filepath.Join(dir, "go.mod")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no workbench checkout above %s (start it from one)", dir)
		}
		dir = parent
	}
}

func declaresRootModule(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) == "module "+rootModule {
			return true
		}
	}
	return false
}
