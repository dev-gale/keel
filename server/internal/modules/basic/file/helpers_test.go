package file

import "testing"

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"../../secret.txt":   "secret.txt",
		"..\\..\\secret.txt": "secret.txt",
		"报告\n2026.pdf":       "报告2026.pdf",
		"":                   "upload.bin",
	}
	for input, expected := range cases {
		if got := sanitizeFilename(input); got != expected {
			t.Fatalf("sanitizeFilename(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestFileType(t *testing.T) {
	if got := fileType(".png", "image/png"); got != "image" {
		t.Fatalf("expected image, got %s", got)
	}
	if got := fileType(".zip", "application/zip"); got != "archive" {
		t.Fatalf("expected archive, got %s", got)
	}
	if got := fileType(".pdf", "application/pdf"); got != "document" {
		t.Fatalf("expected document, got %s", got)
	}
}
