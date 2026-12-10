package storage

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

var ErrMalwareDetected = errors.New("malware detected")
var ErrScannerUnavailable = errors.New("malware scanner unavailable")

type Scanner interface {
	Scan(context.Context, string) error
}

type ClamScanner struct {
	Address string
	Timeout time.Duration
}

// Scan streams the exact staged file to clamd before publication.
func (s ClamScanner) Scan(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return ErrScannerUnavailable
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if c.SetDeadline(deadline) != nil {
		return ErrScannerUnavailable
	}
	w := bufio.NewWriter(c)
	if _, err = w.WriteString("zINSTREAM\x00"); err != nil {
		return ErrScannerUnavailable
	}
	buf := make([]byte, 32*1024)
	for {
		n, e := f.Read(buf)
		if n > 0 {
			if binary.Write(w, binary.BigEndian, uint32(n)) != nil {
				return ErrScannerUnavailable
			}
			if _, err = w.Write(buf[:n]); err != nil {
				return ErrScannerUnavailable
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if binary.Write(w, binary.BigEndian, uint32(0)) != nil || w.Flush() != nil {
		return ErrScannerUnavailable
	}
	reply, err := bufio.NewReader(io.LimitReader(c, 4096)).ReadString(0)
	if err != nil {
		return ErrScannerUnavailable
	}
	reply = strings.TrimSuffix(reply, "\x00")
	if reply == "stream: OK" {
		return nil
	}
	if strings.HasPrefix(reply, "stream: ") && strings.HasSuffix(reply, " FOUND") {
		return ErrMalwareDetected
	}
	return ErrScannerUnavailable
}

// WithScanner must be called before serving requests.
func (s *LocalStorage) WithScanner(scanner Scanner) *LocalStorage { s.scanner = scanner; return s }
