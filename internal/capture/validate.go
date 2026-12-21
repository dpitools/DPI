package capture

import (
	"context"
	"encoding/binary"
	"io"
	"os"
)

// Preflight PCAPNG blocks and metadata before the upstream decoder allocates
// packet buffers or derives timestamp divisors from interface options.
func ValidateFile(path string) error { return ValidateFileContext(context.Background(), path) }
func ValidateFileContext(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [12]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(header[:4]) != 0x0a0d0d0a {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r := validatedNGReader{in: f}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := r.readBlock(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}
