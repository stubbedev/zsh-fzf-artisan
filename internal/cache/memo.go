package cache

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"maps"
	"os"
	"slices"
	"time"
)

const (
	memoMagic    = "artisan-memo"
	memoVersion  = 2
	checksumSize = 4
	RacyWindow   = 2 * time.Second

	textMagic    = "not a memo file"
	textChecksum = "checksum mismatch"
	errVersion   = "memo format %d, want %d"
	errMemo      = "reading memo %s: %w"
	errCorrupt   = "reading memo %s: %w: %w"
	textCorrupt  = "corrupt, rebuilding it"
)

var (
	ErrCorrupt  = errors.New(textCorrupt)
	errMagic    = errors.New(textMagic)
	errChecksum = errors.New(textChecksum)
	checksums   = crc32.MakeTable(crc32.Castagnoli)
)

type MemoTable uint8

type Dep struct {
	Path  string
	Stamp Stamp
}

type Setting struct {
	Name  string
	Value string
}

type Context struct {
	Files []string
	Env   []Setting
}

type memoRecord struct {
	deps []int
	data string
}

type memoFile struct {
	strings  []string
	stamps   []Stamp
	context  []int
	env      []Setting
	tables   []map[string]memoRecord
	complete bool
}

type pendingRecord struct {
	key  int
	deps []int
	data string
}

type Memo struct {
	settled          int64
	prev             memoFile
	index            map[string]int
	strs             []string
	stamps           []Stamp
	stamped          []bool
	clashed          []bool
	context          []int
	env              []Setting
	tables           [][]pendingRecord
	unsettledContext bool
	partial          bool
}

func NewMemo(start time.Time, context Context) *Memo {
	m := &Memo{settled: start.Add(-RacyWindow).UnixNano(), index: map[string]int{}, env: context.Env}
	for _, path := range context.Files {
		d := Dep{path, StampOf(path)}
		m.unsettledContext = m.unsettledContext || !m.isSettled(d.Stamp)
		m.context = append(m.context, m.dep(d))
	}
	return m
}

func OpenMemo(path string, start time.Time, context Context) (*Memo, error) {
	m := NewMemo(start, context)
	prev, found, err := readMemo(path)
	if found && prev.contextIs(m.contextDeps(), m.env) {
		m.prev = prev
	}
	return m, err
}

func (m *Memo) Fresh(stamp func(path string) Stamp) bool {
	if !m.prev.complete {
		return false
	}
	checked := make([]bool, len(m.prev.strings))
	for _, table := range m.prev.tables {
		for _, r := range table {
			for _, d := range r.deps {
				if checked[d] {
					continue
				}
				if stamp(m.prev.strings[d]) != m.prev.stamps[d] {
					return false
				}
				checked[d] = true
			}
		}
	}
	return true
}

func readMemo(path string) (memoFile, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return memoFile{}, false, nil
	}
	if err != nil {
		return memoFile{}, false, fmt.Errorf(errMemo, path, err)
	}
	f, err := decodeMemo(data)
	if err != nil {
		return memoFile{}, false, fmt.Errorf(errCorrupt, path, ErrCorrupt, err)
	}
	return f, true, nil
}

func (m *Memo) isSettled(s Stamp) bool { return s.ModTime < m.settled }

func (m *Memo) allSettled(deps []Dep) bool {
	for _, d := range deps {
		if !m.isSettled(d.Stamp) {
			return false
		}
	}
	return true
}

func (m *Memo) contextDeps() []Dep {
	out := make([]Dep, len(m.context))
	for i, d := range m.context {
		out[i] = Dep{m.strs[d], m.stamps[d]}
	}
	return out
}

func (f memoFile) contextIs(context []Dep, env []Setting) bool {
	if len(f.context) != len(context) || !slices.Equal(f.env, env) {
		return false
	}
	for i, d := range f.context {
		if f.strings[d] != context[i].Path || f.stamps[d] != context[i].Stamp {
			return false
		}
	}
	return true
}

type MemoEntry struct {
	file *memoFile
	rec  memoRecord
}

func (m *Memo) Lookup(t MemoTable, key string) (MemoEntry, bool) {
	if int(t) >= len(m.prev.tables) {
		return MemoEntry{}, false
	}
	r, ok := m.prev.tables[t][key]
	return MemoEntry{&m.prev, r}, ok
}

func (e MemoEntry) Data() string { return e.rec.data }

func (e MemoEntry) Fresh(stamp func(path string) Stamp) bool {
	for _, d := range e.rec.deps {
		if stamp(e.file.strings[d]) != e.file.stamps[d] {
			return false
		}
	}
	return true
}

func (e MemoEntry) Deps() []Dep {
	out := make([]Dep, len(e.rec.deps))
	for i, d := range e.rec.deps {
		out[i] = Dep{e.file.strings[d], e.file.stamps[d]}
	}
	return out
}

func (m *Memo) Add(t MemoTable, key string, deps []Dep, data string) {
	if m.unsettledContext || !m.allSettled(deps) {
		m.partial = true
		return
	}
	r := pendingRecord{key: m.intern(key), deps: make([]int, len(deps)), data: data}
	for i, d := range deps {
		r.deps[i] = m.dep(d)
	}
	for int(t) >= len(m.tables) {
		m.tables = append(m.tables, nil)
	}
	m.tables[t] = append(m.tables[t], r)
}

