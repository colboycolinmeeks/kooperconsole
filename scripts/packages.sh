#!/usr/bin/env bash
# Copyright 2026 Colin Meeks
# SPDX-License-Identifier: Apache-2.0
#
# Writes the Homebrew cask (Casks/kooper-console.rb) and the winget manifest
# (packaging/winget/) for a published release, with the checksums from its
# SHA256SUMS.
#
#   scripts/packages.sh VERSION [SHA256SUMS]
#
# Without a SHA256SUMS file, it's fetched from the release on GitHub.
# NOTARISED=1 leaves out the cask's note on opening an app that isn't
# notarised by Apple.
set -euo pipefail

version=${1:?usage: packages.sh VERSION [SHA256SUMS]}
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "packages.sh: $version isn't a version" >&2; exit 2; }
repo=https://github.com/colboycolinmeeks/kooperconsole
root=$(cd "$(dirname "$0")/.." && pwd)
if [ -n "${2:-}" ]; then
	sums=$(cat "$2")
else
	sums=$(curl -fsSL "$repo/releases/download/v$version/SHA256SUMS")
fi

sum() {
	local s
	s=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' <<<"$sums")
	[[ $s =~ ^[0-9a-f]{64}$ ]] || { echo "packages.sh: no checksum for $1" >&2; return 1; }
	echo "$s"
}
mac=$(sum "kc-$version-macos-app.zip")
x64=$(sum "kc-$version-windows-amd64.zip" | tr a-f A-F)
arm64=$(sum "kc-$version-windows-arm64.zip" | tr a-f A-F)

mkdir -p "$root/Casks" "$root/packaging/winget"
{
	cat <<EOF
# Written by scripts/packages.sh for each release: don't edit by hand.
cask "kooper-console" do
  version "$version"
  sha256 "$mac"

  url "$repo/releases/download/v#{version}/kc-#{version}-macos-app.zip"
  name "Kooper Console"
  desc "Terminal with tabs, split panes, searchable history and project scripts"
  homepage "$repo"

  depends_on macos: :monterey

  app "Kooper Console.app"
  binary "#{appdir}/Kooper Console.app/Contents/MacOS/kc"

  zap trash: [
    "~/.config/kc",
    "~/.local/state/kc",
    "~/Library/Caches/kc",
    "~/Library/Preferences/com.colboycolinmeeks.kooperconsole.plist",
  ]
EOF
	[ "${NOTARISED:-}" = 1 ] || cat <<'EOF'

  caveats <<~EOS
    Kooper Console isn't notarised by Apple yet, so macOS blocks it the first
    time. Open it once, then go to System Settings > Privacy & Security and
    click Open Anyway.
  EOS
EOF
	echo end
} > "$root/Casks/kooper-console.rb"

id=ColinMeeks.KooperConsole
schema=1.28.0
out="$root/packaging/winget"
header() { printf '# Written by scripts/packages.sh for each release: do not edit by hand.\n# yaml-language-server: $schema=https://aka.ms/winget-manifest.%s.%s.schema.json\n\nPackageIdentifier: %s\nPackageVersion: %s\n' "$1" "$schema" "$id" "$version"; }
{
	header version
	cat <<EOF
DefaultLocale: en-GB
ManifestType: version
ManifestVersion: $schema
EOF
} > "$out/$id.yaml"
{
	header defaultLocale
	cat <<EOF
PackageLocale: en-GB
Publisher: Colin Meeks
PublisherUrl: https://github.com/colboycolinmeeks
PublisherSupportUrl: $repo/issues
PackageName: Kooper Console
PackageUrl: $repo
License: Apache-2.0
LicenseUrl: $repo/blob/main/LICENSE
Copyright: Copyright 2026 Colin Meeks
ShortDescription: Terminal with tabs, split panes, searchable history and project scripts
Moniker: kooper-console
Tags:
- cli
- console
- shell
- terminal
- terminal-emulator
- tui
ReleaseNotesUrl: $repo/releases/tag/v$version
ManifestType: defaultLocale
ManifestVersion: $schema
EOF
} > "$out/$id.locale.en-GB.yaml"
{
	header installer
	cat <<EOF
Platform:
- Windows.Desktop
MinimumOSVersion: 10.0.17763.0
InstallerType: zip
NestedInstallerType: portable
Commands:
- kc
Installers:
EOF
	for a in "x64 amd64 $x64" "arm64 arm64 $arm64"; do
		read -r arch file hash <<<"$a"
		cat <<EOF
- Architecture: $arch
  InstallerUrl: $repo/releases/download/v$version/kc-$version-windows-$file.zip
  InstallerSha256: $hash
  NestedInstallerFiles:
  - RelativeFilePath: kc-$version-windows-$file\\kc.exe
    PortableCommandAlias: kc
EOF
	done
	cat <<EOF
ManifestType: installer
ManifestVersion: $schema
EOF
} > "$out/$id.installer.yaml"
echo "wrote Casks/kooper-console.rb and packaging/winget/ for $version"
