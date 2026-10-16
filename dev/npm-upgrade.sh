#!/bin/sh
# Bumps every npm dependency to its latest release, majors included, updating
# package.json and package-lock.json. Runs in the web container from
# `make upgrade` (piped in, since only web/ is mounted there).
#
# Packages are bumped one at a time and each bump must leave a valid tree
# (`npm ls`), so a peer-dependency conflict (e.g. a TypeScript major that
# svelte-check does not accept yet) reverts and skips only that package.
set -eu
npm_q() { npm --no-audit --no-fund --loglevel=error "$@" >/dev/null 2>&1; }
field() { node -p "require('./package.json').$1"; }

backup=$(mktemp -d)
skipped=''
for kind in dependencies devDependencies; do
	flag=''
	[ "$kind" = dependencies ] || flag='--save-dev'
	for pkg in $(node -p "Object.keys(require('./package.json').$kind ?? {}).join(' ')"); do
		cp package.json package-lock.json "$backup/"
		before=$(field "$kind['$pkg']")
		if npm_q install $flag "$pkg@latest" && npm_q ls --all; then
			after=$(field "$kind['$pkg']")
			[ "$before" = "$after" ] && echo "current  $pkg $after" || echo "bumped   $pkg $before -> $after"
		else
			cp "$backup/package.json" "$backup/package-lock.json" .
			npm_q install
			echo "skipped  $pkg (latest conflicts with the dependency tree)"
			skipped="$skipped $pkg"
		fi
	done
done
rm -r "$backup"
[ -z "$skipped" ] || echo "Not upgraded:$skipped"
