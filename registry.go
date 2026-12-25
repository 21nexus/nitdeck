package main

// Registry access.

func regStr(root uint32, path, value string) string {
	b := make([]uint16, 1024)
	n := uint32(len(b) * 2)
	if call(advapi32, "RegGetValueW", root, wp(path), wp(value), 2, 0, p(&b[0]), p(&n)) != 0 {
		return ""
	}
	return narrow(b)
}

// regList reads a single or multi line text value as a list.
func regList(root uint32, path, value string) []string {
	b := make([]uint16, 2048)
	n := uint32(len(b) * 2)
	if call(advapi32, "RegGetValueW", root, wp(path), wp(value), 0x22, 0, p(&b[0]), p(&n)) != 0 {
		return nil
	}
	return multiSZ(b)
}
func regDword(root uint32, path, value string) (uint32, bool) {
	v, n := uint32(0), uint32(4)
	if call(advapi32, "RegGetValueW", root, wp(path), wp(value), 0x10, 0, p(&v), p(&n)) != 0 {
		return 0, false
	}
	return v, true
}
func regSubkeys(root uint32, path string) []string {
	var h uintptr
	if call(advapi32, "RegOpenKeyExW", root, wp(path), 0, 0x20019, p(&h)) != 0 || h == 0 {
		return nil
	}
	defer call(advapi32, "RegCloseKey", h)
	var out []string
	buf := make([]uint16, 256)
	for i := 0; i < 2048; i++ {
		n := uint32(len(buf))
		if call(advapi32, "RegEnumKeyExW", h, uint32(i), p(&buf[0]), p(&n), 0, 0, 0, 0) != 0 {
			break
		}
		out = append(out, narrow(buf[:n]))
	}
	return out
}
