package mobi

import (
	"encoding/binary"
	"fmt"
)

// PalmDOCHeader is the first 16 bytes of Record 0.
type PalmDOCHeader struct {
	Compression    uint16 // 1=none, 2=PalmDOC, 17480=HUFF/CDIC
	TextLength     uint32 // uncompressed text length
	RecordCount    uint16 // number of text records
	RecordSize     uint16 // max uncompressed size per record (typically 4096)
	EncryptionType uint16 // 0=none, 1=old MOBIpocket, 2=MOBIpocket
}

const (
	compressionNone    = 1
	compressionPalmDOC = 2
	compressionHUFF    = 17480
)

func parsePalmDOCHeader(data []byte) (PalmDOCHeader, error) {
	if len(data) < 16 {
		return PalmDOCHeader{}, fmt.Errorf("record 0 too small for PalmDOC header: %d bytes", len(data))
	}
	h := PalmDOCHeader{
		Compression:    binary.BigEndian.Uint16(data[0:2]),
		TextLength:     binary.BigEndian.Uint32(data[4:8]),
		RecordCount:    binary.BigEndian.Uint16(data[8:10]),
		RecordSize:     binary.BigEndian.Uint16(data[10:12]),
		EncryptionType: binary.BigEndian.Uint16(data[12:14]),
	}
	if h.EncryptionType != 0 {
		return PalmDOCHeader{}, fmt.Errorf("%w: encryption type %d", ErrEncrypted, h.EncryptionType)
	}
	switch h.Compression {
	case compressionNone, compressionPalmDOC:
		// ok
	case compressionHUFF:
		return PalmDOCHeader{}, ErrHuffCDIC
	default:
		return PalmDOCHeader{}, fmt.Errorf("unknown compression type %d", h.Compression)
	}
	return h, nil
}

// decompressPalmDOC decompresses a single PalmDOC/LZ77 compressed record.
func decompressPalmDOC(input []byte) ([]byte, error) {
	output := make([]byte, 0, 4096)
	i := 0
	for i < len(input) {
		c := input[i]
		i++
		switch {
		case c == 0x00:
			output = append(output, c)

		case c >= 0x01 && c <= 0x08:
			n := int(c)
			if i+n > len(input) {
				return nil, fmt.Errorf("unexpected end of input at literal block (need %d bytes at offset %d)", n, i)
			}
			output = append(output, input[i:i+n]...)
			i += n

		case c >= 0x09 && c <= 0x7F:
			output = append(output, c)

		case c >= 0x80 && c <= 0xBF:
			if i >= len(input) {
				return nil, fmt.Errorf("unexpected end of input at back-reference (offset %d)", i)
			}
			next := input[i]
			i++
			pair := (uint16(c) << 8) | uint16(next)
			distance := int((pair >> 3) & 0x7FF)
			length := int(pair&0x07) + 3
			if distance == 0 || distance > len(output) {
				return nil, fmt.Errorf("invalid LZ77 back-reference: distance=%d, output_len=%d", distance, len(output))
			}
			start := len(output) - distance
			// Byte-by-byte copy: source and destination may overlap.
			for j := 0; j < length; j++ {
				output = append(output, output[start+j])
			}

		default: // c >= 0xC0
			output = append(output, ' ', c^0x80)
		}
	}
	return output, nil
}
