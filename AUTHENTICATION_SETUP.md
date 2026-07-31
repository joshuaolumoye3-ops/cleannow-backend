# Backend Authentication Security & Setup

## Current Status

### ✅ Implemented
- JWT-based authentication with access and refresh tokens
- Email verification with OTP
- Password reset with OTP
- Secure token storage with hashing
- Google and Apple OAuth endpoints (stubs)
- Token refresh endpoint with validation
- User suspension and account deactivation
- Multi-device support (separate refresh tokens)

### 🔄 In Progress / TODO
- Email service integration (OTP delivery)
- SMS service integration (optional)
- Rate limiting on auth endpoints
- Request signing/validation
- Two-factor authentication
- Webhook signature verification

## Security Architecture

### Token Strategy

**Access Token (JWT)**
- Expiry: 15 minutes (configurable)
- Claims: user_id, role, iat, exp
- Storage: Memory only (frontend)
- Security: HMAC-SHA256

**Refresh Token (JWT + DB)**
- Expiry: 7 days (configurable)
- Claims: user_id, role, iat, exp
- Storage: Hashed in database
- Security: HMAC-SHA256 + bcrypt hash

### Database Schema

```go
// User
- ID (UUID)
- Email (unique)
- PasswordHash (bcrypt)
- FullName
- Phone
- Role (enum: client, cleaner, admin)
- EmailVerified (bool)
- IsActive (bool)
- SuspensionReason (nullable)
- Provider (local, google, apple)
- ProviderID (for social auth)

// OTPCode
- ID (autoincrement)
- UserID (FK)
- Code (6-digit numeric)
- Purpose (email_verify, password_reset)
- ExpiresAt
- Used (bool)

// RefreshToken
- ID (autoincrement)
- UserID (FK)
- TokenHash (bcrypt)
- ExpiresAt
```

## Configuration

### Environment Variables (.env)

```bash
# JWT Configuration
JWT_ACCESS_SECRET=your-secret-key-min-32-chars
JWT_REFRESH_SECRET=another-secret-key-min-32-chars
JWT_ACCESS_EXPIRY_MINUTES=15
JWT_REFRESH_EXPIRY_DAYS=7

# OTP Configuration
OTP_EXPIRY_MINUTES=10
OTP_LENGTH=6

# Email Configuration
SMTP_HOST=smtp.your-provider.com
SMTP_PORT=587
SMTP_USER=your-email@example.com
SMTP_PASSWORD=your-password
SMTP_FROM=noreply@cleannow.app

# Rate Limiting
RATE_LIMIT_REGISTER=5           # 5 registrations per IP per hour
RATE_LIMIT_LOGIN=10             # 10 login attempts per IP per hour
RATE_LIMIT_OTP=3                # 3 OTP attempts per email per 10 mins
```

### Go Implementation Points

#### 1. Password Hashing (✅ Implemented)
```go
import "golang.org/x/crypto/bcrypt"

hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
```

#### 2. JWT Token Generation (✅ Implemented)
```go
import "github.com/golang-jwt/jwt/v5"

claims := &Claims{
    UserID: user.ID.String(),
    Role:   string(user.Role),
    RegisteredClaims: jwt.RegisteredClaims{
        ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute * 15)),
        IssuedAt:  jwt.NewNumericDate(time.Now()),
    },
}
token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
signedToken, _ := token.SignedString([]byte(secret))
```

#### 3. Token Refresh Flow (✅ Implemented)
- Client sends refresh token
- Server validates refresh token signature
- Server checks if token hash exists in DB
- Server checks if token is not expired
- Server generates new access token
- Return new access token

#### 4. Email Sending (🔄 TODO)
```go
// Current: Logs to console
// TODO: Implement real email service

func sendOTP(user *models.User, purpose string) error {
    // TODO: Integrate with SendGrid, AWS SES, or similar
    code, _ := utils.GenerateOTP()
    // Send via email service
    // Log: user.Email, purpose, code, expiry
}
```

