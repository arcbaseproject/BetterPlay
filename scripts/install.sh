#!/bin/sh
# Run as root after scripts/build.sh. "install.sh remove" uninstalls.
set -eu
cd "$(dirname "$0")/.."
if [ "${1:-}" = remove ]; then
	# Put original settings back first; stop if that fails so the journal is kept.
	if [ -x /usr/lib/betterplay/betterplay-helper ]; then
		echo '{"op":"restore"}' | /usr/lib/betterplay/betterplay-helper
	fi
	rm -rf /usr/lib/betterplay /var/lib/betterplay
	rm -f /usr/bin/betterplay /usr/bin/betterplay-run /usr/share/applications/betterplay.desktop \
		/usr/share/polkit-1/actions/org.betterplay.helper.policy
	exit
fi
install -Dm755 build/bin/betterplay /usr/bin/betterplay
install -Dm755 build/bin/betterplay-run /usr/bin/betterplay-run
install -Dm755 build/bin/betterplay-helper /usr/lib/betterplay/betterplay-helper
install -Dm644 packaging/betterplay.desktop /usr/share/applications/betterplay.desktop
install -Dm644 packaging/org.betterplay.helper.policy /usr/share/polkit-1/actions/org.betterplay.helper.policy
