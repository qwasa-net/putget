#!/bin/sh

export PATH=/system/sdcard/bin:/system/bin:/bin:/sbin:/usr/bin:/usr/sbin
export OPENSSL_CONF=/dev/null

export XXD="/bin/busybox xxd"

CAMURL=""
CAMAUTH=""
IMAGEFILE="/tmp/image.jpg"
CONTENT_TYPE="image/jpeg"
CURLGETOPTIONS="--insecure --silent"
CURLPUTOPTIONS="--insecure --silent"
PUTGETURL=""
PUTGETAUTH=""
PUTGETHOST=""
PUTGETHEADER1="X-H1:"
PUTGETHEADER2="X-H2:"
CSEK=""
SLEEP_GETPUT=600

[ -r /root/getput_env.sh ] || { echo "no /root/getput_env.sh" >&2; exit 1; }
source /root/getput_env.sh

HKEY=$(echo -n "$CSEK" | openssl dgst -sha256 -binary | ${XXD} -p -c 256 | tr -d ' \n')

while true
do
    sleep $SLEEP_GETPUT
    rm -f "$IMAGEFILE"
    timeout -t 60 curl "$CAMURL" --user "$CAMAUTH" $CURLGETOPTIONS -o "$IMAGEFILE"
    if [ -s "$IMAGEFILE" ]
    then
        if [ -n "$CSEK" ]
        then
            IV=$(openssl rand -hex 8)
            IV_HEX=$(echo -n "$IV" | ${XXD} -p -c 256 | tr -d ' \n')
            openssl enc -aes-256-ctr -K "$HKEY" -iv "$IV_HEX" -in "$IMAGEFILE" -out "$IMAGEFILE.aes"
            echo -n "$IV" > "$IMAGEFILE.data"
            cat "$IMAGEFILE.aes" >> "$IMAGEFILE.data"
        else
            cp "$IMAGEFILE" "$IMAGEFILE.data"
        fi

        timeout -t 60 \
        curl $CURLPUTOPTIONS \
        -X PUT "$PUTGETURL" \
        --user "$PUTGETAUTH" \
        -H "Host: $PUTGETHOST" \
        -H "Content-type: $CONTENT_TYPE" \
        -H "$PUTGETHEADER1" \
        -H "$PUTGETHEADER2" \
        --data-binary @"$IMAGEFILE.data"
    fi
done
