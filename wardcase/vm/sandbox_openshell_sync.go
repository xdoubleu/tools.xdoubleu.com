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

// stageChunk is what one exec carries: the gateway refuses messages over 1 MiB.
const stageChunk = 512 << 10

// tarFilePerm is the mode of what is written into an archive and out of it.
const tarFilePerm = 0o600

const dirPerm = 0o700

const permMask = 0o777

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
	head, err := hostGit(ctx, spec.CloneDir, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	bundle, err := hostGit(ctx, spec.CloneDir,
		"bundle", "create", "-", "HEAD", "--not", "--remotes")
	if err != nil {
		bundle = nil // nothing ahead of the remotes
	}
	patch, err := hostGit(ctx, spec.CloneDir, "diff", "--binary", "HEAD")
	if err != nil {
		return nil, err
	}
	names, err := hostGit(ctx, spec.CloneDir,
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

// stageScript runs in the sandbox with the stage archive in /tmp/stage.tar: it
// clones the remote with the gateway's placeholder token, then applies the
// archive.
const stageScript = `set -eu
mkdir -p "$HOME" /tmp/stage && tar -x -C /tmp/stage -f /tmp/stage.tar
rm -f /tmp/stage.tar
git config --global --add safe.directory /work
cd /work
git init -q .
git remote add origin "$WARDCASE_REMOTE"
git fetch -q origin "$WARDCASE_BASE"
git fetch -q origin "$WARDCASE_BRANCH" || true
head=$(cat /tmp/stage/head)
st=/tmp/stage
if [ -s $st/unpushed.bundle ]; then git fetch -q $st/unpushed.bundle HEAD; fi
git checkout -q -f -B "$WARDCASE_BRANCH" "$head"
if [ -s $st/work.patch ]; then git apply --whitespace=nowarn $st/work.patch; fi
if [ -s $st/untracked.tar ]; then tar -x -C /work -f $st/untracked.tar; fi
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
git ls-files -o --exclude-standard -z |
  tar -c --null -T - -f $out/untracked.tar 2>/dev/null || true
cp -R /outcome $out/outcome
cp -R /session $out/session
tar -c -C $out .
`

// The repo a sandbox without host mounts clones, named in the job's environment.
const (
	EnvRepoURL = "WARDCASE_REMOTE"
	EnvBranch  = "WARDCASE_BRANCH"
	EnvBase    = "WARDCASE_BASE"
)

var errNoRepo = errors.New("the OpenShell sandbox needs RepoURL and Branch")

func hostGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	//nolint:gosec // git with the job's own arguments
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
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
	if err = applyCommits(ctx, spec.CloneDir, tmp); err != nil {
		return err
	}
	if err = applyEdits(ctx, spec.CloneDir, tmp); err != nil {
		return err
	}
	for _, d := range [][2]string{
		{"outcome", spec.OutcomeDir}, {"session", spec.SessionDir},
	} {
		if err = copyTree(filepath.Join(tmp, d[0]), d[1]); err != nil {
			return err
		}
	}
	return nil
}

// applyCommits moves the host clone to the sandbox's head: the bundle brings the
// new commits, and the hard reset drops edits the sandbox has since replaced.
func applyCommits(ctx context.Context, clone, tmp string) error {
	head, err := os.ReadFile(filepath.Join(tmp, "head"))
	if err != nil {
		return fmt.Errorf("the sandbox sync has no head: %w", err)
	}
	if bundle := filepath.Join(tmp, "new.bundle"); fileExists(bundle) {
		if _, err = hostGit(ctx, clone, "fetch", "-q", bundle, "HEAD"); err != nil {
			return err
		}
		_, err = hostGit(ctx, clone, "reset", "-q", "--hard",
			strings.TrimSpace(string(head)))
		return err
	}
	_, err = hostGit(ctx, clone, "reset", "-q", "--hard")
	return err
}

// applyEdits puts the sandbox's uncommitted tracked edits and untracked files
// into the host clone.
func applyEdits(ctx context.Context, clone, tmp string) error {
	patch := filepath.Join(tmp, "work.patch")
	if st, err := os.Stat(patch); err == nil && st.Size() > 0 {
		if _, err = hostGit(ctx, clone, "apply", "--whitespace=nowarn", patch); err != nil {
			return err
		}
	}
	untracked := filepath.Join(tmp, "untracked.tar")
	if !fileExists(untracked) {
		return nil
	}
	f, err := os.Open(untracked)
	if err != nil {
		return err
	}
	defer f.Close()
	return untar(f, clone)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func addEntry(tw *tar.Writer, name string, data []byte) error {
	hdr := &tar.Header{ //nolint:exhaustruct // a plain file
		Typeflag: tar.TypeReg, Name: name, Mode: tarFilePerm, Size: int64(len(data)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func addDir(tw *tar.Writer, dir, prefix string) error {
	//nolint:gosec // the job's own directories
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
			err = os.MkdirAll(target, dirPerm)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(target), dirPerm); err == nil {
				err = writeFrom(target, tr, os.FileMode(h.Mode&permMask)|tarFilePerm)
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
	//nolint:gosec // our own temp dir
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if err = os.MkdirAll(filepath.Dir(target), dirPerm); err != nil {
			return err
		}
		f, openErr := os.Open(p)
		if openErr != nil {
			return openErr
		}
		defer f.Close()
		return writeFrom(target, f, tarFilePerm)
	})
}

// maxMount bounds a read-only directory (a skills marketplace) copied into the
// sandbox, which has no host mounts.
const maxMount = 64 << 20

// tarMount archives a read-only host directory with its file modes, without .git.
func tarMount(dir string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	//nolint:gosec // a directory the runner fetched itself
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		rel, _ := filepath.Rel(dir, p)
		hdr := &tar.Header{ //nolint:exhaustruct // a plain file
			Typeflag: tar.TypeReg, Name: filepath.ToSlash(rel),
			Mode: int64(info.Mode().Perm()), Size: int64(len(data)),
		}
		if writeErr := tw.WriteHeader(hdr); writeErr != nil {
			return writeErr
		}
		_, writeErr := tw.Write(data)
		return writeErr
	})
	if err != nil {
		return nil, err
	}
	if err = tw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > maxMount {
		return nil, fmt.Errorf("%s is %d bytes: more than the %d the sandbox takes",
			dir, buf.Len(), maxMount)
	}
	return buf.Bytes(), nil
}
