//go:build unix

package securejoin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"olexsmir.xyz/x/is"
)

func TestSecureJoin(t *testing.T) {
	td := t.TempDir()
	tests := map[string]struct {
		root, unsafe, want string
		err                error
	}{
		"simple":                          {root: "/repos", unsafe: "myrepo.git", want: "/repos/myrepo.git"},
		"empty path":                      {root: "/repos", unsafe: "", want: "/repos"},
		"dot":                             {root: "/repos", unsafe: ".", want: "/repos"},
		"dotdot":                          {root: "/repos", unsafe: "..", want: "/repos"},
		"root slash":                      {root: "/repos", unsafe: "/", want: "/repos"},
		"nested":                          {root: "/repos", unsafe: "user/project.git", want: "/repos/user/project.git"},
		"parent traversal":                {root: "/repos", unsafe: "../etc/passwd", want: "/repos/etc/passwd"},
		"absolute path":                   {root: "/repos", unsafe: "/etc/passwd", want: "/repos/etc/passwd"},
		"deep parent traversal":           {root: "/repos", unsafe: "../../../../../../etc/passwd", want: "/repos/etc/passwd"},
		"traversal above root":            {root: "/repos", unsafe: "a/../..", want: "/repos"},
		"traversal above root then child": {root: "/repos", unsafe: "a/../../b", want: "/repos/b"},
		"double slash":                    {root: "/repos", unsafe: "a//b", want: "/repos/a/b"},
		"leading dot":                     {root: "/repos", unsafe: "./a", want: "/repos/a"},
		"inner dot and trailing slash":    {root: "/repos", unsafe: "a/./b/", want: "/repos/a/b"},
		"trailing slash":                  {root: "/repos", unsafe: "myrepo.git/", want: "/repos/myrepo.git"},
		"backslash is ordinary on unix":   {root: "/repos", unsafe: `a\b`, want: `/repos/a\b`},
		"root with trailing slash":        {root: "/repos/", unsafe: "myrepo.git", want: "/repos/myrepo.git"},
		"unsafe root only dotdot":         {root: "..", unsafe: "x", err: ErrUnsafeRoot},
		"unsafe root trailing dotdot":     {root: "/repos/..", unsafe: "x", err: ErrUnsafeRoot},
		"unsafe root middle dotdot":       {root: "a/../b", unsafe: "x", err: ErrUnsafeRoot},
		"dotfile is not dotdot":           {root: "/repos/..hidden", unsafe: "x", want: "/repos/..hidden/x"},
		"three dots is not dotdot":        {root: "repos/...", unsafe: "x", want: "repos/.../x"},
		"dot component is allowed":        {root: "/repos/.", unsafe: "x", want: "/repos/x"},
		"empty root":                      {root: "", unsafe: "x", want: "/x"},
		"filesystem root":                 {root: "/", unsafe: "../x", want: "/x"},
		"relative root":                   {root: ".", unsafe: "x", want: "x"},
		"nested relative root":            {root: "a/b", unsafe: "x", want: "a/b/x"},
		"existing root":                   {root: td + "/", unsafe: "x", want: filepath.Join(td, "x")},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := SecureJoin(tt.root, tt.unsafe)
			is.Err(t, err, tt.err)
			is.Equal(t, tt.want, got)
		})
	}
}

func TestSecureJoinSymlinks(t *testing.T) {
	root := t.TempDir()

	mustMkdir(t, filepath.Join(root, "real"))
	mustMkdir(t, filepath.Join(root, "sub"))
	mustMkdir(t, filepath.Join(root, "target"))
	mustWriteFile(t, filepath.Join(root, "file"))
	mustSymlink(t, "real", filepath.Join(root, "link"))
	mustSymlink(t, "../target", filepath.Join(root, "sub", "link"))
	mustSymlink(t, "../../../etc", filepath.Join(root, "esc"))
	mustSymlink(t, "/etc", filepath.Join(root, "abs"))
	mustSymlink(t, "doesnotexist", filepath.Join(root, "dangle"))
	mustSymlink(t, "file", filepath.Join(root, "filelink"))

	tests := map[string]struct{ unsafe, want string }{
		"relative symlink":                   {unsafe: "link/f", want: filepath.Join(root, "real", "f")},
		"escaping symlink is clamped":        {unsafe: "esc/passwd", want: filepath.Join(root, "etc", "passwd")},
		"absolute symlink is re-rooted":      {unsafe: "abs/passwd", want: filepath.Join(root, "etc", "passwd")},
		"dangling symlink is literal":        {unsafe: "dangle/x", want: filepath.Join(root, "doesnotexist", "x")},
		"symlink to file with child":         {unsafe: "filelink/child", want: filepath.Join(root, "file", "child")},
		"regular file with child is literal": {unsafe: "file/child", want: filepath.Join(root, "file", "child")},
		// ".." applies to the link target (root/target), unlike filepath.Clean which would give root/sub/x.
		"dotdot after symlink": {unsafe: "sub/link/../x", want: filepath.Join(root, "x")},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := SecureJoin(root, tt.unsafe)
			is.Err(t, err, nil)
			is.Equal(t, tt.want, got)
		})
	}

	t.Run("root symlink is not resolved", func(t *testing.T) {
		td := t.TempDir()
		realroot := filepath.Join(td, "realroot")
		linkroot := filepath.Join(td, "linkroot")
		mustMkdir(t, realroot)
		mustSymlink(t, "realroot", linkroot)

		got, err := SecureJoin(linkroot, "x")
		is.Err(t, err, nil)
		is.Equal(t, filepath.Join(linkroot, "x"), got)
	})
}

