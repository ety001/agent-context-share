#!/bin/sh
# acs-share.sh - share markdown content with an Agent Context Share service
# and print the resulting share URL.
#
# usage: acs-share.sh [-u BASE_URL] [--check] [--allow-secrets] [FILE|-]
#   FILE            markdown file to share; '-' or no file reads stdin
#   -u              service base URL; defaults to $ACS_URL, then
#                   https://acs.akawa.ink
#   --check         scan the content for high-confidence secret patterns and
#                   exit without posting anything (0 clean, 4 secrets found)
#   --allow-secrets skip the secret scan and post anyway; only use when the
#                   user has seen the matches and explicitly confirmed
#
# stdout (on success): exactly one line, the share URL.
# stderr: diagnostics, including the server message and retry_after when
#         rate limited.
# exit:   0 success
#         1 usage or network error
#         2 other HTTP error
#         3 rate limited (HTTP 429)
#         4 possible secret detected; nothing was posted
#
# Only dependency: curl.

# shellcheck shell=sh

set -u

DEFAULT_BASE_URL='https://acs.akawa.ink'

usage() {
	cat <<'EOF'
usage: acs-share.sh [-u BASE_URL] [--check] [--allow-secrets] [FILE|-]
  FILE   markdown file; '-' or no file reads stdin
  -u     service base URL (default: $ACS_URL, then https://acs.akawa.ink)
  --check          scan only: look for secrets, post nothing
  --allow-secrets  skip the secret scan and post anyway (only after the user
                   has reviewed the matches and confirmed)

Prints the share URL as the only line on stdout. Exit codes:
  0 success
  1 usage or network error
  2 other HTTP error
  3 rate limited (429)
  4 possible secret detected; nothing was posted
EOF
}

fail() {
	echo "acs-share.sh: $1" >&2
}

# Extract a top-level JSON string or number value without assuming extra
# tools. Works for the flat response bodies of this service: raw quotes can
# never appear inside JSON string values, so the key patterns below can only
# match real keys.
json_string_field() {
	sed -n "s/.*\"$1\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" "$2"
}

json_number_field() {
	sed -n "s/.*\"$1\"[[:space:]]*:[[:space:]]*\\([0-9][0-9]*\\).*/\\1/p" "$2"
}

# scan_secrets CONTENT_FILE
#
# Scan the file for high-confidence secret patterns (API tokens, private key
# blocks, credential assignments). For every hit, print the pattern name and
# line number to stderr — never the matched text itself, so the secret does
# not leak into logs. Placeholder-shaped values (token: <secret>, including
# backtick- or quote-wrapped forms) are skipped, so a fully sanitized
# document passes. Returns 4 when anything matched, 0 when clean. No network
# access happens here.
scan_secrets() {
	_scan_file=$1
	_scan_hit=0
	while IFS=':' read -r _scan_name _scan_regex; do
		[ -n "${_scan_regex:-}" ] || continue
		_scan_lines=$(grep -n -E -e "$_scan_regex" -- "$_scan_file" 2>/dev/null) || continue
		# Placeholder-shaped assignments (token: <secret>, also when wrapped
		# in quotes or backticks or followed by punctuation) are the expected
		# output of sanitizing, not secrets — drop them before reporting.
		# The single quotes are intentional: the trailing $ is an ERE
		# end-of-line anchor, not an expansion.
		# shellcheck disable=SC2016
		_scan_lines=$(printf '%s\n' "$_scan_lines" | grep -v -E -e '[=:][[:space:]]*[`"<]*<[A-Za-z0-9_ -]{1,40}>[`">]*[[:punct:][:space:]]*$') || continue
		[ -n "$_scan_lines" ] || continue
		_scan_hit=1
		printf '%s\n' "$_scan_lines" | while IFS=':' read -r _scan_line _scan_rest; do
			[ -n "${_scan_line:-}" ] || continue
			fail "possible secret detected: $_scan_name at line $_scan_line"
		done
	done <<'PATTERNS'
private_key_block:-----BEGIN[[:space:]][A-Z ]*PRIVATE[[:space:]]KEY-----
aws_access_key_id:AKIA[0-9A-Z]{16}
github_token:gh[pousr]_[A-Za-z0-9]{20,}
slack_token:xox[baprs]-
stripe_live_key:sk_live_
google_api_key:AIza[0-9A-Za-z_-]{30,}
cloudflare_token:cfk_|cfat_|cfut_
jwt_token:eyJ[A-Za-z0-9_-]+\.eyJ
bearer_header:Bearer[[:space:]][A-Za-z0-9._-]{20,}
credential_assignment:(password|passwd|secret|token)[[:space:]]*[=:][[:space:]]*[^[:space:]]{8,}
PATTERNS
	if [ "$_scan_hit" -eq 0 ]; then
		return 0
	fi
	return 4
}

BASE_URL="${ACS_URL:-$DEFAULT_BASE_URL}"
INPUT=""
CHECK_ONLY=0
ALLOW_SECRETS=0

while [ $# -gt 0 ]; do
	case "$1" in
	-u)
		if [ $# -lt 2 ]; then
			fail "option -u requires an argument"
			usage >&2
			exit 1
		fi
		BASE_URL="$2"
		shift 2
		;;
	--check)
		CHECK_ONLY=1
		shift
		;;
	--allow-secrets)
		ALLOW_SECRETS=1
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	-)
		if [ -n "$INPUT" ]; then
			fail "unexpected extra argument: $1"
			exit 1
		fi
		INPUT="-"
		shift
		;;
	-*)
		fail "unknown option: $1"
		usage >&2
		exit 1
		;;
	*)
		if [ -n "$INPUT" ]; then
			fail "unexpected extra argument: $1"
			exit 1
		fi
		INPUT="$1"
		shift
		;;
	esac
