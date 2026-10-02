package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/config"
)

// This file talks to Stripe's REST API directly over HTTPS using only the Go
// standard library — no third-party SDK. Two reasons:
//   1. It keeps the dependency surface (and attack surface) small.
//   2. The Stripe secret key is read once from config and only ever placed in
//      the Authorization header of a server-to-server TLS request to
//      api.stripe.com. It is never logged, never echoed back in an API
//      response, and never sent anywhere near the client's browser/app.
//
// Card numbers, CVVs and expiry dates NEVER pass through this backend at
// all — they are typed directly into Stripe's hosted Checkout page (or
// captured by Stripe.js on the frontend), which is what keeps this service
// out of full PCI-DSS scope.

var stripeAPIBase = "https://api.stripe.com/v1"

const stripeAPIVersion = "2024-06-20"

var stripeHTTPClient = &http.Client{Timeout: 20 * time.Second}

// stripeDo performs an authenticated request against the Stripe API and
// returns the decoded JSON body as a generic map.
func stripeDo(method, path string, form url.Values) (map[string]interface{}, error) {
	return stripeDoWithIdempotencyKey(method, path, form, "")
}

func stripeDoWithIdempotencyKey(method, path string, form url.Values, idempotencyKey string) (map[string]interface{}, error) {
	secret := config.App.StripeSecretKey
	if secret == "" {
		return nil, errors.New("stripe is not configured (missing STRIPE_SECRET_KEY)")
	}

	fullURL := stripeAPIBase + path
	var bodyReader io.Reader
	if method == http.MethodGet {
		if form != nil && len(form) > 0 {
			fullURL += "?" + form.Encode()
		}
	} else if form != nil {
		bodyReader = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequest(method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	// HTTP Basic auth with the secret key as username and no password is
	// Stripe's documented server-side auth scheme.
	req.SetBasicAuth(secret, "")
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := stripeHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stripe request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading stripe response: %w", err)
	}

	var result map[string]interface{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("decoding stripe response: %w", err)
		}
	}

	if resp.StatusCode >= 400 {
		msg := fmt.Sprintf("stripe request failed with status %d", resp.StatusCode)
		if e, ok := result["error"].(map[string]interface{}); ok {
			if m, ok := e["message"].(string); ok {
				msg = m
			}
		}
		return result, errors.New(msg)
	}

	return result, nil
}

// CheckoutSessionParams describes a hosted Stripe Checkout session to create
// for a single booking.
type CheckoutSessionParams struct {
	ClientReferenceID string // our booking id, so we can find it again
	CustomerID        string // existing Stripe customer id, if any
	CustomerEmail     string // used when CustomerID is empty
	Amount            int64  // in the smallest currency unit (e.g. cents)
	Currency          string
	ProductName       string
	SuccessURL        string
	CancelURL         string
	// SaveCard asks Stripe to attach the card used to a Customer for future
	// off-session (no-redirect) charges — this is what lets a returning
	// client skip re-entering their card next time.
	SaveCard bool
	Metadata map[string]string
}

// CreateStripeCheckoutSession creates a Stripe-hosted Checkout Session and
// returns its id and the URL the client's browser/app should be redirected
// to in order to complete payment.
func CreateStripeCheckoutSession(p CheckoutSessionParams) (sessionID string, checkoutURL string, err error) {
	if p.Amount <= 0 {
		return "", "", errors.New("checkout amount must be greater than zero")
	}
	currency := strings.ToLower(p.Currency)
	if currency == "" {
		currency = "usd"
	}

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", p.SuccessURL)
	form.Set("cancel_url", p.CancelURL)
	form.Set("client_reference_id", p.ClientReferenceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", currency)
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(p.Amount, 10))
	form.Set("line_items[0][price_data][product_data][name]", p.ProductName)

	if p.CustomerID != "" {
		form.Set("customer", p.CustomerID)
	} else if p.CustomerEmail != "" {
		form.Set("customer_email", p.CustomerEmail)
		form.Set("customer_creation", "always")
	}

	if p.SaveCard {
		form.Set("payment_intent_data[setup_future_usage]", "off_session")
	}

	for k, v := range p.Metadata {
		form.Set("metadata["+k+"]", v)
		form.Set("payment_intent_data[metadata]["+k+"]", v)
	}

	result, err := stripeDo(http.MethodPost, "/checkout/sessions", form)
	if err != nil {
		return "", "", err
	}

	id, _ := result["id"].(string)
	u, _ := result["url"].(string)
	if id == "" || u == "" {
		return "", "", errors.New("stripe did not return a checkout session url")
	}
	return id, u, nil
}

