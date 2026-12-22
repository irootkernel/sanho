package testsupport

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// GoldenTemplate lazily builds a reusable seed directory once in a
// package-lifetime os.MkdirTemp directory (never inside a single test's
// t.TempDir()) and copies its contents—regular files, symlinks, and mode
// bits—into each test's destination directory. Call Cleanup from TestMain.
type GoldenTemplate struct {
	build func(dir string) error

	once    sync.Once
	mu      sync.Mutex
	root    string
	initErr error
}

// NewGoldenTemplate returns a GoldenTemplate that invokes build once on the
// first CopyTo call.
func NewGoldenTemplate(build func(dir string) error) *GoldenTemplate {
	return &GoldenTemplate{build: build}
}

// CopyTo ensures the seed directory has been initialized and recursively
// copies its files, symlinks, and permission bits into dst.
func (g *GoldenTemplate) CopyTo(t testing.TB, dst string) {
	t.Helper()

	g.once.Do(func() {
		g.initErr = fmt.Errorf("golden template build did not complete")
		if g.build == nil {
			g.initErr = fmt.Errorf("golden template build callback is nil")
			return
		}
		root, err := os.MkdirTemp("", "sanho-golden-*")
		if err != nil {
			g.initErr = fmt.Errorf("create golden template root: %w", err)
			return
		}
		completed := false
		defer func() {
			if !completed {
				_ = os.RemoveAll(root)
			}
		}()
		if err := g.build(root); err != nil {
			g.initErr = fmt.Errorf("build golden template: %w", err)
			return
		}
		g.mu.Lock()
		g.root = root
		g.mu.Unlock()
		g.initErr = nil
		completed = true
	})

	if g.initErr != nil {
		t.Fatalf("testsupport: %v", g.initErr)
	}
	g.mu.Lock()
	root := g.root
	g.mu.Unlock()
	if root == "" {
		t.Fatalf("testsupport: golden template has already been cleaned up")
	}
	if err := copyTree(root, dst); err != nil {
		t.Fatalf("testsupport: copy golden template to %s: %v", dst, err)
	}
}

// Cleanup removes the package-lifetime seed directory if one was created. It
// is safe to call from TestMain even if CopyTo was never invoked.
func (g *GoldenTemplate) Cleanup() error {
	g.mu.Lock()
	root := g.root
	g.root = ""
	g.mu.Unlock()
	if root == "" {
		return nil
	}
	return os.RemoveAll(root)
}

func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("source %s is not a directory", src)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	return copyDirContents(src, dst)
}

func copyDirContents(srcDir, dstDir string) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(srcDir, entry.Name())
		dstPath := filepath.Join(dstDir, entry.Name())
		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
		case mode.IsDir():
			perm := mode.Perm()
			if err := os.Mkdir(dstPath, perm|0o700); err != nil {
				return err
			}
			if err := copyDirContents(srcPath, dstPath); err != nil {
				return err
			}
			if err := os.Chmod(dstPath, perm); err != nil {
				return err
			}
		case mode.IsRegular():
			if err := copyFileWithMode(srcPath, dstPath, mode.Perm()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported file type at %s: %v", srcPath, mode)
		}
	}
	return nil
}

func copyFileWithMode(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, perm)
}
