package utils

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cleaners/cleannow-backend/models"
	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
)

func resolveCloudinaryCreds(settings *models.PlatformSettings) (cloudName, apiKey, apiSecret string) {
	if settings != nil {
		cloudName = strings.TrimSpace(settings.CloudinaryCloudName)
		apiKey = strings.TrimSpace(settings.CloudinaryApiKey)
		apiSecret = strings.TrimSpace(settings.CloudinaryApiSecret)
	}

	if cloudName == "" {
		cloudName = strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME"))
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("CLOUDINARY_API_KEY"))
	}
	if apiSecret == "" {
		apiSecret = strings.TrimSpace(os.Getenv("CLOUDINARY_API_SECRET"))
	}

	return cloudName, apiKey, apiSecret
}

func UploadMedia(filePath, originalName, folder string, settings *models.PlatformSettings) (publicURL, publicID, storageProvider string, err error) {
	if strings.TrimSpace(folder) == "" {
		folder = "jobs"
	}

	resolvedPath := resolveUploadPath(filePath)
	if resolvedPath == "" {
		return fallbackLocalURL(filePath), "", "local", nil
	}

	cloudName, apiKey, apiSecret := resolveCloudinaryCreds(settings)

	if cloudName != "" && apiKey != "" && apiSecret != "" {
		cld, cldErr := cloudinary.NewFromParams(cloudName, apiKey, apiSecret)
		if cldErr != nil {
			fmt.Printf("Cloudinary client init failed for %s, falling back to local storage: %v\n", originalName, cldErr)
		} else {
			publicID = sanitizePublicID(originalName)
			result, uploadErr := cld.Upload.Upload(
				context.Background(),
				resolvedPath,
				uploader.UploadParams{Folder: folder, PublicID: publicID, ResourceType: "auto"},
			)
			if uploadErr == nil && result != nil && result.SecureURL != "" {
				return result.SecureURL, result.PublicID, "cloudinary", nil
			}
			if uploadErr != nil {
				fmt.Printf("Cloudinary upload failed for %s, falling back to local storage: %v\n", originalName, uploadErr)
			}
		}
	} else {
		fmt.Printf("Cloudinary credentials not configured (db or env), using local storage for %s\n", originalName)
	}

	if _, statErr := os.Stat(resolvedPath); statErr != nil {
		return fallbackLocalURL(filePath), "", "local", nil
	}

	return fallbackLocalURL(filePath), "", "local", nil
}

func resolveUploadPath(filePath string) string {
	if strings.TrimSpace(filePath) == "" {
		return ""
	}
	if filepath.IsAbs(filePath) {
		return filePath
	}

	base := strings.TrimSpace(os.Getenv("UPLOAD_BASE_PATH"))
	if base == "" {
		base = "uploads"
	}

	if filepath.IsAbs(base) {
		return filepath.Join(base, filepath.Clean(filePath))
	}
	return filepath.Join(base, filepath.Clean(filePath))
}

func fallbackLocalURL(filePath string) string {
	absPath := filePath
	if !filepath.IsAbs(absPath) {
		absPath = resolveUploadPath(absPath)
	}
	if absPath == "" {
		return ""
	}

	baseURL := strings.TrimSpace(os.Getenv("APP_BASE_URL"))
	if baseURL != "" {
		return fmt.Sprintf("%s/%s", strings.TrimRight(baseURL, "/"), strings.TrimLeft(strings.ReplaceAll(absPath, `\`, "/"), "/"))
	}

	return fmt.Sprintf("/%s", strings.TrimLeft(strings.ReplaceAll(absPath, `\`, "/"), "/"))
}

func sanitizePublicID(originalName string) string {
	base := strings.TrimSpace(filepath.Base(originalName))
	if base == "" {
		base = "upload"
	}
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.ToLower(base)
	base = strings.ReplaceAll(base, " ", "-")
	base = strings.ReplaceAll(base, "_", "-")
	base = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return -1
	}, base)
	if base == "" {
		base = "upload"
	}
	return base
}

func DeleteCloudinaryAsset(publicID string, settings *models.PlatformSettings) error {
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

	_, err = cld.Upload.Destroy(context.Background(), uploader.DestroyParams{
		PublicID:     publicID,
		ResourceType: "image",
	})
	return err
}