// RetrieveStripeCheckoutSession fetches a Checkout Session, expanding the
// payment intent (payment-mode) or setup intent (setup-mode) and their
// payment method so we can learn what was actually charged/saved and which
// card to remember for next time. Expanding a field that doesn't apply to
// the session's mode is harmless — Stripe just returns it as null.
func RetrieveStripeCheckoutSession(sessionID string) (map[string]interface{}, error) {
	form := url.Values{}
	form.Add("expand[]", "payment_intent")
	form.Add("expand[]", "payment_intent.payment_method")
	form.Add("expand[]", "setup_intent")
	form.Add("expand[]", "setup_intent.payment_method")
	return stripeDo(http.MethodGet, "/checkout/sessions/"+url.PathEscape(sessionID), form)
}

// CreateStripeOffSessionPaymentIntent charges a previously-saved card
// belonging to a Stripe customer without any user interaction. Used for
// returning clients so they don't have to re-enter card details — Stripe or
// the card issuer may still require a one-time authentication step (e.g. an
// OTP/"pin" via the bank's app or SMS) which Stripe manages entirely outside
// of our servers; we only ever see the resulting success/failure status.
func CreateStripeOffSessionPaymentIntent(customerID, paymentMethodID string, amount int64, currency string, metadata map[string]string) (map[string]interface{}, error) {
	if customerID == "" || paymentMethodID == "" {
		return nil, errors.New("customer id and payment method id are required")
	}
	if amount <= 0 {
		return nil, errors.New("amount must be greater than zero")
	}
	curr := strings.ToLower(currency)
	if curr == "" {
		curr = "usd"
	}

	form := url.Values{}
	form.Set("amount", strconv.FormatInt(amount, 10))
	form.Set("currency", curr)
	form.Set("customer", customerID)
	form.Set("payment_method", paymentMethodID)
	form.Set("off_session", "true")
	form.Set("confirm", "true")
	for k, v := range metadata {
		form.Set("metadata["+k+"]", v)
	}

	return stripeDo(http.MethodPost, "/payment_intents", form)
}

// CreateStripeCustomer creates a bare Stripe Customer record (no payment
// method attached yet). Used so a "setup" Checkout Session — used to add a
// card with no charge — has a customer to attach the resulting card to
// (Stripe requires an existing customer for setup-mode Checkout, unlike
// payment-mode which can create one inline).
func CreateStripeCustomer(email, name string) (string, error) {
	form := url.Values{}
	if email != "" {
		form.Set("email", email)
	}
	if name != "" {
		form.Set("name", name)
	}

	result, err := stripeDo(http.MethodPost, "/customers", form)
	if err != nil {
		return "", err
	}
	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return a customer id")
	}
	return id, nil
}

// CreateStripeCheckoutSetupSession creates a hosted Checkout Session in
// "setup" mode: it collects and saves a card for future off-session charges
// WITHOUT charging anything. Used for the standalone "Add New Card" flow
// (as opposed to paying for a specific booking).
func CreateStripeCheckoutSetupSession(customerID, successURL, cancelURL string, metadata map[string]string) (sessionID string, checkoutURL string, err error) {
	if customerID == "" {
		return "", "", errors.New("customer id is required for a setup session")
	}

	form := url.Values{}
	form.Set("mode", "setup")
	form.Set("customer", customerID)
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("payment_method_types[0]", "card")
	for k, v := range metadata {
		form.Set("metadata["+k+"]", v)
	}

	result, err := stripeDo(http.MethodPost, "/checkout/sessions", form)
	if err != nil {
		return "", "", err
	}

	id, _ := result["id"].(string)
	u, _ := result["url"].(string)
	if id == "" || u == "" {
		return "", "", errors.New("stripe did not return a checkout session url")
	}
	return id, u, nil
}

