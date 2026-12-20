package php

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

//go:embed runtime.php
var runtimeScript []byte

type Want uint8

const (
	WantValues Want = 1 << iota
	WantMigrations
)

const (
	argValues     = "--values"
	argMigrations = "--migrations"
	argSkip       = "--skip="

	recordCommand   = "command"
	recordLive      = "live"
	recordMigration = "migration"
	recordError     = "error"
	recordDone      = "done"
	MigrationsScope = "migrations"
	scriptScope     = "runtime script"

	statusRan     = "ran"
	statusPending = "pending"
	statusSkipped = "skipped"
	descRan       = "ran, batch "

	maxAttempts    = 3
	AttemptTimeout = 30 * time.Second

	field         = string(rune(snapshot.FieldSeparator))
	record        = string(rune(snapshot.RecordSeparator))
	problemMarker = string(rune(token.CharBang))
	liveMarker    = string(rune(token.CharQuestion))
	problemFormat = "%s: %s"

	errEndedEarly = "output ended before the script finished"
	errLine       = "reading line %q: %w"
	errFields     = "%d fields, want %d"
	errTag        = "unknown record %q"
	errStatus     = "unknown migration status %q"
	errGaveUp     = "gave up after %d attempts"
	errBoot       = "booting the application: %w"
)

var ErrEndedEarly = errors.New(errEndedEarly)

type Runtime struct {
	Values     []byte
	Migrations []byte
}

type commandRef struct {
	command string
	ref     console.Ref
}

func (r commandRef) compare(o commandRef) int {
	return cmp.Or(cmp.Compare(r.command, o.command), cmp.Compare(r.ref.Kind, o.ref.Kind), cmp.Compare(r.ref.Name, o.ref.Name))
}

func (r commandRef) encodable() bool {
	return !strings.ContainsAny(r.command+r.ref.Name, snapshot.FieldBreaks)
}

type valueSet struct {
	commandRef
	values []complete.Candidate
}

type migration struct {
	name        string
	description string
}

type collector struct {
	values     []valueSet
	live       []commandRef
	migrations []migration
	problems   [2][]string
	started    []string
	done       bool
}

const (
	valuesProblems = iota
	migrationProblems
)

func Collect(ctx context.Context, r Runner, p project.Project, want Want) Runtime {
	var c collector
	var skip []string
	for attempt := 1; want != 0; attempt++ {
		if attempt > maxAttempts {
			c.fail(want, fmt.Errorf(errGaveUp, maxAttempts))
			break
		}
		actx, cancel := context.WithTimeout(ctx, AttemptTimeout)
		out, err := r.Script(actx, p, runtimeScript, want.args(skip)...)
		cancel()
		c.started = c.started[:0]
		c.done = false
		if readErr := c.read(out); readErr != nil {
			c.fail(want, errors.Join(readErr, err))
			break
		}
		if c.done {
			break
		}
		if err == nil {
			err = ErrEndedEarly
		}
		if len(c.started) == 0 {
			c.fail(want, fmt.Errorf(errBoot, err))
			break
		}
		culprit := c.started[len(c.started)-1]
		if culprit == MigrationsScope {
			c.problem(migrationProblems, culprit, err)
			break
		}
		c.problem(valuesProblems, culprit, err)
		skip = append(skip, c.started...)
	}
	return c.runtime(want)
}

func (w Want) args(skip []string) []string {
	var args []string
	if w&WantValues != 0 {
		args = append(args, argValues)
	}
	if w&WantMigrations != 0 {
		args = append(args, argMigrations)
	}
	for _, name := range skip {
		args = append(args, argSkip+name)
	}
	return args
}

func (c *collector) fail(want Want, err error) {
	if want&WantValues != 0 {
		c.problem(valuesProblems, scriptScope, err)
	}
	if want&WantMigrations != 0 {
		c.problem(migrationProblems, scriptScope, err)
	}
}

func (c *collector) problem(section int, scope string, err error) {
	c.problems[section] = append(c.problems[section], fmt.Sprintf(problemFormat, scope, err))
}

func (c *collector) read(out []byte) error {
	for len(out) > 0 {
		line, rest, _ := bytes.Cut(out, []byte(record))
		out = rest
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err := c.line(line); err != nil {
			return fmt.Errorf(errLine, line, err)
		}
	}
	return nil
}

