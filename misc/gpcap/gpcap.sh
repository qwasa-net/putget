#!/bin/sh
# set -x

FFMPEG=$(command -v ffmpeg)
CURL=$(command -v curl)
OPENSSL=$(command -v openssl)
HEXDUMP=$(command -v hexdump)
MOGRIFY=$(command -v mogrify)

for cmd in ffmpeg curl openssl hexdump timeout; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "error: required command '$cmd' not found -- exiting" >&2
        exit 1
    fi
done

##
# defaults
SOURCES=""

SLEEP_GETPUT=99
RUN_CMD_AFTER_WORK=""
RUN_CMD_BEFORE_WORK=""
TIMEOUTS=22
DEBUG_OUTPUT="/dev/null"
LOG_LIMIT=1000
CYCLES_LIMIT=654321

# rtsp options
FFMPEG_OPTS="-threads 1 -fflags nobuffer -flags low_delay -analyzeduration 500000 -probesize 32768"

# image fetch options
CURLOPTIONS="--fail --silent --show-error --location --insecure"

# temporary image file
IMAGEFILE="$(mktemp -u /tmp/gpcap-image.XXXXXX)" || exit 1

# client, server encryption keys
CSEK=""
SSEK=""

# putget server
PUTGETURL=""
PUTGETHOST=""
PUTGETAUTH=""
GPCLIENT="gpcap"
CONTENTTYPE="image/jpeg"

#TS_LABEL_FORMAT="%Y-%m-%d %H:%M:%S"
TS_LABEL_FORMAT=
TS_LABEL_COLOR="yellow"
TS_LABEL_BGCOLOR="black"
TS_LABEL_SIZE=30

# load env file
if [ -n "$1" -a -f "$1" ]; then
    . "$1"
fi

if [ -n "$CSEK" ]; then
    CSEKH=$(echo -n "$CSEK" | openssl dgst -sha256 -binary | hexdump -v -e '/1 "%02x"' | tr -d ' \n')
else
    CSEKH=""
fi

#
capture_image_rtsp() {
    url="$1"
    output="$2"

    timeout "$TIMEOUTS" \
    ${FFMPEG} \
    -nostdin -hide_banner -loglevel fatal \
    -rtsp_transport tcp -allowed_media_types video \
    ${FFMPEG_OPTS} \
    -i "${url}" \
    -an -sn -f image2 -frames:v 1 -update true -q:v 2 -y \
    "${output}"
}

capture_image_http() {
    url="$1"
    output="$2"

    timeout "$TIMEOUTS" \
    ${CURL} $CURLOPTIONS \
    --max-time "$TIMEOUTS" \
    --output "${output}" \
    "${url}"
}

capture_image() {
    stype="$1"
    url="$2"
    output="$3"

    case "$stype" in
        rtsp) capture_image_rtsp "$url" "$output" ;;
        http|https) capture_image_http "$url" "$output" ;;
        *) echo "error: unsupported source type '$stype'" >&2; return 1 ;;
    esac
}

annotate_image() {
    local image="$1"
    if [ -n "${TS_LABEL_FORMAT}" -a -n "${MOGRIFY}" ]; then
        DATE_STR=$(date +"${TS_LABEL_FORMAT}")
        ${MOGRIFY} \
        -gravity SouthWest \
        -pointsize "${TS_LABEL_SIZE}" \
        -fill "${TS_LABEL_COLOR}" \
        -undercolor "${TS_LABEL_BGCOLOR}" \
        -annotate +10+10 "${DATE_STR}" "${image}"
    fi
}

encrypt_image() {
    local input="$1"
    local output="$2"
    local key="$3"

    local iv
    iv=$(tr -dc 'A-Za-z0-9' < /dev/urandom 2>/dev/null | head -c 16) # NB: printable IV
    local iv_hex
    iv_hex=$(echo -n "$iv" | hexdump -v -e '/1 "%02x"')

    openssl enc -aes-256-ctr -K "${key}" -iv "${iv_hex}" -in "${input}" -out "${input}.aes"
    echo -n "$iv" > "${output}"
    cat "${input}.aes" >> "${output}"
}

upload_image() {
    file="$1"
    url="$2"
    stream_id="$3"

    set --
    set -- "$@" -X PUT "${url}${stream_id}"
    set -- "$@" --data-binary @"${file}"
    set -- "$@" -H "x-putget-client: ${GPCLIENT}"
    [ -n "${DEBUG_OUTPUT}" ] && set -- "$@" --output "${DEBUG_OUTPUT}"
    [ -n "${PUTGETAUTH}" ] && set -- "$@" --user "${PUTGETAUTH}"
    [ -n "${PUTGETHOST}" ] && set -- "$@" -H "host: ${PUTGETHOST}"
    [ -n "${CONTENTTYPE}" ] && set -- "$@" -H "content-type: ${CONTENTTYPE}"
    [ -n "${ACCESSKEY}" ] && set -- "$@" -H "x-putget-accesskey: ${ACCESSKEY}"
    [ -n "${SSEK}" ] && set -- "$@" -H "x-sse-c: ${SSEK}"

    timeout "$TIMEOUTS" \
    ${CURL} $CURLOPTIONS \
    "$@"
}

do_source() {

    STREAM_ID="$1"
    STREAM_TYPE="$2"
    STREAM_URL="$3"

    rm -f "$IMAGEFILE" "$IMAGEFILE.aes" "$IMAGEFILE.enc"

    capture_image "${STREAM_TYPE}" "${STREAM_URL}" "${IMAGEFILE}" || return 1
    [ -s "$IMAGEFILE" ] || return 1

    if [ -n "$TS_LABEL_FORMAT" ]; then
        annotate_image "${IMAGEFILE}"
    fi

    PUTFILE="${IMAGEFILE}"
    if [ -n "$CSEKH" ]; then
        encrypt_image "${IMAGEFILE}" "${IMAGEFILE}.enc" "${CSEKH}"
        PUTFILE="${IMAGEFILE}.enc"
    fi

    if [ -n "$PUTGETURL" ]; then
        upload_image "${PUTFILE}" "${PUTGETURL}" "${STREAM_ID}"
    fi

}

run_cmd() {
    [ -n "$1" ] || return 0
    sh -c "$1" >/dev/null 2>&1
}

main() {
    cycle_count=0
    while true
    do
        sleep "${SLEEP_GETPUT}"

        run_cmd "${RUN_CMD_BEFORE_WORK}"
        printf '%s\n' "${SOURCES}" | while IFS='|' read -r STREAM_ID STREAM_TYPE STREAM_URL
        do
            [ -n "${STREAM_ID}" ] || continue
            case "${STREAM_ID}" in \#*) continue ;; esac
            [ -n "${STREAM_TYPE}" ] || continue
            [ -n "${STREAM_URL}" ] || continue

            do_source "$STREAM_ID" "$STREAM_TYPE" "$STREAM_URL" || true
        done
        run_cmd "${RUN_CMD_AFTER_WORK}"

        cycle_count=$((cycle_count + 1))
        [ "$cycle_count" -ge "$CYCLES_LIMIT" ] && break
    done
}

umask 077
main 2>&1 | { head -n "${LOG_LIMIT}"; cat >/dev/null; }
