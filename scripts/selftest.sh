#!/usr/bin/env bash
# Self-test for the release scripts. Runs in a temp dir, needs no network.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
count=0

pass() { count=$((count + 1)); }
die() { echo "selftest: FAIL: $*" >&2; exit 1; }
# expect_ok NAME CMD...  /  expect_fail NAME CMD...  (output goes to $work/out)
expect_ok() { local n=$1; shift; "$@" >"$work/out" 2>&1 || die "$n (exit $?): $(cat "$work/out")"; pass; }
expect_fail() { local n=$1; shift; if "$@" >"$work/out" 2>&1; then die "$n: expected failure"; fi; pass; }
no_secret() { if grep -q "s3cr3t-value" "$work/out" "$work/gho" "$work/footer" 2>/dev/null; then die "$1: a secret value was printed"; fi; pass; }

# (a) pin checker
pins="$work/pins"
mkdir -p "$pins/good" "$pins/tag" "$pins/short" "$pins/nocomment" "$pins/local" "$pins/empty"
sha=0123456789abcdef0123456789abcdef01234567
printf '    steps:\n      - uses: actions/checkout@%s # v7.0.1\n      # uses: some/thing@main\n' "$sha" > "$pins/good/a.yml"
printf '      - uses: actions/checkout@v4\n' > "$pins/tag/a.yml"
printf '      - uses: actions/checkout@0123abc # v4\n' > "$pins/short/a.yml"
printf '      - uses: actions/checkout@%s\n' "$sha" > "$pins/nocomment/a.yml"
printf '      - uses: ./.github/actions/setup\n' > "$pins/local/a.yml"
expect_ok "pins: good file" bash "$here/check-action-pins.sh" "$pins/good"
expect_ok "pins: local action" bash "$here/check-action-pins.sh" "$pins/local"
expect_fail "pins: tag ref" bash "$here/check-action-pins.sh" "$pins/tag"
expect_fail "pins: short sha" bash "$here/check-action-pins.sh" "$pins/short"
expect_fail "pins: no version comment" bash "$here/check-action-pins.sh" "$pins/nocomment"
expect_fail "pins: no workflow files" bash "$here/check-action-pins.sh" "$pins/empty"
expect_fail "pins: no such directory" bash "$here/check-action-pins.sh" "$pins/missing"

# (b) preflight, run with a clean environment plus only the named settings
MAC="MACOS_SIGN_P12=x MACOS_SIGN_PASSWORD=s3cr3t-value MACOS_NOTARY_ISSUER_ID=x MACOS_NOTARY_KEY_ID=x MACOS_NOTARY_KEY=x"
WIN="WINDOWS_SIGN_STORETYPE=x WINDOWS_SIGN_KEYSTORE=x WINDOWS_SIGN_ALIAS=x"
pre() { # pre TAG SETTINGS...  (writes $work/gho and $work/footer)
  local tag=$1; shift
  : > "$work/gho"; rm -f "$work/footer"
  env -i PATH="$PATH" GITHUB_REF_NAME="$tag" GITHUB_OUTPUT="$work/gho" "$@" \
    bash "$here/release-preflight.sh" "$work/footer"
}
expect_fail "preflight: bad tag" pre v1.2 TAP_PAT=s3cr3t-value
expect_fail "preflight: bad tag word" pre latest TAP_PAT=s3cr3t-value
expect_fail "preflight: full release without TAP_PAT" pre v1.2.3
expect_ok "preflight: prerelease without TAP_PAT" pre v1.2.3-rc.1
grep -q '^prerelease=true$' "$work/gho" || die "prerelease output"; pass
expect_ok "preflight: nothing signed" pre v1.2.3 TAP_PAT=s3cr3t-value
grep -q '^macos_signed=false$' "$work/gho" && grep -q '^windows_signed=false$' "$work/gho" || die "unsigned outputs"; pass
grep -q '^prerelease=false$' "$work/gho" || die "full release output"; pass
grep -q 'checksummed and attested' "$work/footer" || die "footer wording"; pass
if grep -q 'is signed' "$work/footer"; then die "footer says signed"; fi; pass
expect_ok "preflight: macOS all set" pre v1.2.3 TAP_PAT=s3cr3t-value $MAC
grep -q '^macos_signed=true$' "$work/gho" || die "macos_signed"; pass
no_secret "preflight: macOS all set"
# shellcheck disable=SC2086
expect_fail "preflight: macOS four of five" pre v1.2.3 TAP_PAT=s3cr3t-value MACOS_SIGN_P12=x MACOS_SIGN_PASSWORD=s3cr3t-value MACOS_NOTARY_ISSUER_ID=x MACOS_NOTARY_KEY_ID=x
grep -q 'MACOS_NOTARY_KEY' "$work/out" || die "missing name not reported"; pass
no_secret "preflight: macOS four of five"
expect_ok "preflight: Windows all set" pre v1.2.3 TAP_PAT=s3cr3t-value $WIN
grep -q '^windows_signed=true$' "$work/gho" || die "windows_signed"; pass
expect_fail "preflight: Windows two of three" pre v1.2.3 TAP_PAT=s3cr3t-value WINDOWS_SIGN_STORETYPE=x WINDOWS_SIGN_KEYSTORE=x
grep -q 'WINDOWS_SIGN_ALIAS' "$work/out" || die "missing name not reported"; pass
expect_ok "preflight: empty strings count as unset" pre v1.2.3 TAP_PAT=s3cr3t-value MACOS_SIGN_P12= WINDOWS_SIGN_STORETYPE=
grep -q '^macos_signed=false$' "$work/gho" || die "empty means off"; pass
no_secret "preflight: all"

# (c) sign-windows with a stub java that records its arguments
stub="$work/stub"
mkdir -p "$stub"
printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$@" > "%s/args"\n' "$work" > "$stub/java"
chmod +x "$stub/java"
sign() { env -i PATH="$stub:$PATH" "$@" bash "$here/sign-windows.sh" app.exe; }
S="JSIGN_JAR=jsign.jar WINDOWS_SIGN_STORETYPE=TRUSTEDSIGNING WINDOWS_SIGN_KEYSTORE=ks WINDOWS_SIGN_ALIAS=al"
# shellcheck disable=SC2086
expect_ok "sign-windows: runs" sign $S WINDOWS_SIGN_STOREPASS=s3cr3t-value WINDOWS_SIGN_TSAURL=http://tsa.example
for want in TRUSTEDSIGNING ks al env:WINDOWS_SIGN_STOREPASS app.exe RFC3161 http://tsa.example; do
  grep -qx -- "$want" "$work/args" || die "sign-windows: argument '$want' missing"
done
pass
if grep -q "s3cr3t-value" "$work/args"; then die "password on the command line"; fi; pass
# shellcheck disable=SC2086
expect_fail "sign-windows: missing alias" sign JSIGN_JAR=jsign.jar WINDOWS_SIGN_STORETYPE=x WINDOWS_SIGN_KEYSTORE=ks
grep -q 'WINDOWS_SIGN_ALIAS' "$work/out" || die "sign-windows: missing name not reported"; pass

echo "selftest: $count checks passed"