func (m *Memo) KeepUnvisited(t MemoTable, stamp func(path string) Stamp) {
	if int(t) >= len(m.prev.tables) {
		return
	}
	visited := map[string]bool{}
	if int(t) < len(m.tables) {
		for _, r := range m.tables[t] {
			visited[m.strs[r.key]] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m.prev.tables[t])) {
		e := MemoEntry{&m.prev, m.prev.tables[t][key]}
		if !visited[key] && e.Fresh(stamp) {
			m.Add(t, key, e.Deps(), e.Data())
		}
	}
}

func (m *Memo) intern(s string) int {
	if i, ok := m.index[s]; ok {
		return i
	}
	if m.index == nil {
		m.index = map[string]int{}
	}
	i := len(m.strs)
	m.index[s] = i
	m.strs = append(m.strs, s)
	m.stamps = append(m.stamps, Stamp{})
	m.stamped = append(m.stamped, false)
	m.clashed = append(m.clashed, false)
	return i
}

func (m *Memo) dep(d Dep) int {
	i := m.intern(d.Path)
	switch {
	case !m.stamped[i]:
		m.stamps[i], m.stamped[i] = d.Stamp, true
	case m.stamps[i] != d.Stamp:
		m.clashed[i] = true
	}
	return i
}

func (m *Memo) clashes(r pendingRecord) bool {
	for _, d := range r.deps {
		if m.clashed[d] {
			return true
		}
	}
	return false
}

func (m *Memo) Encode() []byte {
	e := Encoder{make([]byte, 0, m.encodedSize())}
	e.b = append(e.b, memoMagic...)
	e.Int(memoVersion)
	complete := !m.partial
	kept := make([][]pendingRecord, len(m.tables))
	for t, records := range m.tables {
		for _, r := range records {
			if m.clashes(r) {
				complete = false
				continue
			}
			kept[t] = append(kept[t], r)
		}
	}
	e.Bool(complete)
	e.Int(len(m.strs))
	for i, s := range m.strs {
		e.String(s)
		e.Int64(m.stamps[i].ModTime)
		e.Int64(m.stamps[i].Size)
		e.Uint64(m.stamps[i].Inode)
	}
	e.Int(len(m.context))
	for _, d := range m.context {
		e.Int(d)
	}
	e.Int(len(m.env))
	for _, s := range m.env {
		e.String(s.Name)
		e.String(s.Value)
	}
	e.Int(len(kept))
	for _, records := range kept {
		e.Int(len(records))
		for _, r := range records {
			e.Int(r.key)
			e.Int(len(r.deps))
			for _, d := range r.deps {
				e.Int(d)
			}
			e.String(r.data)
		}
	}
	return binary.LittleEndian.AppendUint32(e.b, crc32.Checksum(e.b, checksums))
}

func (m *Memo) encodedSize() int {
	size := len(memoMagic) + checksumSize + (len(m.context)+len(m.tables)+5)*binary.MaxVarintLen64
	for _, s := range m.env {
		size += len(s.Name) + len(s.Value) + 2*binary.MaxVarintLen64
	}
	for _, str := range m.strs {
		size += len(str) + 4*binary.MaxVarintLen64
	}
	for _, records := range m.tables {
		for _, r := range records {
			size += len(r.data) + (len(r.deps)+3)*binary.MaxVarintLen64
		}
	}
	return size
}

func decodeMemo(data []byte) (memoFile, error) {
	if len(data) < len(memoMagic)+checksumSize || string(data[:len(memoMagic)]) != memoMagic {
		return memoFile{}, errMagic
	}
	body := data[:len(data)-checksumSize]
	if crc32.Checksum(body, checksums) != binary.LittleEndian.Uint32(data[len(body):]) {
		return memoFile{}, errChecksum
	}
	return parseMemo(string(body[len(memoMagic):]))
}

func parseMemo(body string) (memoFile, error) {
	d := NewDecoder(body)
	if v := d.Int(); d.err == nil && v != memoVersion {
		return memoFile{}, fmt.Errorf(errVersion, v, memoVersion)
	}
	f := memoFile{complete: d.Bool()}
	n := d.Len()
	f.strings, f.stamps = make([]string, n), make([]Stamp, n)
	for i := range n {
		f.strings[i] = d.String()
		f.stamps[i] = Stamp{ModTime: d.Int64(), Size: d.Int64(), Inode: d.Uint64()}
	}
	f.context = d.indices(d.Len(), n)
	f.env = make([]Setting, d.Len())
	for i := range f.env {
		f.env[i] = Setting{Name: d.String(), Value: d.String()}
	}
	f.tables = make([]map[string]memoRecord, d.Len())
	for t := range f.tables {
		records := d.Len()
		f.tables[t] = make(map[string]memoRecord, records)
		for range records {
			key := d.Index(n)
			deps := d.indices(d.Len(), n)
			data := d.String()
			if d.err != nil {
				break
			}
			f.tables[t][f.strings[key]] = memoRecord{deps: deps, data: data}
		}
	}
	return f, d.End()
}

func (d *Decoder) indices(count, n int) []int {
	out := make([]int, 0, count)
	for range count {
		out = append(out, d.Index(n))
	}
	return out
}