done

BASE_URL="${BASE_URL%/}"

CONTENT_FILE=$(mktemp) || exit 1
RESPONSE_FILE=$(mktemp) || {
	rm -f "$CONTENT_FILE"
	exit 1
}
trap 'rm -f "$CONTENT_FILE" "$RESPONSE_FILE"' EXIT HUP INT TERM

if [ -z "$INPUT" ] || [ "$INPUT" = "-" ]; then
	cat >"$CONTENT_FILE"
elif [ -f "$INPUT" ]; then
	if ! cat "$INPUT" >"$CONTENT_FILE"; then
		fail "cannot read file: $INPUT"
		exit 1
	fi
else
	fail "no such file: $INPUT"
	usage >&2
	exit 1
fi

if [ ! -s "$CONTENT_FILE" ]; then
	fail "nothing to share: input is empty"
	exit 1
fi

# Pre-publish secret scan. --check scans and posts nothing; a plain publish
# refuses on matches; --allow-secrets (publish mode only) skips the scan, to
# be used only after the user has reviewed and confirmed the matches.
if [ "$CHECK_ONLY" -eq 0 ] && [ "$ALLOW_SECRETS" -eq 1 ]; then
	:
else
	if scan_secrets "$CONTENT_FILE"; then
		if [ "$CHECK_ONLY" -eq 1 ]; then
			echo "acs-share.sh: check passed: no secrets detected" >&2
		fi
	else
		if [ "$CHECK_ONLY" -eq 0 ]; then
			fail "refusing to post: replace the secrets above with placeholders first (see SKILL.md), or re-run with --allow-secrets only after the user has reviewed and confirmed the matches"
		fi
		exit 4
	fi
fi

if [ "$CHECK_ONLY" -eq 1 ]; then
	exit 0
fi

status=$(
	curl -s -o "$RESPONSE_FILE" -w '%{http_code}' \
		--connect-timeout 10 --max-time 60 \
		-X POST \
		-H 'Content-Type: text/markdown' \
		--data-binary @"$CONTENT_FILE" \
		"$BASE_URL/api/shares"
)
curl_rc=$?

if [ "$curl_rc" -ne 0 ] || [ "$status" = "000" ]; then
	fail "network error: could not reach $BASE_URL (curl exit $curl_rc)"
	exit 1
fi

case "$status" in
201)
	SHARE_URL=$(json_string_field url "$RESPONSE_FILE")
	if [ -z "$SHARE_URL" ]; then
		fail "unexpected server response: missing url field"
		exit 2
	fi
	printf '%s\n' "$SHARE_URL"
	exit 0
	;;
429)
	SERVER_MESSAGE=$(json_string_field message "$RESPONSE_FILE")
	RETRY_AFTER=$(json_number_field retry_after "$RESPONSE_FILE")
	fail "rate limited (429): ${SERVER_MESSAGE:-try again later}${RETRY_AFTER:+ (retry_after: ${RETRY_AFTER}s)}"
	exit 3
	;;
*)
	SERVER_MESSAGE=$(json_string_field message "$RESPONSE_FILE")
	fail "request failed with HTTP $status${SERVER_MESSAGE:+: $SERVER_MESSAGE}"
	exit 2
	;;
esac
