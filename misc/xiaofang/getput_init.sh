#!/bin/sh
PIDFILE='/run/getput.pid'

status()
{  PID=$(cat "$PIDFILE" 2>/dev/null)
   if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
     echo "$PID"
   else
     echo "not running"
   fi
}

start()
{
  LOG=/dev/null
  echo "Starting putget"
  /system/sdcard/bin/busybox nohup /bin/sh /root/getput.sh "$HOSTNAME" 2>/root/getput.log >/dev/null &
  PID=$!
  echo $PID > $PIDFILE
  echo $PID
}

stop()
{
  PID=$(cat "$PIDFILE" 2>/dev/null)
  [ -n "$PID" ] && kill "$PID" 2>/dev/null
  rm -f "$PIDFILE"
}

if [ $# -eq 0 ]; then
  start
else
  case $1 in start|stop|status)
    $1
    ;;
  esac
fi
