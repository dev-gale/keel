package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"keel/server/internal/shared/apperror"
)

var allowedExtensions = map[string]struct{}{
	".jpg": {}, ".jpeg": {}, ".png": {}, ".gif": {}, ".webp": {}, ".bmp": {},
	".pdf": {}, ".doc": {}, ".docx": {}, ".xls": {}, ".xlsx": {}, ".ppt": {}, ".pptx": {},
	".txt": {}, ".csv": {}, ".json": {}, ".yaml": {}, ".yml": {}, ".xml": {},
	".zip": {}, ".tar": {}, ".gz": {}, ".rar": {}, ".7z": {},
	".mp3": {}, ".wav": {}, ".ogg": {}, ".mp4": {}, ".mov": {}, ".avi": {}, ".mkv": {},
}

func validSource(source string) bool {
	switch source {
	case "user_upload", "system_generated", "import", "job_output":
		return true
	default:
		return false
	}
}

func allowedExtension(ext string) bool {
	_, ok := allowedExtensions[ext]
	return ok
}

func forbiddenContent(detected string) bool {
	return strings.Contains(detected, "text/html") ||
		strings.Contains(detected, "image/svg") ||
		strings.Contains(detected, "application/x-executable")
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." {
		name = "upload.bin"
	}
	if len([]rune(name)) > 200 {
		name = string([]rune(name)[:200])
	}
	return name
}

func extensionOf(name string) string {
	return strings.ToLower(filepath.Ext(name))
}

func trimDot(ext string) string {
	return strings.TrimPrefix(ext, ".")
}

func timeNow() time.Time { return time.Now() }

func buildObjectKey(tenantID int64, ext string) string {
	return fmt.Sprintf("%d/%s/%s%s", tenantID, timeNow().Format("2006/01"), uuid.NewString(), ext)
}

func fileType(ext, detected string) string {
	switch {
	case strings.HasPrefix(detected, "image/"):
		return "image"
	case strings.HasPrefix(detected, "video/") || strings.HasPrefix(detected, "audio/"):
		return "media"
	case ext == ".zip" || ext == ".tar" || ext == ".gz" || ext == ".rar" || ext == ".7z":
		return "archive"
	case ext == ".pdf" || ext == ".doc" || ext == ".docx" || ext == ".xls" || ext == ".xlsx" ||
		ext == ".ppt" || ext == ".pptx" || ext == ".txt" || ext == ".csv" || ext == ".json" || ext == ".xml":
		return "document"
	default:
		return "other"
	}
}

func sniffAndRewind(content multipart.File) (string, error) {
	sniff := make([]byte, 512)
	n, err := content.Read(sniff)
	if err != nil && err != io.EOF {
		return "", err
	}
	detected := http.DetectContentType(sniff[:n])
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return detected, nil
}

func putAndHash(ctx context.Context, provider StoredObject, key string, content io.Reader, size int64, contentType string) (string, error) {
	hasher := sha256.New()
	reader := io.TeeReader(content, hasher)
	if err := provider.Put(ctx, key, reader, size, contentType); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// ContentDisposition builds a safe attachment header value.
func ContentDisposition(name string) string {
	value := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if value == "" {
		return "attachment"
	}
	return value
}

func invalidSource() error       { return apperror.Invalid("invalid file source") }
func bizTooLong() error          { return apperror.Invalid("biz_type or biz_id is too long") }
func extensionNotAllowed() error { return apperror.Invalid("file extension is not allowed") }
func contentTypeNotAllowed() error {
	return apperror.Invalid("file content type is not allowed")
}
func sizeOutOfRange(maxMB int) error {
	return apperror.Invalid(fmt.Sprintf("file size must be between 1 byte and %d MB", maxMB))
}
func storeFailed(err error) error {
	return apperror.Wrap(apperror.CodeInternal, 500, "store file failed", err)
}
func openFailed(err error) error {
	return apperror.Wrap(apperror.CodeInternal, 500, "open file failed", err)
}
func providerUnavailable() error {
	return apperror.Wrap(apperror.CodeUnavailable, 503, "file storage provider is unavailable", nil)
}
func fileNotFound() error   { return apperror.NotFound("file not found") }
func notApproved() error    { return apperror.Conflict("file is not approved for download") }
func scanDisabled() error   { return apperror.Conflict("file scanning is disabled") }
func scanRunningErr() error { return apperror.Conflict("file scan is already running") }
func scanNotQueued() error  { return apperror.Conflict("file scan cannot be queued") }
