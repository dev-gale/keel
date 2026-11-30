package scanner

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"keel/server/internal/config"
)

func startFakeClamd(t *testing.T, response string, delay time.Duration) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		wg.Wait()
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				command, readErr := readUntilZero(conn)
				if readErr != nil {
					return
				}
				switch command {
				case "zVERSION":
					_, _ = conn.Write([]byte("ClamAV 1.4.2/27600/Thu Nov 28 00:00:00 2026\x00"))
				case "zINSTREAM":
					for {
						var length [4]byte
						if _, err := io.ReadFull(conn, length[:]); err != nil {
							return
						}
						size := binary.BigEndian.Uint32(length[:])
						if size == 0 {
							break
						}
						if _, err := io.CopyN(io.Discard, conn, int64(size)); err != nil {
							return
						}
					}
					if delay > 0 {
						time.Sleep(delay)
					}
					_, _ = conn.Write([]byte(response + "\x00"))
				}
			}()
		}
	}()
	return listener.Addr().String()
}

func readUntilZero(reader io.Reader) (string, error) {
	var buffer bytes.Buffer
	one := make([]byte, 1)
	for {
		if _, err := reader.Read(one); err != nil {
			return "", err
		}
		if one[0] == 0 {
			return buffer.String(), nil
		}
		buffer.WriteByte(one[0])
	}
}

func TestClamAVCleanAndInfected(t *testing.T) {
	t.Run("clean", func(t *testing.T) {
		address := startFakeClamd(t, "stream: OK", 0)
		scanner, err := NewClamAV(config.ScanningConfig{
			Address: address, Timeout: config.Duration{Duration: 2 * time.Second}, MaxScanMB: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		result, err := scanner.Scan(context.Background(), strings.NewReader("safe content"), int64(len("safe content")))
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != StatusClean || result.SignatureVersion != "27600" {
			t.Fatalf("unexpected result: %#v", result)
		}
	})

	t.Run("infected eicar", func(t *testing.T) {
		address := startFakeClamd(t, "stream: Eicar-Test-Signature FOUND", 0)
		scanner, err := NewClamAV(config.ScanningConfig{
			Address: address, Timeout: config.Duration{Duration: 2 * time.Second}, MaxScanMB: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		eicar := `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`
		result, err := scanner.Scan(context.Background(), strings.NewReader(eicar), int64(len(eicar)))
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != StatusInfected {
			t.Fatalf("expected infected result, got %#v", result)
		}
	})
}

func TestClamAVTimeout(t *testing.T) {
	address := startFakeClamd(t, "stream: OK", 500*time.Millisecond)
	scanner, err := NewClamAV(config.ScanningConfig{
		Address: address, Timeout: config.Duration{Duration: 50 * time.Millisecond}, MaxScanMB: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := scanner.Scan(ctx, strings.NewReader("data"), 4); err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestClamAVRejectsOversizedFile(t *testing.T) {
	scanner, err := NewClamAV(config.ScanningConfig{
		Address: "127.0.0.1:1", Timeout: config.Duration{Duration: time.Second}, MaxScanMB: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.Scan(context.Background(), strings.NewReader("x"), 2*1024*1024); err == nil {
		t.Fatal("expected size rejection before dialing")
	}
}