func (c *collector) line(line []byte) error {
	var rec []json.RawMessage
	if err := json.Unmarshal(line, &rec); err != nil {
		return err
	}
	var tag string
	if len(rec) == 0 {
		return fmt.Errorf(errFields, 0, 1)
	}
	if err := json.Unmarshal(rec[0], &tag); err != nil {
		return err
	}
	if kind, ok := console.ParseKind(tag); ok {
		var set valueSet
		var pairs [][2]string
		if err := decode(rec[1:], &set.command, &set.ref.Name, &pairs); err != nil {
			return err
		}
		set.ref.Kind = kind
		for _, pair := range pairs {
			set.values = appendSuggestion(set.values, pair[0], pair[1])
		}
		c.values = append(c.values, set)
		return nil
	}
	switch tag {
	case recordLive:
		var r commandRef
		var kindTag string
		if err := decode(rec[1:], &kindTag, &r.command, &r.ref.Name); err != nil {
			return err
		}
		kind, ok := console.ParseKind(kindTag)
		if !ok {
			return fmt.Errorf(errTag, kindTag)
		}
		r.ref.Kind = kind
		c.live = append(c.live, r)
	case recordCommand:
		var name string
		if err := decode(rec[1:], &name); err != nil {
			return err
		}
		c.started = append(c.started, name)
	case recordMigration:
		var m migration
		var status string
		var batch int
		if err := decode(rec[1:], &m.name, &status, &batch); err != nil {
			return err
		}
		switch status {
		case statusRan:
			m.description = descRan + strconv.Itoa(batch)
		case statusPending, statusSkipped:
			m.description = status
		default:
			return fmt.Errorf(errStatus, status)
		}
		c.migrations = append(c.migrations, m)
	case recordError:
		var scope, message string
		if err := decode(rec[1:], &scope, &message); err != nil {
			return err
		}
		section := valuesProblems
		if scope == MigrationsScope {
			section = migrationProblems
		}
		c.problem(section, scope, errors.New(message))
	case recordDone:
		c.done = true
	default:
		return fmt.Errorf(errTag, tag)
	}
	return nil
}

func decode(fields []json.RawMessage, into ...any) error {
	if len(fields) != len(into) {
		return fmt.Errorf(errFields, len(fields)+1, len(into)+1)
	}
	for i, target := range into {
		if err := json.Unmarshal(fields[i], target); err != nil {
			return err
		}
	}
	return nil
}

func (c *collector) runtime(want Want) Runtime {
	var rt Runtime
	if want&WantValues != 0 {
		rt.Values = c.encodeValues()
	}
	if want&WantMigrations != 0 {
		rt.Migrations = c.encodeMigrations()
	}
	return rt
}

func (c *collector) encodeValues() []byte {
	slices.SortStableFunc(c.values, func(a, b valueSet) int { return a.compare(b.commandRef) })
	slices.SortFunc(c.live, commandRef.compare)
	b := appendProblems(nil, c.problems[valuesProblems])
	for _, r := range slices.Compact(c.live) {
		if r.encodable() {
			b = appendRecord(b, r.liveRecord()...)
		}
	}
	for _, set := range c.values {
		if !set.encodable() {
			continue
		}
		for _, v := range set.values {
			b = appendRecord(b, set.command, set.ref.Kind.String(), set.ref.Name, v.Value, v.Description)
		}
	}
	return b
}

func (c *collector) encodeMigrations() []byte {
	b := appendProblems(nil, c.problems[migrationProblems])
	for _, m := range c.migrations {
		if !strings.ContainsAny(m.name, snapshot.FieldBreaks) {
			b = appendRecord(b, m.name, m.description)
		}
	}
	return b
}

func (r commandRef) liveRecord() []string {
	return []string{liveMarker, r.command, r.ref.Kind.String(), r.ref.Name}
}

func appendProblems(b []byte, problems []string) []byte {
	for _, p := range problems {
		b = appendRecord(b, problemMarker, strings.Map(flatten, p))
	}
	return b
}

func flatten(r rune) rune {
	if strings.ContainsRune(snapshot.FieldBreaks, r) {
		return token.CharSpace
	}
	return r
}

func appendRecord(b []byte, fields ...string) []byte {
	for i, f := range fields {
		if i == len(fields)-1 && f == token.TextNone {
			break
		}
		if i > 0 {
			b = append(b, field...)
		}
		b = append(b, f...)
	}
	return append(b, record...)
}

func LookupValues(data []byte, command string, ref console.Ref) []complete.Candidate {
	var out []complete.Candidate
	prefix := []byte(command + field + ref.Kind.String() + field + ref.Name + field)
	for {
		i := bytes.Index(data, prefix)
		if i < 0 {
			return out
		}
		if i > 0 && data[i-1] != record[0] {
			data = data[i+1:]
			continue
		}
		line, after, _ := bytes.Cut(data[i+len(prefix):], []byte(record))
		value, description, _ := bytes.Cut(line, []byte(field))
		out = append(out, complete.Candidate{Value: string(value), Description: string(description)})
		data = after
	}
}

func Live(data []byte, command string, ref console.Ref) bool {
	rec := appendRecord(nil, commandRef{command, ref}.liveRecord()...)
	return bytes.HasPrefix(data, rec) || bytes.Contains(data, append([]byte(record), rec...))
}

func MigrationStatuses(data []byte) map[string]string {
	statuses := map[string]string{}
	for line := range snapshot.Records(data) {
		name, description, _ := bytes.Cut(line, []byte(field))
		if string(name) != problemMarker {
			statuses[string(name)] = string(description)
		}
	}
	return statuses
}

func Problems(data []byte) []string {
	var out []string
	prefix := []byte(problemMarker + field)
	for line := range snapshot.Records(data) {
		if problem, ok := bytes.CutPrefix(line, prefix); ok {
			out = append(out, string(problem))
		}
	}
	return out
}

func Count(data []byte) int {
	n := 0
	problem, live := []byte(problemMarker+field), []byte(liveMarker+field)
	for line := range snapshot.Records(data) {
		if !bytes.HasPrefix(line, problem) && !bytes.HasPrefix(line, live) {
			n++
		}
	}
	return n
}
