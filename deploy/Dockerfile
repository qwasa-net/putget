##
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /app

COPY src/ .

ENV CGO_ENABLED=1
ENV GOOS=linux

RUN go build \
    -a \
    -trimpath \
    -ldflags "-linkmode external -extldflags '-static'" \
    -tags netgo,sqlite_omit_load_extension \
    -o putget.bin \
    .

##
FROM scratch
LABEL name=putget

EXPOSE 18801

WORKDIR /

COPY --from=builder /app/putget.bin /putget

VOLUME "/files"

ENV PUTGET_FILES_ROOT="/files/"
ENV PUTGET_DB_PATH="/files/putget.sqlite"
ENV PUTGET_BIND_ADDRESS="0.0.0.0:18801"
ENV PUTGET_URL_ROOT="/"

CMD ["/putget"]