package console

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/php-parser-go/token"
)

const (
	jsonNull  = "null"
	jsonTrue  = "true"
	jsonFalse = "false"

	shortcutSeparator = "|"
	usageSeparator    = " "

	errDecodeList      = "decoding artisan list: %w"
	errDecodeCommand   = "decoding command %q: %w"
	errDecodeArguments = "arguments: %w"
	errDecodeOptions   = "options: %w"
	errExpectedObject  = "expected a JSON object or an empty array"
	errAliasSeparator  = "alias %q contains the list separator %q"

	cleanSpace          = string(rune(token.CharSpace))
	cleanTab            = string(rune(token.CharTab))
	cleanCarriageReturn = string(rune(token.CharCarriageReturn))
	cleanControls       = token.TextNewline + cleanTab + cleanCarriageReturn
)

var errNotObject = errors.New(errExpectedObject)

type listJSON struct {
	Commands []commandJSON `json:"commands"`
}

type commandJSON struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Usage       []string `json:"usage"`
	Hidden      bool     `json:"hidden"`
	Definition  struct {
		Arguments json.RawMessage `json:"arguments"`
		Options   json.RawMessage `json:"options"`
	} `json:"definition"`
}

type argumentJSON struct {
	Description string `json:"description"`
	Required    bool   `json:"is_required"`
	Array       bool   `json:"is_array"`
}

type optionJSON struct {
	Shortcut      string          `json:"shortcut"`
	Description   string          `json:"description"`
	Default       json.RawMessage `json:"default"`
	AcceptValue   bool            `json:"accept_value"`
	ValueRequired bool            `json:"is_value_required"`
	Multiple      bool            `json:"is_multiple"`
}

func DecodeList(data []byte) ([]Command, error) {
	var list listJSON
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf(errDecodeList, err)
	}
	commands := make([]Command, 0, len(list.Commands))
	for i := range list.Commands {
		c, err := list.Commands[i].command()
		if err != nil {
			return nil, fmt.Errorf(errDecodeCommand, list.Commands[i].Name, err)
		}
		commands = append(commands, c)
	}
	return commands, nil
}

func (c *commandJSON) command() (Command, error) {
	aliases, err := aliasesFromUsage(c.Usage)
	if err != nil {
		return Command{}, err
	}
	cmd := Command{
		Name:        Clean(c.Name),
		Description: Clean(c.Description),
		Hidden:      c.Hidden,
		Aliases:     aliases,
	}
	err = eachMember(c.Definition.Arguments, func(key string, raw json.RawMessage) error {
		var a argumentJSON
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		cmd.Arguments = append(cmd.Arguments, Argument{
			Name:        Clean(key),
			Description: Clean(a.Description),
			Required:    a.Required,
			Array:       a.Array,
		})
		return nil
	})
	if err != nil {
		return cmd, fmt.Errorf(errDecodeArguments, err)
	}
	err = eachMember(c.Definition.Options, func(key string, raw json.RawMessage) error {
		var o optionJSON
		if err := json.Unmarshal(raw, &o); err != nil {
			return err
		}
		cmd.Options = append(cmd.Options, Option{
			Name:          Clean(key),
			Shortcuts:     SplitShortcuts(Clean(o.Shortcut)),
			Description:   Clean(o.Description),
			Default:       displayDefault(o.Default),
			AcceptValue:   o.AcceptValue,
			ValueRequired: o.ValueRequired,
			Multiple:      o.Multiple,
		})
		return nil
	})
	if err != nil {
		return cmd, fmt.Errorf(errDecodeOptions, err)
	}
	return cmd, nil
}

func aliasesFromUsage(usage []string) ([]string, error) {
	var aliases []string
	for i, u := range usage {
		if i == 0 || u == token.TextNone || strings.Contains(u, usageSeparator) {
			continue
		}
		if strings.Contains(u, listSeparator) {
			return nil, fmt.Errorf(errAliasSeparator, u, listSeparator)
		}
		aliases = append(aliases, Clean(u))
	}
	return aliases, nil
}

func eachMember(raw json.RawMessage, visit func(key string, value json.RawMessage) error) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == jsonNull {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil {
		return err
	}
	switch open {
	case json.Delim(token.CharLeftBracket):
		if dec.More() {
			return errNotObject
		}
		return nil
	case json.Delim(token.CharLeftBrace):
	default:
		return errNotObject
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := tok.(string)
		if !ok {
			return errNotObject
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return err
		}
		if err := visit(key, value); err != nil {
			return err
		}
	}
	return nil
}

func displayDefault(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return token.TextNone
	}
	switch raw[0] {
	case token.CharDoubleQuote:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return token.TextNone
		}
		return Clean(s)
	case token.CharLeftBracket, token.CharLeftBrace:
		return token.TextNone
	}
	switch string(raw) {
	case jsonNull, jsonFalse:
		return token.TextNone
	case jsonTrue:
		return jsonTrue
	}
	return string(raw)
}

func SplitShortcuts(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, shortcutSeparator) {
		part = strings.TrimLeft(strings.TrimSpace(part), ShortcutPrefix)
		if part != token.TextNone {
			out = append(out, part)
		}
	}
	return out
}

var cleaner = strings.NewReplacer(token.TextNewline, cleanSpace, cleanTab, cleanSpace, cleanCarriageReturn, cleanSpace)

func Clean(s string) string {
	if !strings.ContainsAny(s, cleanControls) {
		return s
	}
	return cleaner.Replace(s)
}
