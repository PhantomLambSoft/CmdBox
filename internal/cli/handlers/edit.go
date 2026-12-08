package handlers

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/pelletier/go-toml/v2"
)

const (
	editHeader      = "# Save to apply. Delete everything and save to cancel.\n\n"
	editErrorPrefix = "# ERROR: "
)

// selectEditor picks the in-terminal or external editor. It is a variable so tests can substitute a scripted editor
// instead of opening a real one.
var selectEditor = ui.SelectEditor

func editAsTOML[T any](current T, edit ui.EditFunc, validate func(T) error) (T, bool, error) {
	var zero T

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(current); err != nil {
		return zero, false, fmt.Errorf("encoding for edit: %w", err)
	}
	original := editHeader + buf.String()
	text := original

	for {
		edited, err := edit(text)
		if err != nil {
			return zero, false, err
		}

		body := stripEditErrors(edited)
		if strings.TrimSpace(body) == "" {
			return zero, false, ui.ErrEditCanceled
		}
		if normalizeEdit(body) == normalizeEdit(original) {
			return current, false, nil
		}

		var candidate T
		err = toml.NewDecoder(strings.NewReader(body)).DisallowUnknownFields().Decode(&candidate)
		if err == nil && validate != nil {
			err = validate(candidate)
		}
		if err == nil {
			return candidate, true, nil
		}

		text = withEditError(body, err)
	}
}

func withEditError(body string, err error) string {
	var b strings.Builder
	for _, line := range strings.Split(err.Error(), "\n") {
		b.WriteString(editErrorPrefix)
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(body)
	return b.String()
}

func stripEditErrors(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(line, editErrorPrefix) {
			kept = append(kept, line)
		}
	}
	return strings.TrimLeft(strings.Join(kept, "\n"), "\n")
}

func normalizeEdit(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// setOrClear handles clearable string fields. Unchanged does nothing, blank sets the clear flag, anything else sets the
// new value.
func setOrClear(original, edited string, value **string, clear *bool) {
	edited = strings.TrimSpace(edited)
	if edited == original {
		return
	}
	if edited == "" {
		*clear = true
		return
	}
	*value = &edited
}
