// Package zipstream writes a stored (uncompressed) zip straight to an
// io.Writer, and computes its exact size beforehand.
//
// Knowing the size up front is the whole point: it lets the handler set a real
// Content-Length, which is what gives recipients a genuine progress bar instead
// of an indeterminate spinner, and it turns a truncated transfer into a clear
// "unexpected EOF" rather than a silent success.
//
// This only works because every entry is stored rather than deflated. A single
// compressed entry would make the output size unknowable in advance, so
// compression is not offered here — for the media and archives people actually
// transfer it costs a great deal of CPU for no reduction anyway.
package zipstream

import (
	"archive/zip"
	"io"
	"time"
)

// Lengths and limits of the ZIP specification (APPNOTE §4.3).
const (
	max32 = 1<<32 - 1
	max16 = 1<<16 - 1

	directoryEntry = 46
	end            = 22
	zip64End       = 76
)

// Entry is one file in the archive. Name must already be sanitised and
// de-duplicated; this package writes what it is given.
type Entry struct {
	Name     string
	Size     int64
	Modified time.Time
	Open     func() (io.ReadCloser, error)
}

func (e Entry) header() *zip.FileHeader {
	return &zip.FileHeader{Name: e.Name, Method: zip.Store, Modified: e.Modified}
}

// Size is the exact byte length of the archive Write produces for the same
// entries. It writes each header one time without its content, because the length
// of a header depends on the version of Go, the size of the file and its position.
func Size(entries []Entry) int64 {
	var offset, directory int64
	isZip64 := len(entries) >= max16

	for _, e := range entries {
		header := e.header()
		_, _ = zip.NewWriter(io.Discard).CreateHeader(header) // adds the time to Extra
		header.CompressedSize64, header.UncompressedSize64 = uint64(e.Size), uint64(e.Size)
		extra := len(header.Extra)

		written := &counter{}
		archive := zip.NewWriter(written)
		archive.SetOffset(offset)
		_, _ = archive.CreateRaw(header)
		_ = archive.Close()

		entry, tail := int64(directoryEntry+len(header.Name)+len(header.Extra)), int64(end)
		if len(header.Extra) > extra || offset+written.bytes-entry-tail >= max32 {
			tail += zip64End
			isZip64 = true
		}
		offset += written.bytes - entry - tail + e.Size
		directory += entry
	}

	total := offset + directory + end
	if isZip64 || offset >= max32 {
		total += zip64End
	}
	return total
}

type counter struct{ bytes int64 }

func (c *counter) Write(p []byte) (int, error) {
	c.bytes += int64(len(p))
	return len(p), nil
}

// Write streams the archive. A mid-stream failure is returned to the caller,
// which must abort the response rather than return normally — a chunked response
// that ends cleanly is reported to the browser as a successful download even
// though the archive is truncated.
func Write(w io.Writer, entries []Entry) error {
	zw := zip.NewWriter(w)

	for _, e := range entries {
		dst, err := zw.CreateHeader(e.header())
		if err != nil {
			return err
		}

		src, err := e.Open()
		if err != nil {
			return err
		}

		_, err = io.Copy(dst, src)
		closeErr := src.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}

	return zw.Close()
}
