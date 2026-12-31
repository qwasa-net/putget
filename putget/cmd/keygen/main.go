// Package main generates access keys.
package main

import (
	"flag"
	"fmt"
	"os"

	"putget/internal/auth"
	"putget/internal/config"
)

var (
	method     string
	path       string
	ip         string
	salt       string
	raw        bool
	authHeader bool
)

func registerFlags(fs *flag.FlagSet) {
	fs.StringVar(&method, "method", "GET", "HTTP method (e.g. GET, PUT, POST)")
	fs.StringVar(&path, "path", "/", "Request path")
	fs.StringVar(&ip, "ip", "", "Client IP (if ip validation is enabled)")
	fs.StringVar(&salt, "salt", "", "Custom salt (optional)")
	fs.BoolVar(&raw, "raw", false, "Print only the access key")
	fs.BoolVar(&authHeader, "auth-header", false, "Print as header")
}

func main() {

	var key string
	var err error

	cfg := config.Load(registerFlags)

	if len(cfg.Auth.Secret) > 0 {
		auther := auth.New(cfg.Auth)
		key, err = auther.GenerateAccessKey(method, path, ip, salt)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to generate key: %v\n", err)
			os.Exit(1)
		}
	} else {
		key = ""
	}

	if raw {
		fmt.Println(key)
		return
	}

	if authHeader {
		fmt.Printf("%s: %s", cfg.Auth.AccessKeyName, key)
		return
	}

	fmt.Printf("%s %s: %s", method, cfg.Auth.AccessKeyName, key)

}
