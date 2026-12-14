package vm

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// maxStage bounds what is sent into a sandbox as exec stdin, which is a single
// gRPC message; a clone is never sent, only the commits and edits a job's clone
// has that GitHub does not.
const maxStage = 3 << 20

// Entries of the stage and sync archives.
const (
	entryBundle    = "unpushed.bundle"
	entryPatch     = "work.patch"
	entryUntracked = "untracked.tar"
	entryHead      = "head"
)

// stageIn builds the archive that brings the sandbox's own clone to the state of
// the host clone: the unpushed commits as a bundle, tracked edits as a patch, the
// untracked files, and the task's session directory.
func stageIn(ctx context.Context, spec SandboxSpec) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	head, err := hostGit(ctx, spec.CloneDir, nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	bundle, err := hostGit(ctx, spec.CloneDir, nil,
		"bundle", "create", "-", "HEAD", "--not", "--remotes")
	if err != nil {
		bundle = nil // nothing ahead of the remotes
	}
	patch, err := hostGit(ctx, spec.CloneDir, nil, "diff", "--binary", "HEAD")
	if err != nil {
		return nil, err
	}
	names, err := hostGit(ctx, spec.CloneDir, nil,
		"ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	untracked, err := tarFiles(spec.CloneDir, strings.Split(string(names), "\x00"))
	if err != nil {
		return nil, err
	}
	for _, e := range []struct {
		name string
		data []byte
	}{
		{entryHead, bytes.TrimSpace(head)}, {entryBundle, bundle},
		{entryPatch, patch}, {entryUntracked, untracked},
	} {
		if err = addEntry(tw, e.name, e.data); err != nil {
			return nil, err
		}
	}
	if err = addDir(tw, spec.SessionDir, "session"); err != nil {
		return nil, err
	}
	if err = tw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > maxStage {
		return nil, fmt.Errorf("the job's local state is %d bytes, over the %d the "+
			"sandbox accepts: push the branch first", buf.Len(), maxStage)
	}
	return buf.Bytes(), nil
}

// stageScript runs in the sandbox with the stage archive on stdin: it clones the
// remote with the gateway's placeholder token, then applies the archive.
const stageScript = `set -eu
mkdir -p /tmp/stage && tar -x -C /tmp/stage
git config --global credential.helper '!f() { echo username=x-access-token; echo "password=$GITHUB_TOKEN"; }; f'
git config --global --add safe.directory /work
cd /work
git init -q .
git remote add origin "$WARDCASE_REMOTE"
git fetch -q origin "$WARDCASE_BASE"
git fetch -q origin "$WARDCASE_BRANCH" || true
head=$(cat /tmp/stage/head)
if [ -s /tmp/stage/unpushed.bundle ]; then git fetch -q /tmp/stage/unpushed.bundle HEAD; fi
git checkout -q -f -B "$WARDCASE_BRANCH" "$head"
if [ -s /tmp/stage/work.patch ]; then git apply --whitespace=nowarn /tmp/stage/work.patch; fi
if [ -s /tmp/stage/untracked.tar ]; then tar -x -C /work -f /tmp/stage/untracked.tar; fi
if [ -d /tmp/stage/session ]; then cp -R /tmp/stage/session/. /session/; fi
rm -rf /tmp/stage
`

// syncScript runs in the sandbox after each command and writes, as a tar stream,
// what the host clone must take over: the commits since the staged head, the
// edits not committed, the untracked files, the outcome and the session.
const syncScript = `set -eu
out=/tmp/sync; rm -rf $out; mkdir -p $out
cd /work
git rev-parse HEAD > $out/head
if [ "$(git rev-parse HEAD)" != "$WARDCASE_STAGED" ]; then
  git bundle create $out/new.bundle "$WARDCASE_STAGED"..HEAD >/dev/null 2>&1
fi
git diff --binary HEAD > $out/work.patch
git ls-files -o --exclude-standard -z | tar -c --null -T - -f $out/untracked.tar 2>/dev/null || true
cp -R /outcome $out/outcome
cp -R /session $out/session
tar -c -C $out .
`

var errNoRepo = errors.New("the OpenShell sandbox needs RepoURL and Branch")

func hostGit(
	ctx context.Context, dir string, stdin io.Reader, args ...string,
) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = stdin
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err,
			strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

// syncOut takes over what syncScript wrote: the commits and edits go into the host
// clone, the outcome and session into their host directories.
func syncOut(ctx context.Context, spec SandboxSpec, archive []byte) error {
	tmp, err := os.MkdirTemp("", "wardcase-sync-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = untar(bytes.NewReader(archive), tmp); err != nil {
		return err
	}
	head, err := os.ReadFile(filepath.Join(tmp, "head"))
	if err != nil {
		return fmt.Errorf("the sandbox sync has no head: %w", err)
	}
	if bundle := filepath.Join(tmp, "new.bundle"); fileExists(bundle) {
		if _, err = hostGit(ctx, spec.CloneDir, nil, "fetch", "-q", bundle, "HEAD"); err != nil {
			return err
		}
		if _, err = hostGit(ctx, spec.CloneDir, nil, "reset", "-q", "--hard",
			strings.TrimSpace(string(head))); err != nil {
			return err
		}
	} else if _, err = hostGit(ctx, spec.CloneDir, nil, "reset", "-q", "--hard"); err != nil {
		return err
	}
	if st, statErr := os.Stat(filepath.Join(tmp, "work.patch")); statErr == nil && st.Size() > 0 {
		if _, err = hostGit(ctx, spec.CloneDir, nil, "apply", "--whitespace=nowarn",
			filepath.Join(tmp, "work.patch")); err != nil {
			return err
		}
	}
	if fileExists(filepath.Join(tmp, "untracked.tar")) {
		f, openErr := os.Open(filepath.Join(tmp, "untracked.tar"))
		if openErr != nil {
			return openErr
		}
		defer f.Close()
		if err = untar(f, spec.CloneDir); err != nil {
			return err
		}
	}
	for _, d := range [][2]string{{"outcome", spec.OutcomeDir}, {"session", spec.SessionDir}} {
		if err = copyTree(filepath.Join(tmp, d[0]), d[1]); err != nil {
			return err
		}
	}
	return nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func addEntry(tw *tar.Writer, name string, data []byte) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data))}); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func addDir(tw *tar.Writer, dir, prefix string) error {
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		return addEntry(tw, path.Join(prefix, filepath.ToSlash(rel)), data)
	})
}

func tarFiles(root string, names []string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, n := range names {
		if n == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, n))
		if err != nil {
			continue // a file removed since the listing
		}
		if err = addEntry(tw, n, data); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), tw.Close()
}

func untar(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.Clean("/"+h.Name))
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o700)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(target), 0o700); err == nil {
				err = writeFrom(target, tr, os.FileMode(h.Mode)&0o777|0o600)
			}
		}
		if err != nil {
			return err
		}
	}
}

func writeFrom(target string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}

func copyTree(src, dst string) error {
	if !fileExists(src) {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if err = os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		f, openErr := os.Open(p)
		if openErr != nil {
			return openErr
		}
		defer f.Close()
		return writeFrom(target, f, 0o600)
	})
}
