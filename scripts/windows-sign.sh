#!/usr/bin/env bash
# Copyright 2026 Colin Meeks
# SPDX-License-Identifier: Apache-2.0
#
# Signs Windows programs (Authenticode) with a code signing service, so
# Windows names their publisher. It runs on Linux and macOS: Jsign
# (https://ebourg.github.io/jsign/), pinned below, does the signing and
# needs Java.
#
#   scripts/windows-sign.sh FILE.exe...
#
# The certificate, as Jsign's options of the same names take it (see
# docs/development.md):
#   WINDOWS_SIGN_STORETYPE  the service: TRUSTEDSIGNING, ESIGNER, PKCS12…
#   WINDOWS_SIGN_STOREPASS  its credentials
#   WINDOWS_SIGN_KEYSTORE   its address, or the certificate's file
#   WINDOWS_SIGN_ALIAS      which certificate, if there are several
#   WINDOWS_SIGN_KEYPASS    the key's own password, if it has one
#   WINDOWS_SIGN_TSAURL     the timestamp server (default DigiCert's)
# JSIGN_JAR uses a copy of Jsign you have, instead of fetching it.
set -euo pipefail

jsign_version=7.7
jsign_sha256=61045bff112a523422fc0a8aa90b45c3606666608ad07b180809adc25dea4db1

[ $# -gt 0 ] || { echo "usage: windows-sign.sh FILE.exe..." >&2; exit 2; }
: "${WINDOWS_SIGN_STORETYPE:?says which signing service to use}"
: "${WINDOWS_SIGN_STOREPASS:?has the credentials for the signing service}"
export WINDOWS_SIGN_STOREPASS WINDOWS_SIGN_KEYPASS="${WINDOWS_SIGN_KEYPASS:-}"

jar=${JSIGN_JAR:-}
if [ -z "$jar" ]; then
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	jar="$work/jsign.jar"
	curl -fsSL --retry 3 -o "$jar" "https://github.com/ebourg/jsign/releases/download/$jsign_version/jsign-$jsign_version.jar"
	if command -v sha256sum >/dev/null 2>&1; then sum=$(sha256sum "$jar"); else sum=$(shasum -a 256 "$jar"); fi
	[ "${sum%% *}" = "$jsign_sha256" ] || { echo "windows-sign.sh: jsign.jar isn't the file expected" >&2; exit 1; }
fi

# The passwords go by the environment, not the command line, where any
# program could see them. A timestamp keeps the signature good after the
# certificate expires.
args=(--storetype "$WINDOWS_SIGN_STORETYPE" --storepass env:WINDOWS_SIGN_STOREPASS
	--name "Kooper Console" --url https://github.com/colboycolinmeeks/kooperconsole
	--alg SHA-256 --tsmode RFC3161 --tsaurl "${WINDOWS_SIGN_TSAURL:-http://timestamp.digicert.com}" --tsretries 5)
[ -z "${WINDOWS_SIGN_KEYSTORE:-}" ] || args+=(--keystore "$WINDOWS_SIGN_KEYSTORE")
[ -z "${WINDOWS_SIGN_ALIAS:-}" ] || args+=(--alias "$WINDOWS_SIGN_ALIAS")
[ -z "$WINDOWS_SIGN_KEYPASS" ] || args+=(--keypass env:WINDOWS_SIGN_KEYPASS)

java -jar "$jar" "${args[@]}" "$@"
