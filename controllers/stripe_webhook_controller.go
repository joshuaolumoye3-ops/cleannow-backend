package controllers

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// HandleStripeWebhook receives events from Stripe. This is the ONLY place a
// booking is ever allowed to move to a funded/PAYMENT_HELD state as a result
// of an external HTTP call, and it only does so after verifying the request
// really came from Stripe.
//
// Security notes:
//   - The raw request body is hashed with HMAC-SHA256 using our webhook
//     signing secret and compared against the `Stripe-Signature` header
//     BEFORE the payload is trusted or parsed. Anyone without that secret
//     (i.e. anyone who isn't Stripe) cannot forge a "payment succeeded" call.
//   - We re-fetch the Checkout Session from Stripe's API (authenticated with
//     our own secret key) rather than trusting amounts/status embedded in the
//     webhook body, so even a captured-and-replayed legitimate webhook can't
//     be edited in transit to change the amount.
//   - We always answer 200 quickly (once the signature check passes) so
//     Stripe doesn't hammer us with retries; failures are logged for
//     investigation instead of surfaced to the caller.
func HandleStripeWebhook(c *gin.Context) {
	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		utils.BadRequest(c, "unable to read request body", nil)
		return
	}

	sigHeader := c.GetHeader("Stripe-Signature")
	if err := services.VerifyStripeWebhookSignature(payload, sigHeader, config.App.StripeWebhookSecret); err != nil {
		log.Printf("[stripe webhook] signature verification failed: %v", err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
		return
	}

	var event map[string]interface{}
	if err := json.Unmarshal(payload, &event); err != nil {
		utils.BadRequest(c, "invalid payload", nil)
		return
	}

	eventType, _ := event["type"].(string)
	dataObj, _ := event["data"].(map[string]interface{})
	obj, _ := dataObj["object"].(map[string]interface{})

	switch eventType {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		sessionID, _ := obj["id"].(string)
		mode, _ := obj["mode"].(string)
		if sessionID == "" {
			break
		}
		if mode == "setup" {
			if err := services.ConfirmStripeSetupSession(sessionID); err != nil {
				log.Printf("[stripe webhook] confirm setup session %s: %v", sessionID, err)
			}
		} else {
			if err := services.ConfirmStripeCheckoutSession(sessionID); err != nil {
				log.Printf("[stripe webhook] confirm session %s: %v", sessionID, err)
			}
		}
	case "checkout.session.expired", "checkout.session.async_payment_failed":
		if sessionID, ok := obj["id"].(string); ok && sessionID != "" {
			if err := services.MarkStripeCheckoutSessionFailed(sessionID, "stripe event: "+eventType); err != nil {
				log.Printf("[stripe webhook] mark session %s failed: %v", sessionID, err)
			}
		}
	case "payment_intent.payment_failed":
		if piID, ok := obj["id"].(string); ok {
			log.Printf("[stripe webhook] payment_intent %s failed", piID)
		}
	default:
		// Unhandled event types are expected and fine to ignore.
	}

	utils.Success(c, http.StatusOK, "received", nil)
}
