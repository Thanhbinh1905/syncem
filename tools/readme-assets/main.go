// Command readme-assets regenerates the README's demo GIF and screenshots in
// docs/assets. It starts two real nodes, "pc" (the control) and "laptop", fills
// their drives with demo files and drives google-chrome through them.
//
//	go run ./tools/readme-assets
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	out := flag.String("out", "docs/assets", "folder to write demo.gif and the screenshots to")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "readme-assets:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	dir, err := os.MkdirTemp("", "readme-assets-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pc, laptop, err := startCluster(ctx, dir)
	if pc != nil {
		defer pc.close()
	}
	if laptop != nil {
		defer laptop.close()
	}
	if err != nil {
		return err
	}
	p, err := newProxy(pc, laptop)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	bctx, closeBrowser, err := newBrowser(ln.Addr().String(), filepath.Join(dir, "chrome"))
	if err != nil {
		return err
	}
	defer closeBrowser()
	if err := signIn(bctx, "https://"+pc.domain); err != nil {
		return fmt.Errorf("signing in: %w", err)
	}
	if err := screenshots(bctx, out, pc, laptop); err != nil {
		return err
	}
	return demo(bctx, out, dir, pc)
}
