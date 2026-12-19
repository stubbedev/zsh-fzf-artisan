package extract

import (
	"bytes"
	"slices"
)

const (
	sourceField  = '\t'
	sourceRecord = '\n'
)

func EncodeSources(sources map[string][]Source) []byte {
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	slices.Sort(names)
	var b []byte
	for _, name := range names {
		for _, src := range sources[name] {
			b = append(b, name...)
			b = append(b, sourceField)
			b = append(b, src.Path...)
			b = append(b, sourceField)
			b = append(b, src.Command...)
			b = append(b, sourceRecord)
		}
	}
	return b
}

func DecodeSources(data []byte) map[string][]Source {
	out := map[string][]Source{}
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{sourceRecord})
		data = rest
		name, after, ok := bytes.Cut(line, []byte{sourceField})
		if !ok {
			continue
		}
		path, command, _ := bytes.Cut(after, []byte{sourceField})
		out[string(name)] = append(out[string(name)], Source{Path: string(path), Command: string(command)})
	}
	return out
}
