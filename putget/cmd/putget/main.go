// Package main runs the HTTP server.
package main

import (
	"putget/internal/auth"
	"putget/internal/config"
	"putget/internal/db"
	"putget/internal/filestore"
	"putget/internal/server"
	"putget/internal/utils/loqq"
)

func main() {
	cfg := config.Load()
	loqq.Configure(&cfg.Log)

	database, err := db.New(cfg.DB)
	if err != nil {
		loqq.Error("failed to initialize storage: %v", err)
		return
	}
	defer database.Close()

	files := filestore.New(cfg.FileStore)
	auther := auth.New(cfg.Auth)
	srv := server.New(cfg.Server, database, files, auther)

	loqq.Info(
		"starting putget",
		"files", cfg.FileStore.Root,
		"db", cfg.DB.Path,
		"auth", len(cfg.Auth.Secret) > 0,
		"static", cfg.Server.StaticServe,
	)
	if err := srv.Start(); err != nil {
		loqq.Info("server stopped", "err", err)
	}
}