#### 5. Rate Limiting (🔄 TODO)
```go
// Add middleware for rate limiting
import "github.com/gin-contrib/cors"

// Example: Use redis-based rate limiter
func RateLimitMiddleware(limit int, window time.Duration) gin.HandlerFunc {
    // Implement based on IP address
    // Store in Redis or in-memory
    return func(c *gin.Context) {
        // Check limit, abort if exceeded
    }
}
```

## API Endpoints

### Authentication Endpoints

#### POST /api/v1/auth/register
**Security**: Public, Rate Limited
**Body**:
```json
{
  "email": "user@example.com",
  "password": "SecurePassword123",
  "full_name": "John Doe",
  "phone": "+1234567890",
  "role": "client"
}
```
**Response (201)**:
```json
{
  "success": true,
  "message": "registered successfully — check your email for the OTP",
  "data": {
    "id": "uuid",
    "email": "user@example.com"
  }
}
```
**Errors**:
- 409: Email already registered
- 400: Invalid input

#### POST /api/v1/auth/verify-email
**Security**: Public, Rate Limited
**Body**:
```json
{
  "email": "user@example.com",
  "otp_code": "123456"
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "email verified successfully",
  "data": null
}
```
**Errors**:
- 400: Invalid or expired OTP

#### POST /api/v1/auth/resend-otp
**Security**: Public, Rate Limited (3 per 10 mins)
**Body**:
```json
{
  "email": "user@example.com"
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "OTP resent — check your email",
  "data": null
}
```

#### POST /api/v1/auth/login
**Security**: Public, Rate Limited
**Body**:
```json
{
  "email": "user@example.com",
  "password": "SecurePassword123"
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "login successful",
  "data": {
    "access_token": "eyJhbG...",
    "refresh_token": "eyJhbG...",
    "user": {
      "id": "uuid",
      "email": "user@example.com",
      "role": "client",
      "name": "John Doe"
    }
  }
}
```
**Errors**:
- 403: Email not verified
- 403: Account suspended
- 401: Invalid credentials

#### POST /api/v1/auth/refresh-token
**Security**: Public
**Body**:
```json
{
  "refresh_token": "eyJhbG..."
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "token refreshed",
  "data": {
    "access_token": "eyJhbG..."
  }
}
```
**Errors**:
- 401: Invalid or expired refresh token

#### POST /api/v1/auth/forgot-password
**Security**: Public, Rate Limited, No email enumeration
**Body**:
```json
{
  "email": "user@example.com"
}
```
**Response (200)**: Always returns 200 for security
```json
{
  "success": true,
  "message": "if that email is registered you will receive a reset code",
  "data": null
}
```

#### POST /api/v1/auth/reset-password
**Security**: Public, Rate Limited
**Body**:
```json
{
  "email": "user@example.com",
  "otp_code": "123456",
  "new_password": "NewSecurePassword123"
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "password reset successful",
  "data": null
}
```
**Errors**:
- 400: Invalid OTP
- 400: Password too weak

#### POST /api/v1/auth/logout
**Security**: Protected (requires access token)
**Body**:
```json
{
  "refresh_token": "eyJhbG..."
}
```
**Response (200)**:
```json
{
  "success": true,
  "message": "logged out successfully",
  "data": null
}
```

#### POST /api/v1/auth/google
**Security**: Public
**Body**:
```json
{
  "id_token": "eyJhbG..."
}
```
**Response (200)**: Same as login response
**Status**: 🔄 TODO - Implement Google OAuth verification

#### POST /api/v1/auth/apple
**Security**: Public
**Body**:
```json
{
  "identity_token": "eyJhbG..."
}
```
**Response (200)**: Same as login response
**Status**: 🔄 TODO - Implement Apple OAuth verification

## Security Checklist

### ✅ Implemented
- [ ] HTTPS/TLS for all endpoints
- [ ] Password hashing with bcrypt
- [ ] JWT token validation
- [ ] OTP single-use validation
- [ ] Refresh token hashing in DB
- [ ] Account suspension checks
- [ ] Email verification requirement
- [ ] Generic error messages (no email enumeration)
- [ ] Token rotation support

