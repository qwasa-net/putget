#!/bin/bash

FILES_ROOT="${FILES_ROOT:-/home/putget/files}"
DEPLOY_ROOT="${DEPLOY_ROOT:-/home/putget/deploy}"
CONFIG="${CONFIG_FILE:-/home/putget/putget.env}"
FILES_OWNER="${FILES_OWNER:-$USER}"
FILES_OLD="${FILES_OLD:-21}"
PUTGET_CONTAINER_NAME="${PUTGET_CONTAINER_NAME:-putget}"
DOCKER_BIN="${DOCKER_BIN:-/usr/bin/podman}"

#
echo "@ $0 `/usr/bin/date`"

# show disk usage before maintenance
df -h "${FILES_ROOT}"

# stop the putget service for maintenance
systemctl --user stop systemd-podman-putget.service
sleep 2
${DOCKER_BIN} container ls | grep ${PUTGET_CONTAINER_NAME}

# cleanup all old files, not purged
/usr/bin/find "${FILES_ROOT}" -user "${FILES_OWNER}" -type f -mtime "+${FILES_OLD}" -delete
/usr/bin/find "${FILES_ROOT}" -mindepth 1 -user "${FILES_OWNER}" -type d -empty -delete

# rotate logs
/usr/sbin/logrotate --verbose --state "${FILES_ROOT}"/logrotate.state "${DEPLOY_ROOT}"/logrotate.conf

# run the purger (db vacuum and files cleanup)
${DOCKER_BIN} run \
  --rm \
  --env-file ${CONFIG} \
  --volume ${FILES_ROOT}:/files \
  ${PUTGET_CONTAINER_NAME} /purger --log-level debug

# show disk usage after purger run
df -h "${FILES_ROOT}"

# start the putget service back
sleep 2
systemctl --user start systemd-podman-putget.service

# all is good
exit 0