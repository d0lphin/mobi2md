package mobi

import (
	"fmt"
	"io"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Book holds the parsed content and metadata of a MOBI file.
type Book struct {
	Title       string
	Author      string
	Publisher   string
	Description string
	ISBN        string
	HTML        string // raw extracted HTML
}

// Open reads and parses a MOBI file, returning extracted HTML and metadata.
func Open(r io.Reader) (*Book, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading file: %w", err)
	}

	// 1. Parse PalmDB header.
	pdb, err := parsePalmDBHeader(data)
	if err != nil {
		return nil, err
	}

	// 2. Parse record info list.
	records, err := parseRecordInfoList(data, pdb.NumRecords)
	if err != nil {
		return nil, err
	}

	// Helper to extract a record's raw bytes.
	recordData := func(i int) []byte {
		start := int(records[i].Offset)
		var end int
		if i+1 < len(records) {
			end = int(records[i+1].Offset)
		} else {
			end = len(data)
		}
		if start > len(data) {
			start = len(data)
		}
		if end > len(data) {
			end = len(data)
		}
		if end < start {
			end = start
		}
		return data[start:end]
	}

	// 3. Parse Record 0: PalmDOC + MOBI + EXTH headers.
	rec0 := recordData(0)

	pdoc, err := parsePalmDOCHeader(rec0)
	if err != nil {
		return nil, err
	}

	mobiH, err := parseMOBIHeader(rec0)
	if err != nil {
		return nil, err
	}

	// 4. Parse EXTH if present.
	var exth *EXTHHeader
	if mobiH.EXTHFlags&0x40 != 0 {
		exth, _ = parseEXTHHeader(rec0, mobiH.HeaderLength)
		// Non-fatal: if EXTH parsing fails, we still have the text.
	}

	// 5. Extract full name from Record 0.
	fullName := ""
	if mobiH.FullNameOffset > 0 && mobiH.FullNameLength > 0 {
		nameStart := int(mobiH.FullNameOffset)
		nameEnd := nameStart + int(mobiH.FullNameLength)
		if nameEnd <= len(rec0) {
			fullName = string(rec0[nameStart:nameEnd])
		}
	}

	// 6. Extract and decompress text records.
	textRecordCount := int(pdoc.RecordCount)
	if textRecordCount+1 > len(records) {
		textRecordCount = len(records) - 1
	}

	var extraFlags uint32
	if mobiH.HasExtraFlags {
		extraFlags = mobiH.ExtraRecordDataFlags
	}

	var textBuf []byte
	for i := 1; i <= textRecordCount; i++ {
		raw := recordData(i)

		// Strip trailing data before decompression.
		raw = StripTrailingData(raw, extraFlags)

		switch pdoc.Compression {
		case compressionNone:
			textBuf = append(textBuf, raw...)
		case compressionPalmDOC:
			decompressed, err := decompressPalmDOC(raw)
			if err != nil {
				return nil, fmt.Errorf("decompression error in record %d: %w", i, err)
			}
			textBuf = append(textBuf, decompressed...)
		}
	}

	// Truncate to declared text length if specified.
	if pdoc.TextLength > 0 && int(pdoc.TextLength) < len(textBuf) {
		textBuf = textBuf[:pdoc.TextLength]
	}

	// 7. Handle text encoding.
	html := ""
	switch {
	case mobiH.TextEncoding == 1252:
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(textBuf)
		if err != nil {
			html = string(textBuf)
		} else {
			html = string(decoded)
		}
	case mobiH.TextEncoding == 0:
		// Encoding unspecified. Check if content is valid UTF-8 first;
		// older MOBI files with encoding=0 are often CP1252.
		if utf8.Valid(textBuf) {
			html = string(textBuf)
		} else {
			decoded, err := charmap.Windows1252.NewDecoder().Bytes(textBuf)
			if err != nil {
				html = string(textBuf)
			} else {
				html = string(decoded)
			}
		}
	default:
		html = string(textBuf)
	}

	// 8. Build Book.
	book := &Book{
		HTML: html,
	}

	// Title: prefer EXTH 503 (Updated Title), then full name from MOBI header, then PalmDB name.
	if t := exth.GetString(exthUpdatedTitle); t != "" {
		book.Title = t
	} else if fullName != "" {
		book.Title = fullName
	} else {
		book.Title = pdb.Name
	}

	book.Author = exth.GetString(exthAuthor)
	book.Publisher = exth.GetString(exthPublisher)
	book.Description = exth.GetString(exthDescription)
	book.ISBN = exth.GetString(exthISBN)

	return book, nil
}
