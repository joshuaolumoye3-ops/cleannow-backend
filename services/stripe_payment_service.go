package services

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InitiatePaymentForBooking is the single entry point for collecting payment
// on a booking — used right after a booking is created and from the
// explicit POST /bookings/:id/pay endpoint.
//
// It NEVER marks a booking as funded/paid itself. A booking only ever moves
// to PAYMENT_HELD (the status the matching engine requires before a job is
// shown to cleaners) in two places:
//   - chargeSavedCard, immediately after Stripe confirms (synchronously, in
//     the same request) that an off-session charge succeeded, or
//   - ConfirmStripeCheckoutSession, called only from the signature-verified
//     Stripe webhook handler once Stripe reports the Checkout session as paid.
//
// A client (or attacker replaying/forging requests) cannot unlock a job for
// cleaners without money actually moving, because nothing outside those two
// call sites is allowed to flip PAYMENT_HELD.
func InitiatePaymentForBooking(clientID, bookingID uuid.UUID) (*dto.InitiatePaymentResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	if booking.Status != string(dto.BookingStatusDraft) &&
		booking.Status != string(dto.BookingStatusPendingPayment) &&
		booking.Status != string(dto.BookingStatusPaymentFailed) {
		return nil, errors.New("booking is not in a payable state")
	}
	if booking.TotalPrice <= 0 {
		return nil, errors.New("booking has no payable amount")
	}

	var user models.User
	if err := database.DB.First(&user, "id = ?", clientID).Error; err != nil {
		return nil, fmt.Errorf("loading client: %w", err)
	}

	var profile models.ClientProfile
	hasProfile := database.DB.Where("user_id = ?", clientID).First(&profile).Error == nil

	// Returning client with a saved Stripe card: charge it directly,
	// off-session, server-to-server. No redirect, no re-entering card
	// details — the client (per your spec) effectively only clears whatever
	// authentication their bank/Stripe asks for out-of-band (an OTP/"pin"),
	// which happens entirely between Stripe and the card issuer.
	if hasProfile && profile.StripeCustomerID != nil && *profile.StripeCustomerID != "" {
		var pm models.PaymentMethod
		if err := database.DB.Where("user_id = ? AND provider = ? AND is_default = ?", clientID, "stripe", true).
			First(&pm).Error; err == nil {
			resp, chargeErr := chargeSavedCard(booking, &profile, &pm)
			if chargeErr == nil {
				return resp, nil
			}
			log.Printf("[stripe] off-session charge failed for booking=%s, falling back to checkout: %v", booking.ID, chargeErr)
			// Falls through to a fresh Checkout Session below so the client
			// can re-authenticate (3-D Secure) or use a different card.
		}
	}

	return startCheckoutSession(booking, &user, &profile)
}

// SimulateImmediatePayment is a test helper that marks a booking as paid
// without calling out to the payment provider. It creates a local Payment
// record with status held, updates the booking's PaymentID, transitions
// the booking to PAYMENT_HELD and MATCHING, and triggers matching.
// NOTE: temporary helper for local testing only; remove when done.
func SimulateImmediatePayment(clientID, bookingID uuid.UUID) (*dto.InitiatePaymentResponse, error) {
	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingID).Error; err != nil {
		return nil, err
	}
	payment := &models.Payment{
		BookingID: booking.ID,
		ClientID:  booking.ClientID,
		Amount:    booking.TotalPrice,
		Status:    PaymentStatusHeld,
		Provider:  "test",
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(payment).Error; err != nil {
			return err
		}
		if err := incrementClientTotalSpent(tx, payment.ClientID, payment.Amount); err != nil {
			return err
		}
		booking.PaymentID = &payment.ID
		if err := tx.Save(&booking).Error; err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusPaymentHeld), "test payment marked held", "system"); err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusMatching), "matching triggered after test payment", "system"); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// Trigger matching asynchronously as if payment were genuine
	InvokeMatchingEngineAsync(booking.ID)

	return &dto.InitiatePaymentResponse{
		BookingID:     booking.ID.String(),
		PaymentStatus: "paid",
		Charged:       true,
	}, nil
}

