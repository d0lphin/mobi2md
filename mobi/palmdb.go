package mobi

import (
	"encoding/binary"
	"fmt"
)

const palmDBHeaderSize = 78

// PalmDBHeader represents the 78-byte header of a PalmDB file.
type PalmDBHeader struct {
	Name       string
	TypeCode   string
	CreatorCode string
	NumRecords uint16
}

// RecordInfo is an entry in the PalmDB record info list.
type RecordInfo struct {
	Offset uint32
}

func parsePalmDBHeader(data []byte) (PalmDBHeader, error) {
	if len(data) < palmDBHeaderSize {
		return PalmDBHeader{}, fmt.Errorf("file too small to be a valid PalmDB: %d bytes", len(data))
	}
	// Name is 32 bytes, null-terminated.
	name := string(data[0:32])
	for i, b := range name {
		if b == 0 {
			name = name[:i]
			break
		}
	}
	h := PalmDBHeader{
		Name:        name,
		TypeCode:    string(data[60:64]),
		CreatorCode: string(data[64:68]),
		NumRecords:  binary.BigEndian.Uint16(data[76:78]),
	}
	if h.TypeCode != "BOOK" || h.CreatorCode != "MOBI" {
		return PalmDBHeader{}, fmt.Errorf("%w: type=%q, creator=%q", ErrNotMOBI, h.TypeCode, h.CreatorCode)
	}
	if h.NumRecords < 2 {
		return PalmDBHeader{}, fmt.Errorf("PalmDB contains too few records: %d", h.NumRecords)
	}
	return h, nil
}

func parseRecordInfoList(data []byte, count uint16) ([]RecordInfo, error) {
	needed := palmDBHeaderSize + int(count)*8
	if len(data) < needed {
		return nil, fmt.Errorf("file too small for %d record info entries", count)
	}
	records := make([]RecordInfo, count)
	for i := 0; i < int(count); i++ {
		base := palmDBHeaderSize + i*8
		records[i] = RecordInfo{
			Offset: binary.BigEndian.Uint32(data[base : base+4]),
		}
	}
	return records, nil
}
