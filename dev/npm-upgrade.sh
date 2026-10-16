#!/bin/sh
# Piped in by `make upgrade` (only web/ is mounted). Bumps one package at a
# time; one that breaks `npm ls` (peer conflict) is reverted and skipped.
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