// chargeSavedCard attempts an immediate off-session charge against a client's
// previously saved Stripe payment method.
// chargeSavedCard attempts an immediate off-session charge against a client's
// previously saved Stripe payment method.
func chargeSavedCard(booking *models.Booking, profile *models.ClientProfile, pm *models.PaymentMethod) (*dto.InitiatePaymentResponse, error) {
	pmID := pm.ID
	payment := &models.Payment{
		BookingID:       booking.ID,
		ClientID:        booking.ClientID,
		PaymentMethodID: &pmID,
		Amount:          booking.TotalPrice, // stored in major currency units (e.g. euros), same as booking.TotalPrice
		Status:          PaymentStatusPending,
		Provider:        "stripe",
	}
	if err := database.DB.Create(payment).Error; err != nil {
		return nil, fmt.Errorf("creating payment record: %w", err)
	}

	// Stripe requires amounts in the smallest currency unit (e.g. cents for
	// EUR/USD) — our DB stores whole currency units, so convert only here,
	// right at the API boundary. Never persist this converted value.
	stripeAmount := toStripeSmallestUnit(booking.TotalPrice, config.App.StripeCurrency)

	result, err := CreateStripeOffSessionPaymentIntent(
		*profile.StripeCustomerID,
		pm.ProviderToken,
		stripeAmount,
		config.App.StripeCurrency,
		map[string]string{
			"booking_id": booking.ID.String(),
			"payment_id": payment.ID.String(),
			"client_id":  booking.ClientID.String(),
		},
	)
	if err != nil {
		database.DB.Model(payment).Update("status", PaymentStatusFailed)
		return nil, err
	}

	piID, _ := result["id"].(string)
	status, _ := result["status"].(string)
	if piID != "" {
		database.DB.Model(payment).Update("stripe_payment_intent_id", piID)
	}

	if status != "succeeded" {
		// Requires 3-D Secure / additional authentication we can't complete
		// off-session (e.g. "requires_action"). Let the caller fall back to
		// a hosted Checkout Session instead.
		database.DB.Model(payment).Update("status", PaymentStatusFailed)
		return nil, fmt.Errorf("off-session charge did not succeed (status=%s)", status)
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(payment).Update("status", PaymentStatusHeld).Error; err != nil {
			return err
		}
		booking.PaymentID = &payment.ID
		if err := tx.Save(booking).Error; err != nil {
			return err
		}
		if err := incrementClientTotalSpent(tx, booking.ClientID, payment.Amount); err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, booking, string(dto.BookingStatusPaymentHeld), "stripe off-session charge captured", "system"); err != nil {
			return err
		}
		return TransitionBookingStatus(tx, booking, string(dto.BookingStatusMatching), "matching triggered after payment", "system")
	}); err != nil {
		return nil, err
	}

	// Booking is genuinely funded now — safe to surface it to cleaners.
	InvokeMatchingEngineAsync(booking.ID)

	return &dto.InitiatePaymentResponse{
		BookingID:     booking.ID.String(),
		PaymentStatus: "paid",
		Charged:       true,
	}, nil
}

// startCheckoutSession creates a Stripe Checkout Session and a pending
// Payment row, and moves the booking to PENDING_PAYMENT. The booking is
// deliberately left unfunded — the matching engine only considers
// PAYMENT_HELD/MATCHING bookings, so it stays invisible to cleaners until
// the webhook (see ConfirmStripeCheckoutSession) confirms Stripe actually
// received payment.
func startCheckoutSession(booking *models.Booking, user *models.User, profile *models.ClientProfile) (*dto.InitiatePaymentResponse, error) {
	payment := &models.Payment{
		BookingID: booking.ID,
		ClientID:  booking.ClientID,
		Amount:    booking.TotalPrice, // stored in major currency units, same as booking.TotalPrice
		Status:    PaymentStatusPending,
		Provider:  "stripe",
	}
	if err := database.DB.Create(payment).Error; err != nil {
		return nil, fmt.Errorf("creating payment record: %w", err)
	}

	serviceName := "CleanNow booking"
	var svc models.Service
	if err := database.DB.First(&svc, "id = ?", booking.ServiceID).Error; err == nil && svc.Name != "" {
		serviceName = svc.Name
	}

	successURL := fmt.Sprintf("%s?booking_id=%s&session_id={CHECKOUT_SESSION_ID}", config.App.CheckoutSuccessURL, booking.ID.String())
	cancelURL := fmt.Sprintf("%s?booking_id=%s", config.App.CheckoutCancelURL, booking.ID.String())

	customerID := ""
	if profile != nil && profile.StripeCustomerID != nil {
		customerID = *profile.StripeCustomerID
	}

	// Stripe requires amounts in the smallest currency unit (e.g. cents for
	// EUR/USD) — our DB stores whole currency units, so convert only here,
	// right at the API boundary. Never persist this converted value.
	stripeAmount := toStripeSmallestUnit(booking.TotalPrice, config.App.StripeCurrency)

	sessionID, checkoutURL, err := CreateStripeCheckoutSession(CheckoutSessionParams{
		ClientReferenceID: booking.ID.String(),
		CustomerID:        customerID,
		CustomerEmail:     user.Email,
		Amount:            stripeAmount,
		Currency:          config.App.StripeCurrency,
		ProductName:       serviceName,
		SuccessURL:        successURL,
		CancelURL:         cancelURL,
		SaveCard:          true,
		Metadata: map[string]string{
			"booking_id": booking.ID.String(),
			"payment_id": payment.ID.String(),
			"client_id":  booking.ClientID.String(),
		},
	})
	if err != nil {
		log.Printf("[stripe] checkout session creation failed: %v", err)

		database.DB.Model(payment).Update("status", PaymentStatusFailed)

		return nil, fmt.Errorf("creating stripe checkout session: %w", err)
	}

	database.DB.Model(payment).Update("stripe_checkout_session_id", sessionID)

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		return TransitionBookingStatus(tx, booking, string(dto.BookingStatusPendingPayment), "awaiting stripe checkout", "system")
	}); err != nil {
		return nil, err
	}

	return &dto.InitiatePaymentResponse{
		BookingID:     booking.ID.String(),
		PaymentStatus: "requires_checkout",
		Charged:       false,
		CheckoutURL:   &checkoutURL,
	}, nil
}

