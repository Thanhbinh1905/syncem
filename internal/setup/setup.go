package setup

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/control"
)

type Runner struct {
	Input                                              io.Reader
	Output                                             io.Writer
	Terminal, CI, NoColor                              bool
	Lang, Home, Hostname, Binary, Version, SavedServer string
	SudoUser                                           string
	Login                                              func(context.Context, Login) error
	start                                              func(context.Context, service) error
}

type Login struct {
	Server, User, Password, RunAs string
	Plain, NonInteractive         bool
}

type options struct {
	role, scope, root, port, admin, passwordFile, join, joinFile, name, relayName, server string
	yes, plain, nonInteractive, skipLogin                                                 bool
}

func (r Runner) Run(ctx context.Context, args []string) error {
	f := form{in: r.Input, out: r.Output, lang: r.Lang}
	var o options
	fs := flag.NewFlagSet("syncem setup", flag.ContinueOnError)
	fs.SetOutput(r.Output)
	for _, v := range []struct {
		name  string
		value *string
	}{
		{"role", &o.role}, {"service", &o.scope}, {"root", &o.root}, {"port", &o.port}, {"admin", &o.admin},
		{"admin-password-file", &o.passwordFile}, {"join", &o.join}, {"join-file", &o.joinFile},
		{"name", &o.name}, {"relay-name", &o.relayName}, {"server", &o.server},
	} {
		fs.StringVar(v.value, v.name, "", f.text("flag."+v.name))
	}
	for _, v := range []struct {
		name  string
		value *bool
	}{
		{"yes", &o.yes}, {"plain", &o.plain}, {"non-interactive", &o.nonInteractive}, {"skip-login", &o.skipLogin},
	} {
		fs.BoolVar(v.value, v.name, false, f.text("flag."+v.name))
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return f.err("unexpectedArg", fs.Arg(0))
	}
	f.plain = o.plain || r.NoColor
	f.interactive = r.Terminal && r.Input != nil && !r.CI && !o.nonInteractive
	if f.interactive && f.plain {
		f.lines = &lineReader{Reader: bufio.NewReader(f.in)}
	}
	scope, err := r.existingScope(f, o.scope)
	if err != nil {
		return err
	}
	if scope != "" {
		o.scope = scope
		s, err := r.service(f, scope)
		if err != nil {
			return err
		}
		return r.configureExisting(ctx, f, o, s)
	}
	if o.role == "" {
		if !f.interactive {
			return f.err("missing", "--role host|join|cli")
		}
		if err := f.choose(ctx, "purpose", &o.role, "host", "join", "cli"); err != nil {
			return err
		}
	}
	switch o.role {
	case "cli":
		if o.join != "" || o.joinFile != "" {
			return f.err("needsJoinRole")
		}
		if o.skipLogin {
			f.say("cliReady")
			return nil
		}
		o.server = cmp.Or(o.server, r.SavedServer)
		if o.server == "" {
			if !f.interactive {
				return f.err("missing", "--server URL (or --skip-login)")
			}
			if err := f.input(ctx, "controlURL", &o.server, false, f.required); err != nil {
				return err
			}
		}
		return r.Login(ctx, Login{Server: o.server, Plain: f.plain, NonInteractive: !f.interactive})
	case "host", "join":
		return r.configure(ctx, f, o)
	default:
		return f.err("badRole")
	}
}

func (r Runner) configure(ctx context.Context, f form, o options) error {
	if o.scope == "" {
		if !f.interactive {
			return f.err("missing", "--service user|system")
		}
		if err := f.choose(ctx, "scope", &o.scope, "user", "system"); err != nil {
			return err
		}
	}
	s, err := r.service(f, o.scope)
	if err != nil {
		return err
	}
	if err := s.load(); err != nil {
		return err
	}
	if s.configured != "" && o.root == "" && o.port == "" {
		f.say("configured", f.text(s.configured), s.address())
		return s.privateConfigDir()
	}
	return r.configureNode(ctx, f, o, s)
}