func CreateStripeRefund(paymentIntentID string, amount int64, currency string, metadata map[string]string) (string, error) {
	return CreateStripeRefundWithIdempotencyKey(paymentIntentID, amount, currency, metadata, "")
}

func CreateStripeRefundWithIdempotencyKey(paymentIntentID string, amount int64, currency string, metadata map[string]string, idempotencyKey string) (string, error) {
	if paymentIntentID == "" {
		return "", errors.New("payment intent id is required")
	}
	if amount <= 0 {
		return "", errors.New("refund amount must be greater than zero")
	}

	curr := strings.ToLower(currency)
	if curr == "" {
		curr = "usd"
	}

	form := url.Values{}
	form.Set("payment_intent", paymentIntentID)
	form.Set("amount", strconv.FormatInt(toStripeSmallestUnit(amount, curr), 10))
	for k, v := range metadata {
		form.Set("metadata["+k+"]", v)
	}

	result, err := stripeDoWithIdempotencyKey(http.MethodPost, "/refunds", form, idempotencyKey)
	if err != nil {
		return "", err
	}

	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return a refund id")
	}
	return id, nil
}

// ---------------------------------------------------------------------
// Stripe Connect — cleaner payouts
//
// Cleaners are onboarded as Stripe Connect Express accounts. Express is
// used (rather than us collecting bank account numbers ourselves) because:
//  1. Stripe hosts the KYC/identity-verification flow (Account Links), so
//     sensitive identity documents and raw bank account numbers never touch
//     this backend at all — the same PCI/compliance reasoning already
//     documented on models.Payment applies here to KYC data.
//  2. Stripe handles country-specific payout rail requirements (SEPA,
//     ACH, etc.) for us.
//
// Money flow: platform balance -> Transfer -> connected account balance ->
// Stripe's own scheduled Payout from the connected account to the
// cleaner's bank (Stripe manages that last leg once they're onboarded).
// ---------------------------------------------------------------------

// CreateStripeConnectedAccount creates a new Express connected account for
// a cleaner. Returns the Stripe account id (acct_...) to store on the
// cleaner's BankDetail/profile row.
func CreateStripeConnectedAccount(email, country string) (string, error) {
	if country == "" {
		country = "DE"
	}
	form := url.Values{}
	form.Set("type", "express")
	form.Set("country", strings.ToUpper(country))
	form.Set("email", email)
	form.Set("capabilities[transfers][requested]", "true")
	form.Set("capabilities[card_payments][requested]", "true")

	result, err := stripeDo(http.MethodPost, "/accounts", form)
	if err != nil {
		return "", err
	}
	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return a connected account id")
	}
	return id, nil
}

// CreateStripeCustomAccount creates a Connect "custom" account — unlike
// Express, Custom accounts never redirect the person to a Stripe-hosted
// page; the platform (this backend) collects and submits everything via
// the API directly, so the person never sees the word "Stripe" anywhere.
// Used for the cleaner "add/edit payout account" flow, which validates and
// attaches the bank account entirely server-side.
func CreateStripeCustomAccount(email, country string) (string, error) {
	if country == "" {
		country = "DE"
	}
	form := url.Values{}
	form.Set("type", "custom")
	form.Set("country", strings.ToUpper(country))
	form.Set("email", email)
	form.Set("capabilities[transfers][requested]", "true")
	form.Set("capabilities[card_payments][requested]", "true")
	form.Set("business_type", "individual")

	result, err := stripeDo(http.MethodPost, "/accounts", form)
	if err != nil {
		return "", err
	}
	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return a connected account id")
	}
	return id, nil
}