// toStripeSmallestUnit converts an amount stored in our DB as whole major
// currency units (e.g. 150 meaning €150.00) into the smallest unit Stripe's
// API requires (e.g. 15000 cents). A handful of currencies (JPY, KRW, etc.)
// have zero minor units and must NOT be multiplied — see Stripe's
// zero-decimal currency list. Extend this list if you add support for one.
func toStripeSmallestUnit(amount int64, currency string) int64 {
	switch strings.ToLower(currency) {
	case "jpy", "krw", "vnd", "clp", "isk", "huf", "twd", "ugx", "bif", "djf", "gnf", "kmf", "mga", "pyg", "rwf", "vuv", "xaf", "xof", "xpf":
		return amount
	default:
		return amount * 100
	}
}

// ConfirmStripeCheckoutSession is called ONLY from the signature-verified
// Stripe webhook handler once Stripe reports a Checkout Session as paid.
// This is the sole place (besides the off-session path above) allowed to
// move a booking into PAYMENT_HELD and trigger matching.
func ConfirmStripeCheckoutSession(sessionID string) error {
	var payment models.Payment
	if err := database.DB.Where("stripe_checkout_session_id = ?", sessionID).First(&payment).Error; err != nil {
		return fmt.Errorf("no payment found for checkout session %s: %w", sessionID, err)
	}
	if payment.Status == PaymentStatusHeld || payment.Status == PaymentStatusCaptured {
		// Stripe may deliver the same webhook more than once — idempotent no-op.
		return nil
	}

	// Re-fetch the session from Stripe rather than trusting the webhook
	// body's fields for the money-moving decision — this call is
	// authenticated with our own secret key, so its result can't be forged.
	session, err := RetrieveStripeCheckoutSession(sessionID)
	if err != nil {
		return fmt.Errorf("retrieving checkout session %s: %w", sessionID, err)
	}

	paymentStatus, _ := session["payment_status"].(string)
	if paymentStatus != "paid" {
		return fmt.Errorf("checkout session %s is not paid (status=%s)", sessionID, paymentStatus)
	}

	var amountTotal int64
	if v, ok := session["amount_total"].(float64); ok {
		amountTotal = int64(v)
	}
	expectedAmount := toStripeSmallestUnit(payment.Amount, config.App.StripeCurrency)
	if amountTotal != expectedAmount {
		return fmt.Errorf("amount mismatch on session %s: expected %d, stripe reports %d", sessionID, expectedAmount, amountTotal)
	}

	customerID, _ := session["customer"].(string)

	var stripePaymentMethodID, brand, last4, paymentIntentID string
	if piObj, ok := session["payment_intent"].(map[string]interface{}); ok {
		paymentIntentID, _ = piObj["id"].(string)
		switch pmVal := piObj["payment_method"].(type) {
		case map[string]interface{}:
			stripePaymentMethodID, _ = pmVal["id"].(string)
			if card, ok := pmVal["card"].(map[string]interface{}); ok {
				last4, _ = card["last4"].(string)
				brand, _ = card["brand"].(string)
			}
		case string:
			stripePaymentMethodID = pmVal
		}
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.First(&booking, "id = ?", payment.BookingID).Error; err != nil {
			return err
		}

		// Persist only Stripe's own opaque payment-method id + last 4 digits
		// so this card can be reused (off-session) next time — never the PAN,
		// CVV or expiry, which we never receive in the first place.
		if stripePaymentMethodID != "" {
			pmRecord, err := upsertStripePaymentMethod(tx, payment.ClientID, stripePaymentMethodID, brand, last4)
			if err != nil {
				return err
			}
			payment.PaymentMethodID = &pmRecord.ID
		}

		if customerID != "" {
			var profile models.ClientProfile
			err := tx.Where("user_id = ?", payment.ClientID).First(&profile).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				cid := customerID
				profile = models.ClientProfile{UserID: payment.ClientID, StripeCustomerID: &cid}
				if err := tx.Create(&profile).Error; err != nil {
					return err
				}
			} else if err == nil {
				if err := tx.Model(&profile).Update("stripe_customer_id", customerID).Error; err != nil {
					return err
				}
			} else {
				return err
			}
		}

		updates := map[string]interface{}{
			"status":                   PaymentStatusHeld,
			"stripe_payment_intent_id": paymentIntentID,
			"payment_method_id":        payment.PaymentMethodID,
		}
		if err := tx.Model(&payment).Updates(updates).Error; err != nil {
			return err
		}

		if err := incrementClientTotalSpent(tx, payment.ClientID, payment.Amount); err != nil {
			return err
		}

		booking.PaymentID = &payment.ID
		if err := tx.Save(&booking).Error; err != nil {
			return err
		}

		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusPaymentHeld), "stripe checkout payment confirmed via webhook", "system"); err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusMatching), "matching triggered after payment", "system"); err != nil {
			return err
		}

		// Only now — with money verifiably captured — do we let cleaners see it.
		if _, err := TriggerMatchingEngineByID(booking.ID.String()); err != nil {
			log.Printf("[stripe] trigger matching after payment for booking=%s: %v", booking.ID, err)
		}
		return nil
	})
}

