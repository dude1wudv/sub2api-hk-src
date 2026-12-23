package routes

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
)

func isVideoUpload(req *http.Request) bool { return openaivideo.IsVideoUpload(req) }
