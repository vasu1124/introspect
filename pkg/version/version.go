// Package version reports which build of introspect is running.
//
// gitVersion is bumped by release-please. The other values come from the Go
// toolchain's embedded VCS info, or from -ldflags "-X ..." at build time
// (see the Dockerfile).
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	apimachineryversion "k8s.io/apimachinery/pkg/version"
)

var (
	gitVersion   = "1.5.0" // x-release-please-version
	gitCommit    = "dev"
	gitTreeState = ""
	buildDate    = "1970-01-01T00:00:00Z"
	gitMajor     string
	gitMinor     string
	// Version is the exported git version string.
	Version = gitVersion
	// Flag is true when patch version is even (for UI toggling).
	Flag bool
)

// GetPatchVersion returns the patch number of gitVersion, e.g. 2 for "1.3.2"
// or "1.3.2-dirty". It returns 0 if there is no patch number.
func GetPatchVersion() int {
	parts := strings.Split(gitVersion, ".")
	if len(parts) < 3 {
		return 0
	}
	patch, _, _ := strings.Cut(parts[2], "-") // drop suffixes like "-dirty"
	n, _ := strconv.Atoi(patch)
	return n
}

func init() {
	// Only use the toolchain's VCS info if -ldflags did not already set a commit.
	if info, ok := debug.ReadBuildInfo(); ok && gitCommit == "dev" {
		modified := false
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				gitCommit = setting.Value
			case "vcs.time":
				buildDate = setting.Value
			case "vcs.modified":
				modified, _ = strconv.ParseBool(setting.Value)
			}
		}
		if modified {
			gitCommit += "+CHANGES"
			gitVersion += "-dirty"
			gitTreeState = "dirty"
		}
	}
	if parts := strings.Split(gitVersion, "."); len(parts) >= 2 {
		gitMajor = parts[0]
		gitMinor = parts[1]
	}
	Version = gitVersion
	Flag = GetPatchVersion()%2 == 0
}

// Get returns the overall codebase version. It's for detecting
// what code a binary was built from.
func Get() apimachineryversion.Info {
	return apimachineryversion.Info{
		Major:        gitMajor,
		Minor:        gitMinor,
		GitVersion:   gitVersion,
		GitCommit:    gitCommit,
		GitTreeState: gitTreeState,
		BuildDate:    buildDate,
		GoVersion:    runtime.Version(),
		Compiler:     runtime.Compiler,
		Platform:     fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}
