#!/usr/bin/env bash
# Merges reManager's main (the upstream remote, rmitchellscott/reManager) into this branch, so its backend changes reach veManager.
# Paths veManager deleted (removed-from-remanager.txt) stay deleted: reManager's changes to them, and files it adds under them, are
# dropped. Other conflicts are left for you to resolve; then run the tests (docs/port/README.md, Running everything) and commit.
#   scripts/remarkable/merge-remanager.sh
set -euo pipefail
cd "$(dirname "$0")/../.."

git remote get-url upstream >/dev/null 2>&1 || git remote add upstream https://github.com/rmitchellscott/reManager.git
git fetch -q upstream
if git merge --no-commit --no-ff upstream/main; then :; fi
grep -v '^#' scripts/remarkable/removed-from-remanager.txt | while read -r path; do
	[ -n "$path" ] && git rm -rq --ignore-unmatch -- "$path" 2>/dev/null || true
done
if git diff --name-only --diff-filter=U | grep -q .; then
	echo "merge-remanager: resolve these conflicts, run the tests, then commit:" >&2
	git diff --name-only --diff-filter=U >&2
	exit 1
fi
echo "merged reManager's main; run the tests, then: git commit"
