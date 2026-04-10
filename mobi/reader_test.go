package mobi

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// buildMinimalMOBI constructs a minimal valid MOBI file in memory
// with a single uncompressed text record containing the given HTML.
func buildMinimalMOBI(html string) []byte {
	var buf bytes.Buffer

	textBytes := []byte(html)

	// --- PalmDB Header (78 bytes) ---
	name := make([]byte, 32)
	copy(name, "TestBook")
	buf.Write(name)                                     // 0: name
	buf.Write(make([]byte, 28))                         // 32: attributes through sortInfoOffset
	buf.Write([]byte("BOOK"))                           // 60: type
	buf.Write([]byte("MOBI"))                           // 64: creator
	buf.Write(make([]byte, 8))                          // 68: uniqueIDSeed + nextRecordListID
	binary.Write(&buf, binary.BigEndian, uint16(2))     // 76: numRecords = 2

	// --- Record Info List (2 records × 8 bytes = 16 bytes) ---
	// Record info starts at offset 78.
	// Record 0 offset: after header + record list = 78 + 16 = 94
	// Record 1 offset: record 0 data + record 1 data start
	rec0Start := uint32(78 + 16) // = 94

	// Build Record 0 data first to know its size.
	rec0Data := buildRecord0(textBytes)
	rec1Start := rec0Start + uint32(len(rec0Data))

	// Record 0 info
	binary.Write(&buf, binary.BigEndian, rec0Start)
	buf.Write(make([]byte, 4)) // attributes + uniqueID

	// Record 1 info
	binary.Write(&buf, binary.BigEndian, rec1Start)
	buf.Write(make([]byte, 4))

	// --- Record 0 data ---
	buf.Write(rec0Data)

	// --- Record 1 data (text, uncompressed) ---
	buf.Write(textBytes)

	return buf.Bytes()
}

func buildRecord0(textBytes []byte) []byte {
	// PalmDOC header (16 bytes) + MOBI header.
	// We need at least 244 bytes for the MOBI header to include ExtraRecordDataFlags,
	// but for simplicity we'll make a shorter one.

	mobiHeaderLen := uint32(232) // from offset 16, so covers up to offset 248
	rec0Size := 16 + int(mobiHeaderLen)

	// Ensure enough space for full name at the end.
	fullName := "TestBook"
	fullNameOffset := rec0Size
	rec0Size += len(fullName)

	rec0 := make([]byte, rec0Size)

	// PalmDOC header.
	binary.BigEndian.PutUint16(rec0[0:2], compressionNone)   // compression = none
	binary.BigEndian.PutUint32(rec0[4:8], uint32(len(textBytes))) // text length
	binary.BigEndian.PutUint16(rec0[8:10], 1)                // record count = 1
	binary.BigEndian.PutUint16(rec0[10:12], 4096)            // record size
	binary.BigEndian.PutUint16(rec0[12:14], 0)               // encryption = none

	// MOBI header.
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], mobiHeaderLen) // header length
	binary.BigEndian.PutUint32(rec0[28:32], 65001)         // encoding = UTF-8
	binary.BigEndian.PutUint32(rec0[84:88], uint32(fullNameOffset)) // full name offset
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(fullName)))  // full name length
	binary.BigEndian.PutUint32(rec0[128:132], 0)           // EXTH flags = 0 (no EXTH)
	binary.BigEndian.PutUint32(rec0[168:172], 0xFFFFFFFF)  // DRM offset = none

	// Write full name.
	copy(rec0[fullNameOffset:], fullName)

	return rec0
}

func TestOpenMinimalMOBI(t *testing.T) {
	html := "<html><body><p>Hello, World!</p></body></html>"
	data := buildMinimalMOBI(html)

	book, err := Open(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if book.Title != "TestBook" {
		t.Errorf("title = %q, want %q", book.Title, "TestBook")
	}
	if book.HTML != html {
		t.Errorf("HTML = %q, want %q", book.HTML, html)
	}
}

func TestOpenMinimalMOBI_WithCompression(t *testing.T) {
	// Build a MOBI with PalmDOC compression.
	html := "<p>Hello, World!</p>"
	textBytes := []byte(html)

	// For this simple test, we'll just store the text as-is
	// since all bytes are in 0x09-0x7F range (literal pass-through).
	// PalmDOC compression of pure ASCII is a no-op for printable chars.

	var buf bytes.Buffer

	// PalmDB header
	name := make([]byte, 32)
	copy(name, "CompressedBook")
	buf.Write(name)
	buf.Write(make([]byte, 28))
	buf.Write([]byte("BOOK"))
	buf.Write([]byte("MOBI"))
	buf.Write(make([]byte, 8))
	binary.Write(&buf, binary.BigEndian, uint16(2))

	mobiHeaderLen := uint32(232)
	rec0Size := 16 + int(mobiHeaderLen)
	fullName := "CompressedBook"
	fullNameOffset := rec0Size
	rec0Size += len(fullName)

	rec0Start := uint32(78 + 16)
	rec1Start := rec0Start + uint32(rec0Size)

	// Record 0 info
	binary.Write(&buf, binary.BigEndian, rec0Start)
	buf.Write(make([]byte, 4))
	// Record 1 info
	binary.Write(&buf, binary.BigEndian, rec1Start)
	buf.Write(make([]byte, 4))

	// Record 0
	rec0 := make([]byte, rec0Size)
	binary.BigEndian.PutUint16(rec0[0:2], compressionPalmDOC)
	binary.BigEndian.PutUint32(rec0[4:8], uint32(len(textBytes)))
	binary.BigEndian.PutUint16(rec0[8:10], 1)
	binary.BigEndian.PutUint16(rec0[10:12], 4096)
	binary.BigEndian.PutUint16(rec0[12:14], 0)
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], mobiHeaderLen)
	binary.BigEndian.PutUint32(rec0[28:32], 65001)
	binary.BigEndian.PutUint32(rec0[84:88], uint32(fullNameOffset))
	binary.BigEndian.PutUint32(rec0[88:92], uint32(len(fullName)))
	binary.BigEndian.PutUint32(rec0[128:132], 0)
	binary.BigEndian.PutUint32(rec0[168:172], 0xFFFFFFFF)
	copy(rec0[fullNameOffset:], fullName)
	buf.Write(rec0)

	// Record 1 - the "compressed" text (pure ASCII passes through LZ77 unchanged)
	buf.Write(textBytes)

	data := buf.Bytes()
	book, err := Open(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if book.HTML != html {
		t.Errorf("HTML = %q, want %q", book.HTML, html)
	}
}

func TestOpen_NotMOBI(t *testing.T) {
	data := make([]byte, 100)
	copy(data[60:64], "TEXT")
	copy(data[64:68], "REAd")
	binary.BigEndian.PutUint16(data[76:78], 2)
	_, err := Open(bytes.NewReader(data))
	if err == nil {
		t.Fatal("expected error for non-MOBI file")
	}
}