### 🔄 TODO
- [ ] Rate limiting on all auth endpoints
- [ ] Email service integration
- [ ] SMS service integration (optional)
- [ ] CORS properly configured
- [ ] HTTPS strict mode in production
- [ ] Request signing for API security
- [ ] Audit logging for auth events
- [ ] Two-factor authentication
- [ ] Device fingerprinting
- [ ] Geo-blocking if needed
- [ ] Certificate pinning (mobile)
- [ ] WAF rules for auth endpoints

## Testing

### Unit Tests to Add
```go
// password_test.go
func TestPasswordHashing(t *testing.T) {
    pwd := "SecurePassword123"
    hash, _ := utils.HashPassword(pwd)
    assert.True(t, utils.CheckPasswordHash(pwd, hash))
    assert.False(t, utils.CheckPasswordHash("WrongPassword", hash))
}

// token_test.go
func TestTokenGeneration(t *testing.T) {
    user := &models.User{ID: uuid.New(), Role: models.RoleClient}
    token, _ := generateAccessToken(user)
    claims, _ := parseToken(token, config.App.JWTAccessSecret)
    assert.Equal(t, user.ID.String(), claims.UserID)
}

// otp_test.go
func TestOTPValidation(t *testing.T) {
    user := &models.User{ID: uuid.New(), Email: "test@example.com"}
    database.DB.Create(user)
    sendOTP(user, "email_verify")
    // Verify OTP works
    // Test expiry
    // Test single-use
}
```

### Integration Tests
1. Complete registration flow with email verification
2. Login with various error conditions
3. Token refresh before and after expiry
4. Password reset flow
5. Account suspension blocks login
6. Multiple concurrent token refreshes

### Load Testing
```bash
# Use tools like k6, Apache Bench, or Vegeta
k6 run --vus 100 --duration 30s auth-test.js
```

## Monitoring & Logging

### Events to Log
```go
// Log all authentication events
type AuthEvent struct {
    Event     string    // "register", "login", "verify_email", "logout"
    UserID    string
    Email     string
    IP        string
    Success   bool
    ErrorMsg  string
    Timestamp time.Time
}

// Log to structured logging system
log.WithFields(log.Fields{
    "event": "login_success",
    "user_id": userID,
    "role": user.Role,
}).Info("User logged in")
```

### Alerts to Set Up
- Multiple failed login attempts from same IP (suspicious)
- High error rates on auth endpoints
- Unusual registration patterns
- Token refresh failures
- Database connection issues

## Production Deployment Checklist

- [ ] Set strong JWT secrets (min 32 characters)
- [ ] Enable HTTPS with valid certificates
- [ ] Configure CORS properly for your domain
- [ ] Set up email service (SendGrid, AWS SES, etc.)
- [ ] Configure rate limiting (Redis recommended)
- [ ] Enable database backups
- [ ] Set up monitoring and alerts
- [ ] Configure audit logging
- [ ] Enable HSTS headers
- [ ] Set security headers (CSP, X-Frame-Options, etc.)
- [ ] Regular security audits
- [ ] Keep dependencies updated

## Quick Start

1. **Setup environment**:
   ```bash
   cp .env.example .env
   # Edit .env with your values
   ```

2. **Run migrations**:
   ```bash
   go run cmd/migrate/main.go
   ```

3. **Start server**:
   ```bash
   go run cmd/server/main.go
   ```

4. **Test endpoint**:
   ```bash
   curl -X POST http://localhost:8080/api/v1/auth/register \
     -H "Content-Type: application/json" \
     -d '{"email":"test@example.com","password":"Test123456","full_name":"Test User","phone":"+1234567890","role":"client"}'
   ```

## Support & Troubleshooting

### Common Issues

**"invalid email" error on registration**
- Check email format validation
- Ensure unique constraint on email
- Verify database connection

**OTP not working**
- Check if email service is configured
- Look at logs for OTP codes (currently printed to logs)
- Verify OTP expiry time
- Check if OTP is marked as used

**Token refresh fails**
- Verify refresh token hasn't expired
- Check database connection
- Ensure token hash is correct
- Look for concurrent refresh attempts

**CORS errors on frontend**
- Configure CORS middleware properly
- Whitelist frontend domain
- Allow credentials in requests
- Check preflight requests (OPTIONS)

---

**Backend Version**: 1.0.0
**Last Updated**: June 2026
**Maintainer**: CleanNow Team
