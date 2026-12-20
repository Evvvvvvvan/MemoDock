package zstd

import "encoding/binary"

// AppendRawFrame 用原始块保存一段独立日志。128 KiB 窗口使解码端不必分配整段历史的内存。
func AppendRawFrame(dst, raw []byte) []byte {
	dst = append(dst, 0x28, 0xb5, 0x2f, 0xfd, 0x84, 0x38)
	dst = binary.LittleEndian.AppendUint32(dst, uint32(len(raw)))
	var sum xxhash64
	sum.reset()
	sum.update(raw)
	for {
		n := min(len(raw), 128<<10)
		h := n << 3
		if n == len(raw) {
			h++
		}
		dst = append(dst, byte(h), byte(h>>8), byte(h>>16))
		dst = append(dst, raw[:n]...)
		raw = raw[n:]
		if len(raw) == 0 {
			break
		}
	}
	return binary.LittleEndian.AppendUint32(dst, uint32(sum.digest()))
}
