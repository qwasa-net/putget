package server

import (
	"errors"
	"net/http"
	"path"
	"strings"

	"putget/internal/utils/loqq"
)

func (s *Server) handler(rsp http.ResponseWriter, req *http.Request) {
	clientIP := req.Header.Get("X-Forwarded-For")
	if clientIP == "" {
		clientIP = req.RemoteAddr
	}

	loqq.Info(req.Method, "client", clientIP, "url", req.URL)

	isStatic := s.staticURLPrefix != "" && isStaticPath(req.URL.Path, s.staticURLPrefix)

	var allowed bool
	if isStatic && req.Method == http.MethodGet && !s.staticAuth {
		allowed = true
	} else {
		allowed = s.auther.CheckAccess(req)
	}
	if !allowed {
		s.fail(rsp, errors.New("access denied"), 403)
		return
	}

	isListing := isListingPath(req.URL.Path, s.cfg.URLRoot, s.cfg.ListingPath)

	switch {
	case req.Method == http.MethodGet && isStatic:
		s.getStatic(rsp, req)
	case req.Method == http.MethodGet && isListing:
		s.getListing(rsp, req)
	case req.Method == http.MethodGet:
		s.getRecord(rsp, req)
	case (req.Method == http.MethodPut || req.Method == http.MethodPost) && !isListing && !isStatic:
		s.put(rsp, req)
	default:
		s.fail(rsp, errors.New("bad method"))
	}
}

func (s *Server) fail(rsp http.ResponseWriter, err error, status ...int) {
	code := http.StatusBadRequest
	if len(status) > 0 {
		code = status[0]
	}
	if err == nil {
		err = errors.New("error")
	}
	rsp.Header().Set("Connection", "close")
	rsp.Header().Set("Access-Control-Allow-Origin", "*")
	http.Error(rsp, err.Error(), code)
	loqq.Error("failed", "status", status, "err", err)
}

const defaultBucketName = "default"

func (s *Server) extractBucket(path string) string {
	bucket := defaultBucketName
	p := path

	if s.cfg.URLRoot != "" && s.cfg.URLRoot != "/" {
		if !strings.HasPrefix(p, s.cfg.URLRoot) {
			return bucket
		}
		p = strings.TrimPrefix(p, s.cfg.URLRoot)
	}

	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return bucket
	}

	parts := strings.SplitN(p, "/", 2)
	if parts[0] != "" {
		bucket = bucketNameCleanRE.ReplaceAllString(parts[0], "_")
	}
	return bucket
}

func isListingPath(reqPath, urlRoot, listingPath string) bool {
	reqClean := path.Clean("/" + strings.Trim(reqPath, "/"))
	if listingPath != "" {
		expected := path.Clean("/" + strings.Trim(urlRoot, "/") + "/" + strings.Trim(listingPath, "/"))
		return reqClean == expected
	}
	expected := path.Clean("/" + strings.Trim(urlRoot, "/"))
	return reqClean == expected
}

func staticURLPrefix(urlRoot, staticPath string) string {
	return path.Clean("/" + strings.Trim(urlRoot, "/") + "/" + strings.Trim(staticPath, "/"))
}

func staticPathRemainder(reqPath, prefix string) (string, bool) {
	reqClean := path.Clean("/" + strings.Trim(reqPath, "/"))

	if reqClean == prefix {
		return "", true
	}

	prefixWithSlash := prefix
	if prefixWithSlash != "/" {
		prefixWithSlash += "/"
	}

	if rest, ok := strings.CutPrefix(reqClean, prefixWithSlash); ok {
		return rest, true
	}

	return "", false
}

func isStaticPath(reqPath, prefix string) bool {
	_, ok := staticPathRemainder(reqPath, prefix)
	return ok
}
