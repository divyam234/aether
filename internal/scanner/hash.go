package scanner

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"github.com/cespare/xxhash/v2"
)

const partialHashChunkSize = 64 * 1024 // 64KB head + 64KB tail

// ComputePartialXXHash64 computes a fast content fingerprint over the first 64KB,
// last 64KB, and exact file size for instant move/rename detection without full reads.
func ComputePartialXXHash64(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	size := st.Size()

	h := xxhash.New()
	var sizeBuf [8]byte
	binary.LittleEndian.PutUint64(sizeBuf[:], uint64(size))
	_, _ = h.Write(sizeBuf[:])

	buf := make([]byte, partialHashChunkSize)
	if size <= int64(partialHashChunkSize*2) {
		if _, err := io.CopyBuffer(h, f, buf); err != nil {
			return "", 0, err
		}
	} else {
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", 0, err
		}
		_, _ = h.Write(buf[:n])

		if _, err := f.Seek(size-partialHashChunkSize, io.SeekStart); err != nil {
			return "", 0, err
		}
		n, err = io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", 0, err
		}
		_, _ = h.Write(buf[:n])
	}

	return fmt.Sprintf("%016x", h.Sum64()), size, nil
}