func TestSecureJoinSymlinkLimit(t *testing.T) {
	buildChain := func(t *testing.T, n int) string {
		t.Helper()
		td := t.TempDir()
		mustMkdir(t, filepath.Join(td, "final"))
		for i := range n {
			target := "final"
			if i < n-1 {
				target = fmt.Sprintf("l%d", i+1)
			}
			mustSymlink(t, target, filepath.Join(td, fmt.Sprintf("l%d", i)))
		}
		return td
	}

	tests := map[string]struct {
		links int
		err   error
	}{
		"255 links at the limit":    {links: 255},
		"256 links is one too many": {links: 256, err: syscall.ELOOP},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := buildChain(t, tt.links)
			got, err := SecureJoin(root, "l0/x")
			is.Err(t, err, tt.err)
			if tt.err != nil {
				is.Equal(t, "", got)
				return
			}
			is.Equal(t, filepath.Join(root, "final", "x"), got)
		})
	}
}

func TestSecureJoinErrors(t *testing.T) {
	t.Run("unsafe root names the offending path", func(t *testing.T) {
		got, err := SecureJoin("/repos/../etc", "x")
		is.Err(t, err, ErrUnsafeRoot)
		is.Equal(t, "", got)
		is.Equal(t, `unsafe root "/repos/../etc": root path must not contain a ".." component`, err.Error())
	})

	t.Run("symlink loop", func(t *testing.T) {
		root := t.TempDir()
		mustSymlink(t, "b", filepath.Join(root, "a"))
		mustSymlink(t, "a", filepath.Join(root, "b"))

		got, err := SecureJoin(root, "a/x")
		is.Err(t, err, syscall.ELOOP)
		is.Equal(t, "", got)

		var pathErr *os.PathError
		if !errors.As(err, &pathErr) {
			t.Fatalf("expected *os.PathError, got %T(%v)", err, err)
		}
		is.Equal(t, "SecureJoin", pathErr.Op)
	})

	t.Run("lstat error is propagated", func(t *testing.T) {
		got, err := secureJoin("/repos", "x", fakeFS{lstat: func(name string) (os.FileInfo, error) {
			return nil, &os.PathError{Op: "lstat", Path: name, Err: syscall.EACCES}
		}})
		is.Err(t, err, syscall.EACCES)
		is.Equal(t, "", got)
	})

	t.Run("readlink error is propagated", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "link")
		mustSymlink(t, "target", link)
		fi, err := os.Lstat(link)
		if err != nil {
			t.Fatalf("lstat %q: %v", link, err)
		}

		got, err := secureJoin("/repos", "link/x", fakeFS{
			lstat:    func(string) (os.FileInfo, error) { return fi, nil },
			readlink: func(string) (string, error) { return "", syscall.EIO },
		})
		is.Err(t, err, syscall.EIO)
		is.Equal(t, "", got)
	})
}

func FuzzSecureJoin(f *testing.F) {
	for _, seed := range []string{
		"",
		".",
		"..",
		"../../etc/passwd",
		"/etc/passwd",
		"a//b/../c",
		"//",
		"a/..",
		"..hidden",
		"x\x00y",
		strings.Repeat("../", 100),
		strings.Repeat("a/", 300) + "b",
		"sub/link/../x",
	} {
		f.Add(seed)
	}

	root := f.TempDir()
	f.Fuzz(func(t *testing.T, unsafePath string) {
		got, err := SecureJoin(root, unsafePath)
		if err != nil {
			return // NUL, ENAMETOOLONG and friends legitimately error
		}
		assertInsideRoot(t, root, got)
		// Symlink-free root: joining clamps ".." exactly like SecureJoin.
		is.Equal(t, filepath.Join(root, filepath.Join("/", unsafePath)), got)
	})
}

func assertInsideRoot(t *testing.T, root, got string) {
	t.Helper()
	rel, err := filepath.Rel(root, got)
	is.Err(t, err, nil)
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("escaped root: root=%q result=%q (rel=%q)", root, got, rel)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", path, err)
	}
}

func mustWriteFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("content"), 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}

func mustSymlink(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		t.Fatalf("symlink %q -> %q: %v", newname, oldname, err)
	}
}

type fakeFS struct {
	lstat    func(string) (os.FileInfo, error)
	readlink func(string) (string, error)
}

func (f fakeFS) Lstat(name string) (os.FileInfo, error) { return f.lstat(name) }
func (f fakeFS) Readlink(name string) (string, error)   { return f.readlink(name) }
