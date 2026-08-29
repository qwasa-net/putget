MENAME="$HOSTNAME"

IMAGEFILE="/tmp/getput_$MENAME.jpg"

CAMURL="https://127.0.0.1/cgi-bin/currentpic.cgi"
CAMAUTH="user:password"

PUTGETURL=https://putget.local/$MENAME/
PUTGETAUTH="user:password"
PUTGETHOST="putget.local"
CSEK="1234567890"
SSEK=""
ACCESSKEY=""

PUTGETHEADER1="x-sse-c: $SSEK"
PUTGETHEADER2="x-putget-accesskey: $ACCESSKEY"

CURLPUTOPTIONS="--insecure --silent --resolve $PUTGETHOST:443:127.0.0.1"

SLEEP_GETPUT=39
