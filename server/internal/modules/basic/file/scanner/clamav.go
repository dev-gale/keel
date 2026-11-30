package scanner

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"keel/server/internal/config"
)

const maxSignatureVersionAge = 10 * time.Minute

type ClamAV struct {
	address     string
	timeout     time.Duration
	maxBytes    int64
	versionMu   sync.Mutex
	version     string
	versionedAt time.Time
}

func NewClamAV(cfg config.ScanningConfig) (*ClamAV, error) {
	if strings.TrimSpace(cfg.Address) == "" {
		return nil, errors.New("clamav address is required")
	}
	if cfg.Timeout.Duration <= 0 {
		cfg.Timeout.Duration = 30 * time.Second
	}
	if cfg.MaxScanMB <= 0 {
		return nil, errors.New("clamav max scan size is required")
	}
	return &ClamAV{
		address: cfg.Address, timeout: cfg.Timeout.Duration,
		maxBytes: cfg.MaxScanMB * 1024 * 1024,
	}, nil
}

func (c *ClamAV) Name() string { return "clamav" }

func (c *ClamAV) Scan(ctx context.Context, reader io.Reader, size int64) (Result, error) {
	start := time.Now()
	if size <= 0 || size > c.maxBytes {
		return Result{}, fmt.Errorf("file size %d exceeds clamav scan limit", size)
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	version := c.signatureVersion(ctx)

	if err := writeCommand(conn, "zINSTREAM"); err != nil {
		return Result{}, err
	}
	buffer := make([]byte, 32*1024)
	var total int64
	for {
		n, readErr := reader.Read(buffer)
		if n > 0 {
			total += int64(n)
			if total > c.maxBytes {
				_ = writeTerminator(conn)
				return Result{}, errors.New("scan stream exceeded configured size limit")
			}
			var length [4]byte
			binary.BigEndian.PutUint32(length[:], uint32(n))
			if _, err := conn.Write(length[:]); err != nil {
				return Result{}, err
			}
			if _, err := conn.Write(buffer[:n]); err != nil {
				return Result{}, err
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return Result{}, readErr
		}
	}
	if err := writeTerminator(conn); err != nil {
		return Result{}, err
	}
	response, err := bufio.NewReader(conn).ReadString(0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Result{}, err
	}
	detail := strings.TrimRight(response, "\x00\r\n ")
	if detail == "" {
		return Result{}, errors.New("empty clamav response")
	}
	upper := strings.ToUpper(detail)
	result := Result{Engine: "clamav", SignatureVersion: version, Detail: detail, Duration: time.Since(start)}
	switch {
	case strings.HasSuffix(upper, "OK"):
		result.Status = StatusClean
		return result, nil
	case strings.HasSuffix(upper, "FOUND"):
		result.Status = StatusInfected
		return result, nil
	default:
		return result, fmt.Errorf("clamav scan error: %s", detail)
	}
}

func (c *ClamAV) signatureVersion(ctx context.Context) string {
	c.versionMu.Lock()
	defer c.versionMu.Unlock()
	if c.version != "" && time.Since(c.versionedAt) < maxSignatureVersionAge {
		return c.version
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return ""
	}
	defer conn.Close()
	if err := writeCommand(conn, "zVERSION"); err != nil {
		return ""
	}
	response, err := bufio.NewReader(conn).ReadString(0)
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	value := strings.TrimRight(response, "\x00\r\n ")
	if value == "" {
		return ""
	}
	parts := strings.Split(value, "/")
	if len(parts) >= 2 {
		c.version = strings.TrimSpace(parts[1])
	} else {
		c.version = value
	}
	c.versionedAt = time.Now()
	return c.version
}

func (c *ClamAV) dial(ctx context.Context) (net.Conn, error) {
	network := "tcp"
	address := c.address
	if strings.HasPrefix(address, "unix://") {
		network = "unix"
		address = strings.TrimPrefix(address, "unix://")
	}
	dialer := net.Dialer{Timeout: c.timeout}
	conn, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func writeCommand(conn net.Conn, command string) error {
	_, err := conn.Write([]byte(command + "\x00"))
	return err
}

func writeTerminator(conn net.Conn) error {
	_, err := conn.Write([]byte{0, 0, 0, 0})
	return err
}
