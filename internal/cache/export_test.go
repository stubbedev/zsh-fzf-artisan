package cache

func ParseMemo(body string) error {
	_, err := parseMemo(body)
	return err
}

func MemoBody(m *Memo) string {
	data := m.Encode()
	return string(data[len(memoMagic) : len(data)-checksumSize])
}