func (r Runner) configureNode(ctx context.Context, f form, o options, s service) error {
	var err error
	if s.configured == "" && o.role == "host" {
		if o.join != "" || o.joinFile != "" {
			return f.err("needsJoinRole")
		}
		s.env.remove("SYNCEM_JOIN")
	}
	var join control.JoinCode
	if s.configured == "" && o.role == "join" {
		if o.join != "" && o.joinFile != "" {
			return f.err("joinSources")
		}
		check := func(v string) error {
			var err error
			join, err = control.ParseJoinCode(v)
			if err != nil {
				return f.err("badJoin")
			}
			return nil
		}
		switch {
		case o.joinFile != "":
			o.join, err = readLine(o.joinFile, 64<<10)
			if err == nil {
				err = check(o.join)
			}
		case o.join != "":
			err = check(o.join)
		case f.interactive:
			err = f.input(ctx, "joinCode", &o.join, true, check)
		default:
			err = f.err("missing", "--join CODE or --join-file FILE")
		}
		if err != nil {
			return err
		}
		f.say("cluster", display(join.ClusterID))
		for _, url := range join.URLs {
			f.say("control", display(url))
		}
		name := o.name
		if name == "" {
			name = control.SanitizeNodeName(r.Hostname)
			if f.interactive {
				if err := f.input(ctx, "machineName", &name, false, f.required); err != nil {
					return err
				}
			}
		}
		if err := s.setJoinName(f, name, o.relayName); err != nil {
			return err
		}
	}
	root := cmp.Or(o.root, s.root())
	if o.root == "" && f.interactive && s.configured == "" {
		if err := f.input(ctx, "folder", &root, false, f.required); err != nil {
			return err
		}
	}
	if err := s.setPaths(f, root, o.port); err != nil {
		return err
	}
	var password string
	if s.configured == "" && o.role == "host" && !s.legacyHost() {
		password, err = firstAdmin(ctx, f, &o)
		if err != nil {
			return err
		}
	}
	f.say("review")
	f.say("reviewService", f.text(o.scope), s.owner, s.address())
	f.say("reviewFolder", display(s.root()))
	if s.configured == "" && o.role == "join" {
		f.say("reviewMachine", s.env.get("SYNCEM_NAME"))
	}
	if s.configured == "" && o.admin != "" {
		f.say("reviewAdmin", o.admin)
	}
	if !o.yes {
		if !f.interactive {
			return f.err("missing", "--yes")
		}
		answer := false
		if err := f.ask(ctx, confirm(f, &answer), false); err != nil {
			return err
		}
		if !answer {
			f.say("cancelled")
			return nil
		}
	}
	return r.apply(ctx, f, s, o.role, o.admin, password, join)
}

func firstAdmin(ctx context.Context, f form, o *options) (string, error) {
	checkName := func(v string) error {
		if !control.ValidUserName(v) {
			return f.err("badAdmin")
		}
		return nil
	}
	if o.admin == "" {
		if !f.interactive {
			return "", f.err("missing", "--admin NAME")
		}
		if err := f.input(ctx, "adminName", &o.admin, false, checkName); err != nil {
			return "", err
		}
	} else if err := checkName(o.admin); err != nil {
		return "", err
	}
	o.admin = control.NormalizeName(o.admin)
	checkPassword := func(v string) error {
		if !control.ValidPassword(v) || strings.ContainsAny(v, "\r\n\x00") || len(v) > 8191 {
			return f.err("badPassword")
		}
		return nil
	}
	var password string
	if o.passwordFile != "" {
		v, err := readLine(o.passwordFile, 8193)
		if err != nil {
			return "", err
		}
		return v, checkPassword(v)
	}
	if !f.interactive {
		return "", f.err("missing", "--admin-password-file FILE")
	}
	if err := f.input(ctx, "password", &password, true, checkPassword); err != nil {
		return "", err
	}
	var confirm string
	err := f.input(ctx, "confirmPassword", &confirm, true, func(v string) error {
		if v != password {
			return f.err("passwordMismatch")
		}
		return nil
	})
	return password, err
}

func (f form) required(s string) error {
	if strings.TrimSpace(s) == "" {
		return f.err("required")
	}
	return nil
}

func readLine(path string, limit int64) (string, error) {
	r, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return "", err
	}
	v := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if int64(len(b)) > limit || strings.ContainsAny(v, "\r\n\x00") {
		return "", fmt.Errorf("expected one line in %s", path)
	}
	return v, nil
}

func display(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return '\uFFFD'
		}
		return r
	}, s)
}
