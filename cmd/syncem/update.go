package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/release"
	"github.com/Thanhbinh1905/syncem/internal/update"
)

func runUpdate(ctx context.Context, args []string, in io.Reader, out io.Writer, interactive bool) error {
	flags := flag.NewFlagSet("syncem update", flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() {
		fmt.Fprintln(out, "usage: syncem update [--check | --rollback] [--yes]")
		flags.PrintDefaults()
	}
	check := flags.Bool("check", false, "show installed and latest versions, owner and units")
	yes := flags.Bool("yes", false, "skip confirmation")
	rollback := flags.Bool("rollback", false, "restore the previous binary")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || (*check && (*rollback || *yes)) {
		return fmt.Errorf("use syncem update --help for valid options")
	}
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find running executable: %w", err)
	}
	home, _ := os.UserHomeDir()
	return update.Run(ctx, update.Options{
		Binary: binary, Installed: buildVersion(), Home: home,
		UserRecord:   filepath.Join(home, ".config", "syncem", "install.json"),
		SystemRecord: "/etc/syncem/install.json",
		Source:       release.Official(&http.Client{Timeout: 2 * time.Minute}),
		Check:        *check, Rollback: *rollback, Output: out,
		Confirm: func() error {
			if *yes {
				return nil
			}
			if !interactive {
				return fmt.Errorf("confirmation needs a terminal; rerun with --yes to proceed")
			}
			fmt.Fprint(out, "Continue? [y/N] ")
			line, _ := bufio.NewReader(in).ReadString('\n')
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "y", "yes":
				return nil
			default:
				return errors.New("cancelled; nothing changed")
			}
		},
	})
}
