#!/usr/bin/env python3
"""
Resolve the set of server Go package directories changed vs origin/main, for
scoping a diff-only `gremlins unleash` mutation-testing run (see
the root `Makefile`'s `test/mutation/diff` target). Reuses
`diff_lines.py`'s `get_changed_lines`.

Usage:
    python3 scripts/mutation/diff_packages_go.py

Run with cwd set to the repo root. Prints one changed package directory per line
(e.g. "./apps/recipes/internal/services"), suitable for
`gremlins unleash $(python3 scripts/mutation/diff_packages_go.py)`. Prints nothing
(and exits 0) when no Go package changed vs origin/main.

A directory nested under another printed one is dropped: gremlins walks the
whole subtree of the path it's given, so it would mutate those files twice.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from diff_lines import get_changed_lines, is_go_source, run_git  # noqa: E402


def main():
    project_dir = os.getcwd()

    repo_root_out = run_git(['rev-parse', '--show-toplevel'], project_dir)
    if not repo_root_out:
        print('Not a git repository.', file=sys.stderr)
        sys.exit(1)
    repo_root = repo_root_out.strip()

    project_rel = os.path.relpath(project_dir, repo_root)
    changed_lines = get_changed_lines(repo_root, project_rel, is_go_source)

    dirs = set()
    for path in changed_lines:
        # The root also holds other modules; only the server's code counts.
        if not path.startswith(('apps/', 'common/api/')):
            continue
        d = os.path.dirname(path)
        dirs.add('./' + d if d else '.')

    roots = [
        d for d in dirs
        if not any(d != p and d.startswith(p.rstrip('/') + '/') for p in dirs)
    ]
    for d in sorted(roots):
        print(d)


if __name__ == '__main__':
    main()