// UpdateStripeAccountIndividual fills in the minimum identity fields Stripe
// needs on a Custom account, and records ToS acceptance (required before
// Stripe will enable payouts on a Custom account, and — since there's no
// hosted Stripe page for the person to accept it on themselves — must be
// recorded by the platform with the actual person's IP/timestamp, per
// Stripe's "service agreement" requirements for platforms that fully
// control onboarding).
func UpdateStripeAccountIndividual(accountID, firstName, lastName, email, phone, clientIP string) error {
	if accountID == "" {
		return errors.New("stripe account id is required")
	}
	form := url.Values{}
	if firstName != "" {
		form.Set("individual[first_name]", firstName)
	}
	if lastName != "" {
		form.Set("individual[last_name]", lastName)
	}
	if email != "" {
		form.Set("individual[email]", email)
	}
	if phone != "" {
		form.Set("individual[phone]", phone)
	}
	if clientIP != "" {
		form.Set("tos_acceptance[date]", strconv.FormatInt(time.Now().Unix(), 10))
		form.Set("tos_acceptance[ip]", clientIP)
	}
	if len(form) == 0 {
		return nil
	}
	_, err := stripeDo(http.MethodPost, "/accounts/"+accountID, form)
	return err
}

// SetStripeExternalBankAccount attaches (and validates) a bank account on a
// connected account. This is the actual "is this account number real"
// check: Stripe validates the format/checksum (IBAN check digits, routing
// number checksums, etc.) synchronously and returns a descriptive error
// immediately if the details don't check out — that error is safe to show
// directly to the person as "we couldn't verify that account".
//
// Replaces any existing external bank account on the connected account
// (Stripe only pays out to the most recently added default one), so
// "editing" a cleaner's saved account is just calling this again.
func SetStripeExternalBankAccount(accountID, country, currency, accountHolderName, accountNumber string) (string, error) {
	if accountID == "" {
		return "", errors.New("stripe account id is required")
	}
	if accountHolderName == "" || accountNumber == "" {
		return "", errors.New("account holder name and account number are required")
	}
	if country == "" {
		country = "DE"
	}
	if currency == "" {
		currency = "eur"
	}

	form := url.Values{}
	form.Set("external_account[object]", "bank_account")
	form.Set("external_account[country]", strings.ToUpper(country))
	form.Set("external_account[currency]", strings.ToLower(currency))
	form.Set("external_account[account_holder_name]", accountHolderName)
	form.Set("external_account[account_holder_type]", "individual")
	form.Set("external_account[account_number]", accountNumber)
	// default_for_currency ensures this replaces any previously attached
	// account as the one Stripe actually pays out to.
	form.Set("default_for_currency", "true")

	result, err := stripeDo(http.MethodPost, "/accounts/"+accountID+"/external_accounts", form)
	if err != nil {
		return "", err
	}
	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return an external account id")
	}
	return id, nil
}

// CreateStripeAccountOnboardingLink returns a one-time-use hosted URL that
// walks the cleaner through KYC + bank account entry directly on Stripe.
// refreshURL is where Stripe sends them if the link expires (they resume
// by requesting a new one); returnURL is where Stripe sends them after
// they finish (successfully or not — check account status server-side via
// the account.updated webhook / GetStripeConnectedAccountStatus, never
// trust the redirect alone).
func CreateStripeAccountOnboardingLink(accountID, refreshURL, returnURL string) (string, error) {
	if accountID == "" {
		return "", errors.New("stripe account id is required")
	}
	form := url.Values{}
	form.Set("account", accountID)
	form.Set("refresh_url", refreshURL)
	form.Set("return_url", returnURL)
	form.Set("type", "account_onboarding")

	result, err := stripeDo(http.MethodPost, "/account_links", form)
	if err != nil {
		return "", err
	}
	u, _ := result["url"].(string)
	if u == "" {
		return "", errors.New("stripe did not return an onboarding url")
	}
	return u, nil
}

// GetStripeConnectedAccountStatus reports whether a connected account has
// finished onboarding and can actually receive transfers/payouts. Always
// re-check this server-side before releasing money — never assume
// "onboarding completed" just because the client says the redirect
// happened.
func GetStripeConnectedAccountStatus(accountID string) (payoutsEnabled bool, detailsSubmitted bool, err error) {
	if accountID == "" {
		return false, false, errors.New("stripe account id is required")
	}
	result, err := stripeDo(http.MethodGet, "/accounts/"+accountID, nil)
	if err != nil {
		return false, false, err
	}
	payoutsEnabled, _ = result["payouts_enabled"].(bool)
	detailsSubmitted, _ = result["details_submitted"].(bool)
	return payoutsEnabled, detailsSubmitted, nil
}

