package analysis

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// DecodeText returns the content of a text file in UTF-8. The ones that PowerShell writes, as a requirements.txt made
// with "pip freeze >", are in UTF-16 with a mark at the start, and the tools of the projects read them as any other. A
// content in UTF-8 only loses its own mark, if it has one.
func DecodeText(data []byte) []byte {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	default:
		return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 2; i+1 < len(data); i += 2 {
		units = append(units, order.Uint16(data[i:]))
	}
	return []byte(string(utf16.Decode(units)))
}
