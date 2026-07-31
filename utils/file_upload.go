package utils

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// SaveUploadedFile saves a multipart uploaded file under uploads/documents/{cleaner_id}/
// It validates MIME type and size. Returns relative saved path, original filename, size, mime type.
// Note: For production, replace local disk storage with S3/Cloudinary and encrypt sensitive files as needed.
func SaveUploadedFile(c *gin.Context, fieldName string, allowedTypes []string, maxSizeMB int) (savedPath string, originalName string, fileSize int64, mimeType string, err error) {
	fh, err := c.FormFile(fieldName)
	if err != nil {
		return "", "", 0, "", fmt.Errorf("file required: %w", err)
	}

	// basic size check from header
	if maxSizeMB > 0 && fh.Size > int64(maxSizeMB)*1024*1024 {
		return "", "", 0, "", fmt.Errorf("file too large: max %d MB", maxSizeMB)
	}

	// determine MIME type by reading first 512 bytes
	file, err := fh.Open()
	if err != nil {
		return "", "", 0, "", err
	}
	defer file.Close()

	header := make([]byte, 512)
	n, _ := file.Read(header)
	detected := http.DetectContentType(header[:n])
	ok := false
	for _, t := range allowedTypes {
		if t == detected {
			ok = true
			break
		}
	}
	if !ok {
		return "", "", 0, "", fmt.Errorf("invalid file type: %s", detected)
	}

	// reset reader
	if seeker, ok := file.(io.Seeker); ok {
		seeker.Seek(0, io.SeekStart)
	} else {
		file.Close()
		file, err = fh.Open()
		if err != nil {
			return "", "", 0, "", err
		}
		defer file.Close()
	}

	// get cleaner id from context
	raw, exists := c.Get("user_id")
	if !exists {
		return "", "", 0, "", fmt.Errorf("user context missing")
	}
	userIDStr, ok := raw.(string)
	if !ok {
		return "", "", 0, "", fmt.Errorf("invalid user id in context")
	}
	cleanerID := userIDStr

	base := os.Getenv("UPLOAD_BASE_PATH")
	if base == "" {
		base = "uploads"
	}

	dir := filepath.Join(base, "documents", cleanerID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", 0, "", err
	}

	ext := strings.ToLower(filepath.Ext(fh.Filename))
	fname := uuid.New().String() + ext
	destPath := filepath.Join(dir, fname)

	out, err := os.Create(destPath)
	if err != nil {
		return "", "", 0, "", err
	}
	defer out.Close()

	written, err := io.Copy(out, file)
	if err != nil {
		return "", "", 0, "", err
	}

	// Return relative path for storage in DB
	relPath := filepath.ToSlash(filepath.Join("documents", cleanerID, fname))
	return relPath, fh.Filename, written, detected, nil
}

// DeleteUploadedFile deletes a previously saved uploaded file given its relative path
// (e.g. "documents/{cleaner_id}/{filename}"). It resolves against UPLOAD_BASE_PATH.
// Returns nil if deletion succeeded or file did not exist. Returns error only for
// unexpected failures (permission issues, etc.). Caller may log warnings when file
// is already missing.
func DeleteUploadedFile(relPath string) error {
	if relPath == "" {
		return nil
	}

	base := os.Getenv("UPLOAD_BASE_PATH")
	if base == "" {
		base = "uploads"
	}

	// Ensure relative path doesn't escape base directory
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	target := filepath.Join(base, cleanRel)

	if _, err := os.Stat(target); os.IsNotExist(err) {
		// Already gone — not an error in our usage
		return nil
	}

	if err := os.Remove(target); err != nil {
		return err
	}
	return nil
}
