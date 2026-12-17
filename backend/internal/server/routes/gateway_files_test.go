package routes

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGatewayFileUploadDispatchPreservesBody(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
		video   bool
	}{
		{"report.pdf", []byte("%PDF-1.7"), false},
		{"note.txt", bytes.Repeat([]byte("text"), 8192), false},
		{"clip.MP4", []byte("invalid video"), true},
		{"clip.bin", []byte("\x00\x00\x00\x18ftypisom"), true},
		{"photo.png", []byte("\x89PNG\r\n\x1a\n"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			form := multipart.NewWriter(&buf)
			require.NoError(t, form.WriteField("purpose", "user_data"))
			part, err := form.CreateFormFile("file", tc.name)
			require.NoError(t, err)
			_, err = part.Write(tc.payload)
			require.NoError(t, err)
			require.NoError(t, form.Close())
			original := bytes.Clone(buf.Bytes())
			req := httptest.NewRequest(http.MethodPost, "/v1/files", &buf)
			req.Header.Set("Content-Type", form.FormDataContentType())
			require.Equal(t, tc.video, isVideoUpload(req))
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.Equal(t, original, body)
		})
	}
}
