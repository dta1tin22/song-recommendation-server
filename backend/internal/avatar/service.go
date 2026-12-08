// Package avatar stores the signed-in user's profile picture.
package avatar

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // accept PNG uploads
)

const (
	// maxDimension bounds the memory a decode can take: a few kilobytes of PNG
	// can otherwise declare billions of pixels.
	maxDimension = 512
	jpegQuality  = 85
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Get(ctx context.Context, userID int64) ([]byte, error) {
	return s.repo.Get(ctx, userID)
}

// Save validates an uploaded JPEG or PNG and stores a fresh JPEG made from its
// pixels, so metadata and any bytes appended to the file are dropped.
func (s *Service) Save(ctx context.Context, userID int64, upload []byte) error {
	// The format comes from the file's own bytes, never from a request header.
	config, format, err := image.DecodeConfig(bytes.NewReader(upload))
	if err != nil || (format != "jpeg" && format != "png") {
		return fmt.Errorf("%w: image must be a JPEG or PNG", ErrInvalidInput)
	}
	if config.Width > maxDimension || config.Height > maxDimension {
		return fmt.Errorf("%w: image must be at most %dx%d pixels", ErrInvalidInput, maxDimension, maxDimension)
	}

	source, _, err := image.Decode(bytes.NewReader(upload))
	if err != nil {
		return fmt.Errorf("%w: image is damaged", ErrInvalidInput)
	}

	// JPEG has no transparency; without a white ground it would turn black.
	canvas := image.NewRGBA(image.Rect(0, 0, source.Bounds().Dx(), source.Bounds().Dy()))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), source, source.Bounds().Min, draw.Over)

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return fmt.Errorf("encode avatar: %w", err)
	}

	return s.repo.Save(ctx, userID, encoded.Bytes())
}

func (s *Service) Delete(ctx context.Context, userID int64) error {
	return s.repo.Delete(ctx, userID)
}
