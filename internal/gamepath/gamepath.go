// Package gamepath parses Steam game executable paths.
package gamepath

import (
	"errors"
	"strings"
)

func isSep(c byte) bool { return c == '\\' || c == '/' }

// GameName returns the folder name directly under Steam's "common" directory,
// e.g. `D:\Steam\steamapps\common\Hades\x64\Hades.exe` -> "Hades".
// Both Windows and POSIX separators are accepted.
func GameName(path string) (string, error) {
	i := strings.Index(path, "common")
	if i < 0 {
		return "", errors.New(`path does not contain a "common" directory`)
	}
	rest := path[i+len("common"):]
	if len(rest) > 0 && isSep(rest[0]) {
		rest = rest[1:]
	}
	end := strings.IndexAny(rest, `\/`)
	if end < 0 {
		end = len(rest)
	}
	if end == 0 {
		return "", errors.New(`no folder name after "common"`)
	}
	return rest[:end], nil
}

// ParentDir returns everything before the last path separator.
func ParentDir(path string) (string, error) {
	i := strings.LastIndexAny(path, `\/`)
	if i <= 0 {
		return "", errors.New("path has no parent directory")
	}
	return path[:i], nil
}
