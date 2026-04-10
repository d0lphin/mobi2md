package mobi

import (
	"bytes"
	"testing"
)

func TestDecompressPalmDOC_Literals(t *testing.T) {
	// Bytes 0x09-0x7F are passed through literally.
	input := []byte("Hello")
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(got, input) {
		t.Errorf("got %q, want %q", got, input)
	}
}

func TestDecompressPalmDOC_NullByte(t *testing.T) {
	input := []byte{0x00}
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(got, []byte{0x00}) {
		t.Errorf("got %v, want [0x00]", got)
	}
}

func TestDecompressPalmDOC_LiteralBlock(t *testing.T) {
	// 0x03 means "next 3 bytes are literals".
	input := []byte{0x03, 0x01, 0x02, 0x03}
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []byte{0x01, 0x02, 0x03}
	if !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDecompressPalmDOC_SpaceEncoding(t *testing.T) {
	// Bytes 0xC0-0xFF produce space + (c ^ 0x80).
	// 0xC0 ^ 0x80 = 0x40 = '@'
	input := []byte{0xC0}
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []byte{' ', '@'}
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// 0xE1 ^ 0x80 = 0x61 = 'a'
	input = []byte{0xE1}
	got, err = decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want = []byte{' ', 'a'}
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecompressPalmDOC_BackReference(t *testing.T) {
	// Write "abcabc" using a back-reference.
	// First "abc" as literals, then back-ref distance=3, length=3.
	// distance=3, length=3: length_enc = 3-3 = 0
	// pair = (distance << 3) | length_enc = (3 << 3) | 0 = 24 = 0x0018
	// byte1 = 0x80 | (0x0018 >> 8) = 0x80
	// byte2 = 0x0018 & 0xFF = 0x18
	input := []byte{'a', 'b', 'c', 0x80, 0x18}
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []byte("abcabc")
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecompressPalmDOC_OverlappingBackReference(t *testing.T) {
	// Write "aaaaaa" using overlapping back-ref.
	// Start with "a", then back-ref distance=1, length=5 (copies 'a' 5 more times).
	// length_enc = 5-3 = 2
	// pair = (1 << 3) | 2 = 10 = 0x000A
	// byte1 = 0x80 | (0x000A >> 8) = 0x80
	// byte2 = 0x0A
	input := []byte{'a', 0x80, 0x0A}
	got, err := decompressPalmDOC(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []byte("aaaaaa")
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecompressPalmDOC_Empty(t *testing.T) {
	got, err := decompressPalmDOC(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty output, got %d bytes", len(got))
	}
}

func TestDecompressPalmDOC_TruncatedBackRef(t *testing.T) {
	// 0x80 needs a second byte but input ends.
	input := []byte{'a', 0x80}
	_, err := decompressPalmDOC(input)
	if err == nil {
		t.Fatal("expected error for truncated back-reference")
	}
}

func TestDecompressPalmDOC_TruncatedLiteralBlock(t *testing.T) {
	// 0x03 means "next 3 bytes" but only 2 follow.
	input := []byte{0x03, 0x01, 0x02}
	_, err := decompressPalmDOC(input)
	if err == nil {
		t.Fatal("expected error for truncated literal block")
	}
}

func TestStripTrailingData_NoFlags(t *testing.T) {
	data := []byte("hello")
	got := StripTrailingData(data, 0)
	if !bytes.Equal(got, data) {
		t.Errorf("expected no change, got %q", got)
	}
}

func TestStripTrailingData_MultibyteBit0(t *testing.T) {
	// Bit 0 set: last byte's low 2 bits + 1 = bytes to strip.
	// Last byte = 0x01 -> (0x01 & 0x03) + 1 = 2 bytes to strip.
	data := []byte{'h', 'e', 'l', 'l', 'o', 0x00, 0x01}
	got := StripTrailingData(data, 1)
	want := []byte("hello")
	if !bytes.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParsePalmDOCHeader_Encrypted(t *testing.T) {
	data := make([]byte, 16)
	data[0] = 0 // compression high byte
	data[1] = 2 // compression = PalmDOC
	data[12] = 0
	data[13] = 2 // encryption type = 2 (MOBIpocket)
	_, err := parsePalmDOCHeader(data)
	if err == nil {
		t.Fatal("expected error for encrypted file")
	}
}

func TestParsePalmDOCHeader_HuffCDIC(t *testing.T) {
	data := make([]byte, 16)
	// 17480 = 0x4448
	data[0] = 0x44
	data[1] = 0x48
	_, err := parsePalmDOCHeader(data)
	if err == nil {
		t.Fatal("expected error for HUFF/CDIC")
	}
}