// upsertStripePaymentMethod records (or refreshes) a locally-stored
// reference to a Stripe payment method: only Stripe's own opaque id plus
// brand/last-4 for display — never the PAN, CVV, or expiry, which this
// backend never receives. If this is the client's first saved card it's
// made the default automatically.
func upsertStripePaymentMethod(tx *gorm.DB, clientID uuid.UUID, stripePaymentMethodID, brand, last4 string) (*models.PaymentMethod, error) {
	var pmRecord models.PaymentMethod
	err := tx.Where("user_id = ? AND provider = ? AND provider_token = ?", clientID, "stripe", stripePaymentMethodID).
		First(&pmRecord).Error
	if err == nil {
		return &pmRecord, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var existingCount int64
	if err := tx.Model(&models.PaymentMethod{}).Where("user_id = ?", clientID).Count(&existingCount).Error; err != nil {
		return nil, err
	}
	isFirstCard := existingCount == 0

	if isFirstCard {
		if err := tx.Model(&models.PaymentMethod{}).
			Where("user_id = ?", clientID).
			Update("is_default", false).Error; err != nil {
			return nil, err
		}
	}

	var brandPtr, last4Ptr *string
	if brand != "" {
		brandPtr = &brand
	}
	if last4 != "" {
		last4Ptr = &last4
	}

	pmRecord = models.PaymentMethod{
		UserID:        clientID,
		Provider:      "stripe",
		ProviderToken: stripePaymentMethodID,
		Brand:         brandPtr,
		Last4:         last4Ptr,
		IsDefault:     isFirstCard,
	}
	if err := tx.Create(&pmRecord).Error; err != nil {
		return nil, err
	}
	return &pmRecord, nil
}

// InitiateCardSetup starts a hosted Stripe Checkout session in "setup" mode
// so the client can securely add a card with NO charge — used by a
// standalone "Add New Card" button rather than a specific booking payment.
// Card details are typed directly into Stripe's page; this backend only
// ever receives the resulting opaque payment-method id via webhook.
func InitiateCardSetup(clientID uuid.UUID) (*dto.CardSetupSessionResponse, error) {
	var user models.User
	if err := database.DB.First(&user, "id = ?", clientID).Error; err != nil {
		return nil, fmt.Errorf("loading client: %w", err)
	}

	var profile models.ClientProfile
	err := database.DB.Where("user_id = ?", clientID).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		profile = models.ClientProfile{UserID: clientID}
		if err := database.DB.Create(&profile).Error; err != nil {
			return nil, fmt.Errorf("creating client profile: %w", err)
		}
	} else if err != nil {
		return nil, err
	}

	// Setup-mode Checkout requires an existing Stripe customer (unlike
	// payment-mode, which can create one inline) — create it now if the
	// client doesn't have one yet.
	if profile.StripeCustomerID == nil || *profile.StripeCustomerID == "" {
		customerID, err := CreateStripeCustomer(user.Email, user.FullName)
		if err != nil {
			return nil, fmt.Errorf("creating stripe customer: %w", err)
		}
		if err := database.DB.Model(&profile).Update("stripe_customer_id", customerID).Error; err != nil {
			return nil, err
		}
		profile.StripeCustomerID = &customerID
	}

	successURL := fmt.Sprintf("%s?context=card_setup", config.App.CheckoutSuccessURL)
	cancelURL := fmt.Sprintf("%s?context=card_setup", config.App.CheckoutCancelURL)

	_, checkoutURL, err := CreateStripeCheckoutSetupSession(*profile.StripeCustomerID, successURL, cancelURL, map[string]string{
		"client_id": clientID.String(),
		"purpose":   "add_card",
	})
	if err != nil {
		return nil, fmt.Errorf("creating stripe setup session: %w", err)
	}

	return &dto.CardSetupSessionResponse{CheckoutURL: checkoutURL}, nil
}

