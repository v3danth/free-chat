package wire

// Wire types, the low three bits of a tag.
const (
	typeVarint = 0
	typeBytes  = 2
)

// AppendVarint appends v seven bits at a time, lowest first.
func AppendVarint(buf []byte, v uint64) []byte {
	for v >= 0x80 {
		buf = append(buf, byte(v)|0x80)
		v >>= 7
	}
	return append(buf, byte(v))
}

// AppendUint appends field num as a varint, zero included: the caller
// leaves an empty value out.
func AppendUint(buf []byte, num int, v uint64) []byte {
	return AppendVarint(AppendVarint(buf, uint64(num)<<3|typeVarint), v)
}

// AppendInt appends field num as a zigzag varint, so a small negative
// number stays small.
func AppendInt(buf []byte, num int, v int64) []byte {
	return AppendUint(buf, num, uint64(v<<1)^uint64(v>>63))
}

// AppendBool appends field num as true.
func AppendBool(buf []byte, num int) []byte {
	return append(AppendVarint(buf, uint64(num)<<3|typeVarint), 1)
}

// AppendString appends field num as text.
func AppendString(buf []byte, num int, s string) []byte {
	buf = AppendVarint(AppendVarint(buf, uint64(num)<<3|typeBytes), uint64(len(s)))
	return append(buf, s...)
}

// AppendBytes appends field num as bytes that are already encoded: a
// message built earlier, or a packed list.
func AppendBytes(buf []byte, num int, body []byte) []byte {
	buf = AppendVarint(AppendVarint(buf, uint64(num)<<3|typeBytes), uint64(len(body)))
	return append(buf, body...)
}

// AppendPacked appends field num as a packed list of varints. An empty
// list is still written, as a field of no bytes, for the lists whose
// presence means something (RoomPeople.ids).
func AppendPacked(buf []byte, num int, vs []uint64) []byte {
	size := 0
	for _, v := range vs {
		size += VarintLen(v)
	}
	buf = AppendVarint(AppendVarint(buf, uint64(num)<<3|typeBytes), uint64(size))
	for _, v := range vs {
		buf = AppendVarint(buf, v)
	}
	return buf
}

// VarintLen is how many bytes v takes as a varint.
func VarintLen(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

// Open starts field num whose length is not known yet, and returns where
// its body begins. Close finishes it. Between the two the caller appends
// the body straight into buf, so a nested message is written once, with
// no buffer of its own.
func Open(buf []byte, num int) (opened []byte, start int) {
	buf = append(AppendVarint(buf, uint64(num)<<3|typeBytes), 0)
	return buf, len(buf)
}

// Close writes the length of the body that began at start. One byte was
// kept for it; a body of 128 bytes or more needs more, so it moves up.
func Close(buf []byte, start int) []byte {
	size := len(buf) - start
	if size < 0x80 {
		buf[start-1] = byte(size)
		return buf
	}
	extra := VarintLen(uint64(size)) - 1
	for range extra {
		buf = append(buf, 0)
	}
	copy(buf[start+extra:], buf[start:start+size])
	AppendVarint(buf[:start-1], uint64(size))
	return buf
}
