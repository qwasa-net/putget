package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"putget/internal/db"
	"strconv"
	"strings"
	"time"
)

func (s *Server) getListing(rsp http.ResponseWriter, _ *http.Request) {
	listing, err := s.db.GetBucketsLists()
	if err != nil {
		s.fail(rsp, err)
		return
	}

	data, err := json.Marshal(&listing)
	if err != nil {
		s.fail(rsp, err)
		return
	}

	rsp.Header().Set("Content-Type", "application/json")
	rsp.Header().Set("Access-Control-Allow-Origin", "*")
	rsp.WriteHeader(http.StatusOK)
	rsp.Write(data)
}

func (s *Server) getRecord(rsp http.ResponseWriter, req *http.Request) {
	var err error
	bucket := s.extractBucket(req.URL.Path)

	var ts int64
	dir := db.Backward
	if beforeQS := req.URL.Query().Get("before"); beforeQS != "" {
		if ts, err = strconv.ParseInt(beforeQS, 10, 64); err != nil {
			s.fail(rsp, err)
			return
		}
	} else if afterQS := req.URL.Query().Get("after"); afterQS != "" {
		if ts, err = strconv.ParseInt(afterQS, 10, 64); err != nil {
			s.fail(rsp, err)
			return
		}
		if ts > 0 {
			dir = db.Forward
		} else {
			ts = 0
		}
	}

	rec, err := s.db.GetRecord(bucket, ts, dir)
	if err != nil || rec == nil {
		s.fail(rsp, errors.New("no records"))
		return
	}

	eTag := recordETag(bucket, rec)
	reqTag := req.Header.Get("If-None-Match")
	if reqTag == "*" || reqTag == eTag {
		rsp.Header().Set("Access-Control-Allow-Origin", "*")
		rsp.Header().Set("Last-Modified", rec.Ts.Format(time.RFC1123Z))
		rsp.Header().Set("X-PutGet-TS", fmt.Sprintf("%d", rec.Ts.Unix()))
		rsp.Header().Set("ETag", eTag)
		rsp.Header().Set("Access-Control-Expose-Headers", "ETag, X-PutGet-TS, Last-Modified")
		rsp.WriteHeader(http.StatusNotModified)
		return
	}

	xssec := req.Header.Get("X-SSE-C")
	content, err := s.files.Read(rec.Filename, xssec)
	if err != nil {
		s.fail(rsp, err)
		return
	}
	if len(content) == 0 {
		s.fail(rsp, errors.New("bad content: empty"))
		return
	}

	clength := int64(len(content))

	rsp.Header().Set("Content-Type", rec.Ctype)
	rsp.Header().Set("Content-Length", fmt.Sprintf("%d", clength))
	rsp.Header().Set("Access-Control-Allow-Origin", "*")
	rsp.Header().Set("ETag", eTag)
	rsp.Header().Set("Last-Modified", rec.Ts.Format(time.RFC1123Z))
	rsp.Header().Set("X-PutGet-TS", fmt.Sprintf("%d", rec.Ts.Unix()))
	rsp.Header().Set("Access-Control-Expose-Headers", "ETag, X-PutGet-TS, Last-Modified")

	rsp.WriteHeader(http.StatusOK)
	rsp.Write(content)
}

func (s *Server) getStatic(rsp http.ResponseWriter, req *http.Request) {

	rel, ok := staticPathRemainder(req.URL.Path, s.staticURLPrefix)
	if !ok {
		s.fail(rsp, errors.New("not found"), http.StatusNotFound)
		return
	}

	// file mode: если StaticServe не оканчивается "/", всегда отдаём один и тот же файл
	serveDirMode := strings.HasSuffix(s.cfg.StaticServe, "/")
	localPath := s.cfg.StaticServe

	if serveDirMode {
		// простая защита от traversal и т.п.
		if strings.Contains(rel, "..") || strings.Contains(rel, "~") {
			s.fail(rsp, errors.New("forbidden path"), http.StatusForbidden)
			return
		}

		cleanRel := strings.TrimPrefix(path.Clean("/"+rel), "/")
		if cleanRel == "" {
			cleanRel = "index.html"
		}
		localPath = filepath.Join(s.cfg.StaticServe, filepath.FromSlash(cleanRel))
	}

	var content []byte
	var err error

	// кеш оставляем только для режима "один файл"
	if !serveDirMode && s.cfg.StaticServeCache {
		s.staticOnce.Do(func() {
			s.staticData, s.staticErr = os.ReadFile(localPath)
		})
		content, err = s.staticData, s.staticErr
	} else {
		content, err = os.ReadFile(localPath)
	}

	if err != nil {
		s.fail(rsp, err, http.StatusInternalServerError)
		return
	}

	ctype := mime.TypeByExtension(filepath.Ext(localPath))
	if ctype == "" {
		ctype = http.DetectContentType(content)
	}

	rsp.Header().Set("Content-Type", ctype)
	rsp.Header().Set("Content-Length", strconv.Itoa(len(content)))
	rsp.Header().Set("Access-Control-Allow-Origin", "*")
	rsp.WriteHeader(http.StatusOK)
	rsp.Write(content)
}

func recordETag(bucket string, rec *db.Record) string {
	return fmt.Sprintf(`"%s-%d"`, bucket, rec.ID)
}