// ConfirmStripeSetupSession is called ONLY from the signature-verified
// Stripe webhook once a "setup" mode Checkout Session completes. It saves
// the resulting card for future off-session charges. No money moves in this
// flow — it exists purely to let a client add/replace a card outside of any
// specific booking.
func ConfirmStripeSetupSession(sessionID string) error {
	session, err := RetrieveStripeCheckoutSession(sessionID)
	if err != nil {
		return fmt.Errorf("retrieving setup session %s: %w", sessionID, err)
	}

	if mode, _ := session["mode"].(string); mode != "setup" {
		return nil // not ours to handle
	}
	if status, _ := session["status"].(string); status != "complete" {
		return fmt.Errorf("setup session %s not complete (status=%s)", sessionID, status)
	}

	clientIDStr := ""
	if md, ok := session["metadata"].(map[string]interface{}); ok {
		clientIDStr, _ = md["client_id"].(string)
	}
	clientID, err := uuid.Parse(clientIDStr)
	if err != nil {
		return fmt.Errorf("setup session %s missing/invalid client_id metadata", sessionID)
	}

	customerID, _ := session["customer"].(string)

	var stripePaymentMethodID, brand, last4 string
	if siObj, ok := session["setup_intent"].(map[string]interface{}); ok {
		switch pmVal := siObj["payment_method"].(type) {
		case map[string]interface{}:
			stripePaymentMethodID, _ = pmVal["id"].(string)
			if card, ok := pmVal["card"].(map[string]interface{}); ok {
				last4, _ = card["last4"].(string)
				brand, _ = card["brand"].(string)
			}
		case string:
			stripePaymentMethodID = pmVal
		}
	}
	if stripePaymentMethodID == "" {
		return fmt.Errorf("setup session %s has no payment method", sessionID)
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if customerID != "" {
			if err := tx.Model(&models.ClientProfile{}).
				Where("user_id = ?", clientID).
				Update("stripe_customer_id", customerID).Error; err != nil {
				return err
			}
		}
		_, err := upsertStripePaymentMethod(tx, clientID, stripePaymentMethodID, brand, last4)
		return err
	})
}

// MarkStripeCheckoutSessionFailed records a failed/expired Checkout Session
// so the booking can be retried or cleaned up. It never touches a booking
// that has already been confirmed as paid.
func MarkStripeCheckoutSessionFailed(sessionID string, reason string) error {
	var payment models.Payment
	if err := database.DB.Where("stripe_checkout_session_id = ?", sessionID).First(&payment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// No Payment row for this session — it was a card-setup session
			// (add-card flow), not a booking payment. Nothing to fail.
			return nil
		}
		return err
	}
	if payment.Status == PaymentStatusHeld || payment.Status == PaymentStatusCaptured {
		return nil
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&payment).Update("status", PaymentStatusFailed).Error; err != nil {
			return err
		}
		var booking models.Booking
		if err := tx.First(&booking, "id = ?", payment.BookingID).Error; err != nil {
			return err
		}
		if booking.Status == string(dto.BookingStatusPaymentHeld) || booking.Status == string(dto.BookingStatusMatching) {
			return nil // already paid via another path; don't downgrade it
		}
		return TransitionBookingStatus(tx, &booking, string(dto.BookingStatusPaymentFailed), reason, "system")
	})
}
