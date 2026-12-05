package supportticket

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	MaxImageBytes = 3 << 20
	maxDimension  = 4096
	maxPixels     = 8_000_000
)

var (
	ErrImageFormat = infraerrors.BadRequest("TICKET_IMAGE_FORMAT", "Choose a valid PNG or JPEG image")
	ErrImageSize   = infraerrors.BadRequest("TICKET_IMAGE_SIZE", "Image exceeds the ticket attachment size limit")
)

type Image struct {
	ContentType string
	Content     []byte
}

func ReadImage(reader io.Reader) (*Image, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, MaxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxImageBytes {
		return nil, ErrImageSize
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, ErrImageFormat
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxDimension ||
		config.Height > maxDimension || config.Width*config.Height > maxPixels {
		return nil, ErrImageSize
	}
	decoded, detected, err := image.Decode(bytes.NewReader(raw))
	if err != nil || detected != format || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return nil, ErrImageFormat
	}
	var output imageBuffer
	if format == "png" {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&output, decoded)
	} else {
		err = jpeg.Encode(&output, decoded, &jpeg.Options{Quality: 90})
	}
	if err != nil {
		return nil, err
	}
	return &Image{ContentType: "image/" + format, Content: output.Bytes()}, nil
}

type imageBuffer struct {
	bytes.Buffer
}

func (buffer *imageBuffer) Write(content []byte) (int, error) {
	if len(content) > MaxImageBytes-buffer.Len() {
		return 0, ErrImageSize
	}
	return buffer.Buffer.Write(content)
}
