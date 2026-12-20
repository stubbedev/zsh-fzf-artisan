package cache

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/stubbedev/phpkit/token"
)

const (
	varintMore = 0x80
	varintBits = 0x7f
	varintStep = 7
	varintMax  = 64

	textTruncated = "truncated record"
	errTrailing   = "%d bytes after the last field"
	errRange      = "value %d outside [0, %d)"
)

var errTruncated = errors.New(textTruncated)

type Encoder struct{ b []byte }

func (e *Encoder) Int(n int) { e.Int64(int64(n)) }

func (e *Encoder) Int64(n int64) { e.b = binary.AppendVarint(e.b, n) }

func (e *Encoder) Uint64(n uint64) { e.b = binary.AppendUvarint(e.b, n) }

func (e *Encoder) Bool(b bool) {
	if b {
		e.Int(1)
		return
	}
	e.Int(0)
}

func (e *Encoder) String(s string) {
	e.Int(len(s))
	e.b = append(e.b, s...)
}

func (e *Encoder) Strings(list []string) {
	e.Int(len(list))
	for _, s := range list {
		e.String(s)
	}
}

func (e *Encoder) Settings(list []Setting) {
	e.Int(len(list))
	for _, s := range list {
		e.String(s.Name)
		e.String(s.Value)
	}
}

func (e *Encoder) Bytes() []byte { return e.b }

func (e *Encoder) Reset() { e.b = e.b[:0] }

type Decoder struct {
	s   string
	at  int
	err error
}

func NewDecoder(s string) *Decoder { return &Decoder{s: s} }

func (d *Decoder) Uint64() uint64 {
	var x uint64
	for shift := 0; shift < varintMax; shift += varintStep {
		if d.err != nil || d.at >= len(d.s) {
			d.err = errTruncated
			return 0
		}
		c := d.s[d.at]
		d.at++
		x |= uint64(c&varintBits) << shift
		if c < varintMore {
			return x
		}
	}
	d.err = errTruncated
	return 0
}

func (d *Decoder) Int64() int64 {
	u := d.Uint64()
	x := int64(u >> 1)
	if u&1 != 0 {
		x = ^x
	}
	return x
}

func (d *Decoder) Int() int { return d.below(math.MaxInt) }

func (d *Decoder) Len() int {
	n := d.Int()
	if n > len(d.s)-d.at {
		d.err = errTruncated
		return 0
	}
	return n
}

func (d *Decoder) Index(n int) int { return d.below(n) }

func (d *Decoder) below(limit int) int {
	v := d.Int64()
	if d.err != nil {
		return 0
	}
	if v < 0 || v >= int64(limit) {
		d.err = fmt.Errorf(errRange, v, limit)
		return 0
	}
	return int(v)
}

func (d *Decoder) Bool() bool { return d.Int64() != 0 }

func (d *Decoder) String() string {
	n := d.Len()
	if d.err != nil {
		return token.TextNone
	}
	s := d.s[d.at : d.at+n]
	d.at += n
	return s
}

func (d *Decoder) Strings() []string {
	n := d.Len()
	if n == 0 {
		return nil
	}
	out := make([]string, 0, n)
	for range n {
		out = append(out, d.String())
	}
	return out
}

func (d *Decoder) Settings() []Setting {
	n := d.Len()
	if n == 0 {
		return nil
	}
	out := make([]Setting, 0, n)
	for range n {
		out = append(out, Setting{Name: d.String(), Value: d.String()})
	}
	return out
}

func (d *Decoder) End() error {
	if d.err == nil && d.at != len(d.s) {
		return fmt.Errorf(errTrailing, len(d.s)-d.at)
	}
	return d.err
}
