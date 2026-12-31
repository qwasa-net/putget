##
FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ENV CGO_ENABLED=0
ENV GOOS=linux
ENV GOFLAGS=""

RUN pwd; \
    go build -v -trimpath -ldflags='-w -s' -o putget.bin ./cmd/putget; \
    go build -v -trimpath -ldflags='-w -s' -o purger.bin ./cmd/purger; \
    go build -v -trimpath -ldflags='-w -s' -o keygen.bin ./cmd/keygen; \
    ls -l

##
FROM scratch
LABEL name=putget

EXPOSE 18801

WORKDIR /

COPY --from=builder /app/putget.bin /putget
COPY --from=builder /app/purger.bin /purger
COPY --from=builder /app/keygen.bin /keygen

VOLUME "/files"

ENV PUTGET_FILE_STORE_ROOT="/files/"
ENV PUTGET_DB_PATH="/files/putget.sqlite"
ENV PUTGET_SERVER_BIND_ADDRESS="0.0.0.0:18801"
ENV PUTGET_SERVER_URL_ROOT="/"

CMD ["/putget"]