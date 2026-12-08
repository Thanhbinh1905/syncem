package setup

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	_ "github.com/Thanhbinh1905/syncem/internal/setup/terminal"
	"github.com/Thanhbinh1905/syncem/web"
)

type form struct {
	in                 io.Reader
	out                io.Writer
	lines              *lineReader
	plain, interactive bool
	lang               string
}

func (f form) text(key string, args ...any) string {
	return web.T(f.lang, "terminalSetup."+key, args...)
}

func (f form) say(key string, args ...any) {
	fmt.Fprintln(f.out, f.text(key, args...))
}

func (f form) err(key string, args ...any) error {
	return fmt.Errorf("%s", f.text(key, args...))
}

// Huh creates a scanner for each accessible field. A read must not consume the next answer.
type lineReader struct {
	*bufio.Reader
	ended bool
}

func (r *lineReader) Read(p []byte) (int, error) {
	for i := range p {
		b, err := r.ReadByte()
		if err != nil {
			r.ended = true
			return i, err
		}
		p[i] = b
		if b == '\n' {
			return i + 1, nil
		}
	}
	return len(p), nil
}

func (f form) ask(ctx context.Context, field huh.Field, secret bool) error {
	if f.plain {
		field.WithTheme(&huh.Theme{})
		var input io.Reader = f.lines
		if secret {
			input = f.in
		}
		if err := field.RunAccessible(f.out, input); err != nil {
			return err
		}
		fmt.Fprintln(f.out)
		if f.lines.ended && !secret {
			return io.ErrUnexpectedEOF
		}
		return nil
	}
	theme := huh.ThemeBase()
	accent := lipgloss.Color("74")
	theme.Focused.Base = theme.Focused.Base.BorderForeground(accent)
	theme.Focused.Title = theme.Focused.Title.Bold(true).Foreground(accent)
	theme.Focused.SelectSelector = theme.Focused.SelectSelector.Foreground(accent)
	theme.Focused.FocusedButton = theme.Focused.FocusedButton.Background(accent).Foreground(lipgloss.Color("0"))
	theme.Blurred = theme.Focused
	return huh.NewForm(huh.NewGroup(field)).WithInput(f.in).WithOutput(f.out).
		WithTheme(theme).WithWidth(64).WithShowHelp(false).RunWithContext(ctx)
}

type numberedSelect struct {
	*huh.Select[string]
	count int
}

func (s numberedSelect) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && k.Type == tea.KeyRunes {
		if n, err := strconv.Atoi(k.String()); err == nil && n >= 1 && n <= s.count {
			s.Select.Update(tea.KeyMsg{Type: tea.KeyHome})
			for i := 1; i < n; i++ {
				s.Select.Update(tea.KeyMsg{Type: tea.KeyDown})
			}
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		}
	}
	_, cmd := s.Select.Update(msg)
	return s, cmd
}

func (f form) choose(ctx context.Context, title string, value *string, values ...string) error {
	options := make([]huh.Option[string], 0, len(values))
	for i, v := range values {
		label := f.text(v)
		if !f.plain {
			label = fmt.Sprintf("%d. %s", i+1, label)
		}
		options = append(options, huh.NewOption(label, v))
	}
	field := huh.NewSelect[string]().Title(f.text(title)).Options(options...).Value(value)
	if !f.plain {
		field.Description(f.text("selectHelp"))
	}
	if err := f.ask(ctx, numberedSelect{field, len(values)}, false); err != nil {
		return err
	}
	if !f.plain {
		f.say("answered", f.text(title), f.text(*value))
	}
	return nil
}

func confirm(f form, answer *bool) *huh.Confirm {
	return huh.NewConfirm().Title(f.text("startService")).Affirmative(f.text("start")).Negative(f.text("cancel")).Value(answer)
}

func (f form) input(ctx context.Context, title string, value *string, secret bool, check func(string) error) error {
	initial := *value
	field := huh.NewInput().Title(f.text(title)).Value(value).Validate(func(v string) error {
		if f.plain && !secret && v == "" {
			v = initial
		}
		return check(v)
	})
	if f.plain && initial != "" && !secret {
		field.Title(fmt.Sprintf("%s [%s]", f.text(title), display(initial)))
	}
	if secret {
		field.EchoMode(huh.EchoModePassword)
	}
	if err := f.ask(ctx, field, secret); err != nil {
		return err
	}
	if err := check(*value); err != nil {
		return err
	}
	if !f.plain {
		if secret {
			f.say("entered", f.text(title))
		} else {
			f.say("answered", f.text(title), display(*value))
		}
	}
	return nil
}
