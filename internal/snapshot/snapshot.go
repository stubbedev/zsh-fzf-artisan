package snapshot

import (
	"bytes"
	"errors"
	"fmt"
	"iter"
	"strconv"

	"github.com/stubbedev/phpkit/token"
)

type Origin uint8

const (
	OriginProvisional Origin = iota
	OriginStatic
	OriginPHP
)

const (
	originProvisionalName = "static, php not tried yet"
	originStaticName      = "static, php failed"
	originPHPName         = "php"
)

var originNames = [...]string{OriginProvisional: originProvisionalName, OriginStatic: originStaticName, OriginPHP: originPHPName}

func (o Origin) String() string { return originNames[o] }

func originOf(n int64) (Origin, bool) {
	for o := range Origin(len(originNames)) {
		if int64(o) == n {
			return o, true
		}
	}
	return 0, false
}

const (
	FieldSeparator  = token.CharTab
	RecordSeparator = token.CharNewline
	FieldBreaks     = string(rune(FieldSeparator)) + string(rune(RecordSeparator)) + string(rune(token.CharCarriageReturn))
)

const (
	magicPrefix = "artisan-comp-snapshot-"
	magic       = magicPrefix + "6"
	stamps      = 5
	sections    = 9
	fieldsLen   = 1 + 1 + stamps + sections

	headerSeparator = token.CharSpace
	headerEnd       = token.CharNewline

	errField    = "%w: %w"
	errCorrupt  = "corrupt snapshot"
	errOutdated = "%w: written by another version"
)

var (
	ErrCorrupt  = errors.New(errCorrupt)
	ErrOutdated = fmt.Errorf(errOutdated, ErrCorrupt)
)

type Snapshot struct {
	Origin       Origin
	DefsAt       int64
	ValuesAt     int64
	CatalogAt    int64
	RuntimeAt    int64
	MigrationsAt int64
	Commands     []byte
	Defs         []byte
	Values       []byte
	Catalog      []byte
	Runtime      []byte
	Migrations   []byte
	Globals      []byte
	ConsoleDirs  []byte
	Env          []byte
}

func (s *Snapshot) HasDefs() bool       { return s.DefsAt != 0 }
func (s *Snapshot) HasValues() bool     { return s.ValuesAt != 0 }
func (s *Snapshot) HasCatalog() bool    { return s.CatalogAt != 0 }
func (s *Snapshot) HasRuntime() bool    { return s.RuntimeAt != 0 }
func (s *Snapshot) HasMigrations() bool { return s.MigrationsAt != 0 }

func (s *Snapshot) Encode() []byte {
	parts := [sections][]byte{s.Commands, s.Defs, s.Values, s.Catalog, s.Runtime, s.Migrations, s.Globals, s.ConsoleDirs, s.Env}
	var b bytes.Buffer
	size := len(magic) + 128
	for _, p := range parts {
		size += len(p)
	}
	b.Grow(size)
	b.WriteString(magic)
	for _, n := range [1 + stamps]int64{int64(s.Origin), s.DefsAt, s.ValuesAt, s.CatalogAt, s.RuntimeAt, s.MigrationsAt} {
		b.WriteByte(headerSeparator)
		b.WriteString(strconv.FormatInt(n, 10))
	}
	for _, p := range parts {
		b.WriteByte(headerSeparator)
		b.WriteString(strconv.Itoa(len(p)))
	}
	b.WriteByte(headerEnd)
	for _, p := range parts {
		b.Write(p)
	}
	return b.Bytes()
}

func Decode(data []byte) (Snapshot, error) {
	header, body, ok := bytes.Cut(data, []byte{headerEnd})
	if !ok {
		return Snapshot{}, ErrCorrupt
	}
	fields := bytes.Fields(header)
	if len(fields) > 0 && string(fields[0]) != magic && bytes.HasPrefix(fields[0], []byte(magicPrefix)) {
		return Snapshot{}, ErrOutdated
	}
	if len(fields) != fieldsLen || string(fields[0]) != magic {
		return Snapshot{}, ErrCorrupt
	}
	var nums [fieldsLen - 1]int64
	for i, f := range fields[1:] {
		n, err := strconv.ParseInt(string(f), 10, 64)
		if err != nil {
			return Snapshot{}, fmt.Errorf(errField, ErrCorrupt, err)
		}
		if n < 0 {
			return Snapshot{}, ErrCorrupt
		}
		nums[i] = n
	}
	var parts [sections][]byte
	for i := range parts {
		n := nums[1+stamps+i]
		if int64(len(body)) < n {
			return Snapshot{}, ErrCorrupt
		}
		parts[i], body = body[:n:n], body[n:]
	}
	if len(body) != 0 {
		return Snapshot{}, ErrCorrupt
	}
	origin, ok := originOf(nums[0])
	if !ok {
		return Snapshot{}, ErrCorrupt
	}
	return Snapshot{
		Origin: origin, DefsAt: nums[1], ValuesAt: nums[2], CatalogAt: nums[3], RuntimeAt: nums[4], MigrationsAt: nums[5],
		Commands: parts[0], Defs: parts[1], Values: parts[2], Catalog: parts[3], Runtime: parts[4], Migrations: parts[5], Globals: parts[6], ConsoleDirs: parts[7], Env: parts[8],
	}, nil
}

func Records(data []byte) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		for len(data) > 0 {
			record, rest, _ := bytes.Cut(data, []byte{RecordSeparator})
			data = rest
			if len(record) > 0 && !yield(record) {
				return
			}
		}
	}
}
