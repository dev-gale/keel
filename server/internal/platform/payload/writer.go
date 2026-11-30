package payload

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
)

var errResponseTooLarge = errors.New("payload response exceeds buffer limit")

type bufferedWriter struct {
	gin.ResponseWriter
	body    bytes.Buffer
	status  int
	written bool
	failed  bool
}

func (w *bufferedWriter) Status() int   { return w.status }
func (w *bufferedWriter) Written() bool { return w.written }

func (w *bufferedWriter) Size() int {
	if !w.written {
		return -1
	}
	return w.body.Len()
}

func (w *bufferedWriter) WriteHeader(status int) {
	if !w.written && status > 0 {
		w.status = status
	}
}

func (w *bufferedWriter) WriteHeaderNow()     { w.written = true }
func (w *bufferedWriter) Flush()              { w.WriteHeaderNow() }
func (w *bufferedWriter) Pusher() http.Pusher { return nil }

func (w *bufferedWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, http.ErrNotSupported
}

func (w *bufferedWriter) Write(p []byte) (int, error) {
	w.WriteHeaderNow()
	if w.body.Len()+len(p) > maxResponseBody {
		w.failed = true
		return 0, errResponseTooLarge
	}
	return w.body.Write(p)
}

func (w *bufferedWriter) WriteString(s string) (int, error) {
	w.WriteHeaderNow()
	if w.body.Len()+len(s) > maxResponseBody {
		w.failed = true
		return 0, errResponseTooLarge
	}
	return w.body.WriteString(s)
}
