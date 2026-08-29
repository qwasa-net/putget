// Package server serves the HTTP API.
package server

import (
	"net/http"
	"regexp"
	"sync"
	"time"

	"putget/internal/auth"
	"putget/internal/db"
	"putget/internal/filestore"
	"putget/internal/utils/loqq"
)

var bucketNameCleanRE = regexp.MustCompile("[^a-zA-Z0-9]")

// Config holds server settings.
type Config struct {
	BindAddress      string `default:"localhost:8800" usage:"server bind address"`
	URLRoot          string `default:"/" usage:"URL prefix"`
	ListingPath      string `default:"" usage:"path for bucket listing"`
	StaticServe      string `default:"" usage:"path to static file to serve"`
	StaticPath       string `default:"/static" usage:"URL path prefix for static content"`
	StaticServeCache bool   `default:"false" usage:"cache static file in memory"`
	Timeout          int    `default:"60" usage:"server timeout in seconds"`
	MaxBodyBytes     int64  `default:"10485760"`
}

// Server serves the HTTP API.
type Server struct {
	cfg             Config
	db              db.DB
	files           *filestore.Store
	auther          *auth.Authorizer
	staticOnce      sync.Once
	staticData      []byte
	staticErr       error
	staticURLPrefix string
	staticAuth      bool
}

// New creates a Server.
func New(cfg Config, db db.DB, fs *filestore.Store, auther *auth.Authorizer) *Server {
	s := &Server{
		cfg:    cfg,
		db:     db,
		files:  fs,
		auther: auther,
	}
	if cfg.StaticServe != "" {
		s.staticURLPrefix = staticURLPrefix(cfg.URLRoot, cfg.StaticPath)
	}
	return s
}

// Start runs the HTTP server.
func (s *Server) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc(s.cfg.URLRoot, s.handler)

	timeout := time.Duration(s.cfg.Timeout) * time.Second
	srv := &http.Server{
		Addr:         s.cfg.BindAddress,
		Handler:      mux,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
		IdleTimeout:  timeout,
	}

	loqq.Info("listening", "addr", s.cfg.BindAddress, "url", s.cfg.URLRoot)
	return srv.ListenAndServe()
}
