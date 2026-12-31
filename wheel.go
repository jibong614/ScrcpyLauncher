package main

import "encoding/binary"

// Windows x64: RAWINPUTHEADER = 24 bytes, RAWMOUSE.usButtonFlags at byte 28.
// Read the mouse only. Never hold up or suppress an OS mouse message.
func rawMouse(buf []byte, records uint32) (sum, dx, dy int) {
	for ; records > 0 && len(buf) >= 32; records-- {
		n := int(binary.LittleEndian.Uint32(buf[4:8]))
		if n < 32 || n > len(buf) {
			break
		}
		if binary.LittleEndian.Uint32(buf) == 0 && binary.LittleEndian.Uint16(buf[28:30])&0x400 != 0 {
			sum += int(int16(binary.LittleEndian.Uint16(buf[30:32])))
		}
		// Bit 0 of usFlags marks absolute positions, which carry no movement.
		if n >= 44 && binary.LittleEndian.Uint32(buf) == 0 && binary.LittleEndian.Uint16(buf[24:26])&1 == 0 {
			dx += int(int32(binary.LittleEndian.Uint32(buf[36:40])))
			dy += int(int32(binary.LittleEndian.Uint32(buf[40:44])))
		}
		next := (n + 7) & ^7
		if next > len(buf) {
			break
		}
		buf = buf[next:]
	}
	return
}
func wheelSum(buf []byte, records uint32) int {
	sum, _, _ := rawMouse(buf, records)
	return sum
}
func steps(pending, remainder, delta int) (int, int) {
	total := remainder + delta
	return max(-4, min(4, pending+total/120)), total % 120
}
