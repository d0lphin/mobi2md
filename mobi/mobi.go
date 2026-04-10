package mobi

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrNotMOBI   = errors.New("not a MOBI file")
	ErrEncrypted = errors.New("encrypted file not supported")
	ErrDRM       = errors.New("DRM-protected file not supported")
	ErrHuffCDIC  = errors.New("HUFF/CDIC compression not supported; use Calibre to convert first")
)

// MOBIHeader holds the fields we care about from the MOBI header.
type MOBIHeader struct {
	HeaderLength         uint32
	TextEncoding         uint32 // 65001=UTF-8, 1252=CP1252
	FullNameOffset       uint32
	FullNameLength       uint32
	EXTHFlags            uint32
	DRMOffset            uint32
	DRMCount             uint32
	ExtraRecordDataFlags uint32
	HasExtraFlags        bool // true if the header is long enough to contain ExtraRecordDataFlags
}

// EXTHRecord is a single metadata record in the EXTH header.
type EXTHRecord struct {
	Type uint32
	Data []byte
}

// EXTHHeader holds parsed EXTH metadata.
type EXTHHeader struct {
	Records []EXTHRecord
}

// EXTH record types we care about.
const (
	exthAuthor       = 100
	exthPublisher    = 101
	exthDescription  = 103
	exthISBN         = 104
	exthUpdatedTitle = 503
)

func parseMOBIHeader(rec0 []byte) (MOBIHeader, error) {
	if len(rec0) < 24 {
		return MOBIHeader{}, fmt.Errorf("record 0 too small for MOBI header: %d bytes", len(rec0))
	}
	magic := string(rec0[16:20])
	if magic != "MOBI" {
		return MOBIHeader{}, fmt.Errorf("%w: MOBI magic not found (got %q)", ErrNotMOBI, magic)
	}
	h := MOBIHeader{
		HeaderLength: binary.BigEndian.Uint32(rec0[20:24]),
	}
	// All subsequent reads are bounds-checked against Record 0 length.
	end := 16 + int(h.HeaderLength)
	if end > len(rec0) {
		end = len(rec0)
	}
	if end > 32 {
		h.TextEncoding = binary.BigEndian.Uint32(rec0[28:32])
	}
	if end > 92 {
		h.FullNameOffset = binary.BigEndian.Uint32(rec0[84:88])
		h.FullNameLength = binary.BigEndian.Uint32(rec0[88:92])
	}
	if end > 132 {
		h.EXTHFlags = binary.BigEndian.Uint32(rec0[128:132])
	}
	if end > 176 {
		h.DRMOffset = binary.BigEndian.Uint32(rec0[168:172])
		h.DRMCount = binary.BigEndian.Uint32(rec0[172:176])
	} else if end > 172 {
		h.DRMOffset = binary.BigEndian.Uint32(rec0[168:172])
	} else {
		h.DRMOffset = 0xFFFFFFFF // assume no DRM if header too short
	}
	if end >= 244 {
		h.ExtraRecordDataFlags = binary.BigEndian.Uint32(rec0[240:244])
		h.HasExtraFlags = true
	}

	// Check DRM. 0xFFFFFFFF and 0 both mean "no DRM".
	// Also check DRMCount — some tools leave garbage in DRMOffset.
	if h.DRMOffset != 0xFFFFFFFF && h.DRMOffset != 0 && h.DRMCount > 0 {
		return MOBIHeader{}, ErrDRM
	}

	return h, nil
}

func parseEXTHHeader(rec0 []byte, mobiHeaderLen uint32) (*EXTHHeader, error) {
	base := 16 + int(mobiHeaderLen)
	if base+12 > len(rec0) {
		return nil, fmt.Errorf("record 0 too small for EXTH header")
	}
	magic := string(rec0[base : base+4])
	if magic != "EXTH" {
		return nil, fmt.Errorf("EXTH magic not found at offset %d (got %q)", base, magic)
	}
	recordCount := binary.BigEndian.Uint32(rec0[base+8 : base+12])
	pos := base + 12
	var records []EXTHRecord
	for i := 0; i < int(recordCount); i++ {
		if pos+8 > len(rec0) {
			break
		}
		recType := binary.BigEndian.Uint32(rec0[pos : pos+4])
		recLen := int(binary.BigEndian.Uint32(rec0[pos+4 : pos+8]))
		if recLen < 8 {
			break
		}
		dataEnd := pos + recLen
		if dataEnd > len(rec0) {
			dataEnd = len(rec0)
		}
		data := make([]byte, dataEnd-(pos+8))
		copy(data, rec0[pos+8:dataEnd])
		records = append(records, EXTHRecord{Type: recType, Data: data})
		pos += recLen
	}
	return &EXTHHeader{Records: records}, nil
}

// GetString returns the first EXTH record of the given type as a string.
func (e *EXTHHeader) GetString(recType uint32) string {
	if e == nil {
		return ""
	}
	for _, r := range e.Records {
		if r.Type == recType {
			return string(r.Data)
		}
	}
	return ""
}

// StripTrailingData removes trailing data entries from a raw text record
// based on the ExtraRecordDataFlags from the MOBI header.
func StripTrailingData(data []byte, flags uint32) []byte {
	if flags == 0 || len(data) == 0 {
		return data
	}
	// Process trailer entries for bits 1+.
	f := flags >> 1
	for f > 0 {
		if f&1 != 0 && len(data) > 0 {
			size := trailingEntrySize(data)
			if size > 0 && size <= len(data) {
				data = data[:len(data)-size]
			}
		}
		f >>= 1
	}
	// Handle multibyte (bit 0).
	if flags&1 != 0 && len(data) > 0 {
		n := int(data[len(data)-1]&0x03) + 1
		if n <= len(data) {
			data = data[:len(data)-n]
		}
	}
	return data
}

func trailingEntrySize(data []byte) int {
	sz := 0
	start := len(data) - 4
	if start < 0 {
		start = 0
	}
	for i := start; i < len(data); i++ {
		b := data[i]
		if b&0x80 != 0 {
			sz = 0
		}
		sz = (sz << 7) | int(b&0x7F)
	}
	return sz
}
