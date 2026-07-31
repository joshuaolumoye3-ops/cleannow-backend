package utils

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/models"
	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/google/uuid"
)

var allowedChatMimeTypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/webp":      true,
	"image/gif":       true,
	"application/pdf": true,
	"application/msword": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	"text/plain": true,
}

const maxChatFileSizeMB = 15

// ChatUploadResult is what gets persisted on the ChatMessage row.
type ChatUploadResult struct {
	SecureURL string
	PublicID  string
	MimeType  string
	FileSize  int64
	FileName  string
	IsImage   bool
}

// UploadChatAttachment uploads a chat file/image straight to Cloudinary and never writes
// it to local disk. Files are NOT stored in our own storage — only the resulting secure
// URL, Cloudinary public_id, and metadata are returned for persistence in the DB.
func UploadChatAttachment(fileHeader *multipart.FileHeader, bookingID string, settings *models.PlatformSettings) (*ChatUploadResult, error) {
	if fileHeader.Size > int64(maxChatFileSizeMB)*1024*1024 {
		return nil, fmt.Errorf("file too large: max %d MB", maxChatFileSizeMB)
	}

	src, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer src.Close()

	header := make([]byte, 512)
	n, _ := src.Read(header)
	detected := http.DetectContentType(header[:n])

	if !allowedChatMimeTypes[detected] {
		return nil, fmt.Errorf("unsupported file type: %s", detected)
	}

	// Rewind after sniffing.
	if seeker, ok := src.(io.Seeker); ok {
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			return nil, fmt.Errorf("failed to rewind file: %w", err)
		}
	}

	cloudName, apiKey, apiSecret := resolveCloudinaryCreds(settings)
	if cloudName == "" || apiKey == "" || apiSecret == "" {
		return nil, fmt.Errorf("cloudinary credentials not configured; chat attachments require cloud storage")
	}

	cld, err := cloudinary.NewFromParams(cloudName, apiKey, apiSecret)
	if err != nil {
		return nil, fmt.Errorf("cloudinary client init failed: %w", err)
	}

	isImage := strings.HasPrefix(detected, "image/")
	resourceType := "raw"
	if isImage {
		resourceType = "image"
	}

	publicID := sanitizePublicID(fileHeader.Filename) + "-" + uuid.New().String()[:8]
	folder := fmt.Sprintf("chat/%s", bookingID)

	result, uploadErr := cld.Upload.Upload(
		context.Background(),
		src,
		uploader.UploadParams{
			Folder:       folder,
			PublicID:     publicID,
			ResourceType: resourceType,
		},
	)
	if uploadErr != nil {
		return nil, fmt.Errorf("cloudinary upload failed: %w", uploadErr)
	}
	if result == nil || result.SecureURL == "" {
		return nil, fmt.Errorf("cloudinary upload returned no URL")
	}

	return &ChatUploadResult{
		SecureURL: result.SecureURL,
		PublicID:  result.PublicID,
		MimeType:  detected,
		FileSize:  fileHeader.Size,
		FileName:  fileHeader.Filename,
		IsImage:   isImage,
	}, nil
}

// DeleteChatAttachment removes a previously uploaded chat file from Cloudinary.
// resourceType must match what was used at upload time ("image" or "raw").
func DeleteChatAttachment(publicID, resourceType string, settings *models.PlatformSettings) error {
	if strings.TrimSpace(publicID) == "" {
		return nil
	}
	cloudName, apiKey, apiSecret := resolveCloudinaryCreds(settings)
	if cloudName == "" || apiKey == "" || apiSecret == "" {
		return fmt.Errorf("cloudinary credentials not configured")
	}

	cld, err := cloudinary.NewFromParams(cloudName, apiKey, apiSecret)
	if err != nil {
		return err
	}

	if resourceType == "" {
		resourceType = "image"
	}

	_, err = cld.Upload.Destroy(context.Background(), uploader.DestroyParams{
		PublicID:     publicID,
		ResourceType: resourceType,
	})
	return err
}
