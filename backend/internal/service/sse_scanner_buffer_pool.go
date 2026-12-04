package service

import (
	"bufio"
	"sync"
)

const (
	sseScannerBuf64KSize = 64 * 1024
	sseScannerTokenMax   = 16 * 1024 * 1024
)

type sseScannerBuf64K [sseScannerBuf64KSize]byte

var sseScannerBuf64KPool = sync.Pool{
	New: func() any {
		return new(sseScannerBuf64K)
	},
}

func getSSEScannerBuf64K() *sseScannerBuf64K {
	v := sseScannerBuf64KPool.Get()
	buf, ok := v.(*sseScannerBuf64K)
	if !ok || buf == nil {
		return new(sseScannerBuf64K)
	}
	return buf
}

func putSSEScannerBuf64K(buf *sseScannerBuf64K) {
	if buf == nil {
		return
	}
	sseScannerBuf64KPool.Put(buf)
}

// readSSELineLimited reads a single '\n'-terminated line from reader while
// strictly capping buffered memory at maxBytes (failing immediately with
// bufio.ErrTooLong if exceeded).
func readSSELineLimited(reader *bufio.Reader, maxBytes int) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = sseScannerTokenMax
	}
	var line []byte
	for {
		frag, err := reader.ReadSlice('\n')
		if len(line)+len(frag) > maxBytes {
			return nil, bufio.ErrTooLong
		}
		if len(frag) > 0 {
			if err != bufio.ErrBufferFull && len(line) == 0 {
				out := make([]byte, len(frag))
				copy(out, frag)
				return out, err
			}
			line = append(line, frag...)
		}
		if err != bufio.ErrBufferFull {
			return line, err
		}
	}
}

func readSSELineStringLimited(reader *bufio.Reader, maxBytes int) (string, error) {
	line, err := readSSELineLimited(reader, maxBytes)
	if len(line) == 0 {
		return "", err
	}
	return string(line), err
}
