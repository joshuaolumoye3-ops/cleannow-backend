package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"io/ioutil"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// VerifyFlutterwaveSignature verifies the `verif-hash` header using HMAC-SHA256
// with the FLUTTERWAVE_SECRET_HASH environment variable.
func VerifyFlutterwaveSignature() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret := os.Getenv("FLUTTERWAVE_SECRET_HASH")
		if secret == "" {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "webhook signing secret not configured"})
			return
		}

		bodyBytes, err := ioutil.ReadAll(c.Request.Body)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "unable to read body"})
			return
		}
		// restore body so downstream handlers can read it
		c.Request.Body = io.NopCloser(io.MultiReader(bytesNewReader(bodyBytes)))

		sig := c.GetHeader("verif-hash")
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(bodyBytes)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(sig)) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "signature mismatch"})
			return
		}
		c.Next()
	}
}

// VerifyPaystackSignature verifies the `x-paystack-signature` header using HMAC-SHA512
// with the PAYSTACK_SECRET_KEY environment variable.
func VerifyPaystackSignature() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret := os.Getenv("PAYSTACK_SECRET_KEY")
		if secret == "" {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "webhook signing secret not configured"})
			return
		}

		bodyBytes, err := ioutil.ReadAll(c.Request.Body)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "unable to read body"})
			return
		}
		// restore body so downstream handlers can read it
		c.Request.Body = io.NopCloser(io.MultiReader(bytesNewReader(bodyBytes)))

		sig := c.GetHeader("x-paystack-signature")
		mac := hmac.New(sha512.New, []byte(secret))
		mac.Write(bodyBytes)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(sig)) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "signature mismatch"})
			return
		}
		c.Next()
	}
}

// bytesNewReader provides a simple wrapper to create an io.Reader from a byte slice.
// We avoid directly using bytes.NewReader to keep imports explicit in tests.
func bytesNewReader(b []byte) io.Reader {
	return &readerWrapper{b: b}
}

type readerWrapper struct{ b []byte }

func (r *readerWrapper) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}
