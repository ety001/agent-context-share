#!/bin/sh
# acs-share.sh - share markdown content with an Agent Context Share service
# and print the resulting share URL.
#
# usage: acs-share.sh [-u BASE_URL] [FILE|-]
#   FILE   markdown file to share; '-' or no file reads stdin
#   -u     service base URL; defaults to $ACS_URL, then https://acs.akawa.ink
#
# stdout (on success): exactly one line, the share URL.
# stderr: diagnostics, including the server message and retry_after when
#         rate limited.
# exit:   0 success
#         1 usage or network error
#         2 other HTTP error
#         3 rate limited (HTTP 429)
#
# Only dependency: curl.

# shellcheck shell=sh

set -u

DEFAULT_BASE_URL='https://acs.akawa.ink'

usage() {
	cat <<'EOF'
usage: acs-share.sh [-u BASE_URL] [FILE|-]
  FILE   markdown file; '-' or no file reads stdin
  -u     service base URL (default: $ACS_URL, then https://acs.akawa.ink)

Prints the share URL as the only line on stdout. Exit codes:
  0 success
  1 usage or network error
  2 other HTTP error
  3 rate limited (429)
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

BASE_URL="${ACS_URL:-$DEFAULT_BASE_URL}"
INPUT=""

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
