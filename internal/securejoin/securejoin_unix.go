//go:build unix

package securejoin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

var ErrUnsafeRoot = errors.New(`root path must not contain a ".." component`)

func SecureJoin(root, unsafePath string) (string, error) {
	return secureJoin(root, unsafePath, osFS{})
}

func secureJoin(root, unsafePath string, fs filesystem) (string, error) {
	if slices.Contains(strings.Split(root, "/"), "..") {
		return "", fmt.Errorf("unsafe root %q: %w", root, ErrUnsafeRoot)
	}

	currentPath, remainingPath := "", unsafePath
	linksWalked := 0
	for remainingPath != "" {
		// split off the first component on '/'
		var part string
		if i := strings.IndexByte(remainingPath, '/'); i == -1 {
			part, remainingPath = remainingPath, ""
		} else {
			part, remainingPath = remainingPath[:i], remainingPath[i+1:]
		}

		// like chroot, '..', '.' and empty components are clamped at the root rather than allowed to escape upwards
		nextPath := filepath.Join("/", currentPath, part)
		if nextPath == "/" {
			currentPath = ""
			continue
		}

		fullPath := root + "/" + nextPath
		fi, err := fs.Lstat(fullPath)
		if err != nil && !isNotExist(err) {
			return "", err
		}
		if isNotExist(err) || fi.Mode()&os.ModeSymlink == 0 {
			currentPath = nextPath
			continue
		}

		linksWalked++
		if linksWalked > maxSymlinkLimit {
			return "", &os.PathError{Op: "SecureJoin", Path: root + "/" + unsafePath, Err: syscall.ELOOP}
		}
		dest, err := fs.Readlink(fullPath)
		if err != nil {
			return "", err
		}
		remainingPath = dest + "/" + remainingPath
		if filepath.IsAbs(dest) {
			currentPath = ""
		}
	}
	return filepath.Join(root, filepath.Join("/", currentPath)), nil
}

func isNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, syscall.ENOENT) ||
		errors.Is(err, syscall.ENOTDIR)
}

type filesystem interface {
	Lstat(name string) (os.FileInfo, error)
	Readlink(name string) (string, error)
}

type osFS struct{}

func (osFS) Lstat(name string) (os.FileInfo, error) { return os.Lstat(name) }
func (osFS) Readlink(name string) (string, error)   { return os.Readlink(name) }

const maxSymlinkLimit = 255
