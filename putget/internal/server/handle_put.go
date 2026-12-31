package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"putget/internal/db"
	"putget/internal/utils/loqq"
)

func (s *Server) put(rsp http.ResponseWriter, req *http.Request) {
	req.Body = http.MaxBytesReader(rsp, req.Body, int64(s.cfg.MaxBodyBytes))

	ctype := req.Header.Get("Content-Type")
	xssec := req.Header.Get("X-SSE-C")

	content, err := io.ReadAll(req.Body)
	if err != nil {
		s.fail(rsp, err)
		return
	}
	if len(content) == 0 {
		s.fail(rsp, errors.New("bad body: empty"))
		return
	}

	clength := int64(len(content))
	bucket := s.extractBucket(req.URL.Path)

	filename, err := s.files.Save(bucket, content, xssec)
	if err != nil {
		s.fail(rsp, err)
		return
	}

	rec := db.Record{
		Filename: filename,
		Size:     int64(len(content)),
		Ts:       time.Now(),
		Clength:  clength,
		Ctype:    ctype,
	}

	i, err := s.db.AddRecord(bucket, rec)
	if err != nil {
		s.fail(rsp, err)
		return
	}

	loqq.Info("saved", "file", filename, "size", len(content), "bucket", bucket, "xssec", (xssec != ""))
	rsp.WriteHeader(http.StatusOK)
	fmt.Fprintf(rsp, "ok|%v|%d|%d\n", filename, len(content), i)
}
