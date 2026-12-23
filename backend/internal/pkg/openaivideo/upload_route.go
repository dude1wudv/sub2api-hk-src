package openaivideo

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
)

// OpenAI MP4 staging and DeepSeek document uploads share POST /files.
// Peek only at the multipart prefix, then replay it for the selected handler.
// Each handler retains its own limits, authorization and content validation.
func IsVideoUpload(req *http.Request) bool {
	media, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" || req.Body == nil {
		return false
	}
	var prefix bytes.Buffer
	body := req.Body
	defer func() {
		req.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(&prefix, body), body}
	}()
	reader := multipart.NewReader(io.TeeReader(io.LimitReader(body, 16<<10), &prefix), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			// Ambiguous uploads must not be forwarded to a document provider.
			return true
		}
		if part.FormName() != "file" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(part.FileName()), ".mp4") || strings.EqualFold(part.Header.Get("Content-Type"), "video/mp4") {
			return true
		}
		var header [12]byte
		n, _ := io.ReadFull(part, header[:])
		return n >= 8 && string(header[4:8]) == "ftyp"
	}
}