// CreateStripeTransfer moves funds from the platform's own Stripe balance
// into a cleaner's connected account. This is the actual "pay the cleaner"
// step. idempotencyKey should be a stable value derived from the payout's
// own ID so retried requests (network blip, our own retry logic) can never
// create two transfers for the same payout — Stripe deduplicates any
// request replayed with the same Idempotency-Key within 24h.
func CreateStripeTransfer(destinationAccountID string, amount int64, currency, idempotencyKey string, metadata map[string]string) (string, error) {
	if destinationAccountID == "" {
		return "", errors.New("destination stripe account id is required")
	}
	if amount <= 0 {
		return "", errors.New("transfer amount must be greater than zero")
	}

	curr := strings.ToLower(currency)
	if curr == "" {
		curr = "usd"
	}

	form := url.Values{}
	form.Set("amount", strconv.FormatInt(toStripeSmallestUnit(amount, curr), 10))
	form.Set("currency", curr)
	form.Set("destination", destinationAccountID)
	for k, v := range metadata {
		form.Set("metadata["+k+"]", v)
	}

	result, err := stripeDoWithIdempotency(http.MethodPost, "/transfers", form, idempotencyKey)
	if err != nil {
		return "", err
	}
	id, _ := result["id"].(string)
	if id == "" {
		return "", errors.New("stripe did not return a transfer id")
	}
	return id, nil
}

// stripeDoWithIdempotency is stripeDo plus Stripe's Idempotency-Key header,
// used for any call that moves real money (transfers) so a retried request
// can never double-charge/double-pay.
func stripeDoWithIdempotency(method, path string, form url.Values, idempotencyKey string) (map[string]interface{}, error) {
	secret := config.App.StripeSecretKey
	if secret == "" {
		return nil, errors.New("stripe is not configured (missing STRIPE_SECRET_KEY)")
	}

	fullURL := stripeAPIBase + path
	var bodyReader io.Reader
	if form != nil {
		bodyReader = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequest(method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(secret, "")
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := stripeHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stripe request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading stripe response: %w", err)
	}

	var result map[string]interface{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, fmt.Errorf("decoding stripe response: %w", err)
		}
	}

	if resp.StatusCode >= 400 {
		msg := "stripe request failed"
		if errObj, ok := result["error"].(map[string]interface{}); ok {
			if m, ok := errObj["message"].(string); ok && m != "" {
				msg = m
			}
		}
		return nil, fmt.Errorf("stripe error (%d): %s", resp.StatusCode, msg)
	}

	return result, nil
}

// VerifyStripeWebhookSignature implements Stripe's documented webhook
// signature scheme: the `Stripe-Signature` header contains a timestamp and
// an HMAC-SHA256 signature of "{timestamp}.{raw body}" keyed with the
// webhook signing secret. This is what stops anyone but Stripe from calling
// our webhook endpoint and pretending a booking was paid for.
func VerifyStripeWebhookSignature(payload []byte, sigHeader string, secret string) error {
	if secret == "" {
		return errors.New("stripe webhook secret not configured")
	}
	if sigHeader == "" {
		return errors.New("missing Stripe-Signature header")
	}

	var timestamp, v1Sig string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			timestamp = kv[1]
		case "v1":
			v1Sig = kv[1]
		}
	}
	if timestamp == "" || v1Sig == "" {
		return errors.New("malformed Stripe-Signature header")
	}

	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("invalid timestamp in Stripe-Signature header")
	}
	// Reject old signatures to make replay attacks (someone capturing and
	// resending a legitimate webhook body later) ineffective.
	if age := time.Since(time.Unix(ts, 0)); age > 5*time.Minute || age < -5*time.Minute {
		return errors.New("stripe webhook timestamp outside of tolerance")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "." + string(payload)))
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(v1Sig)) {
		return errors.New("stripe webhook signature mismatch")
	}
	return nil
}
