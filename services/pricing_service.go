package services

import (
	"fmt"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
)

// CalculateBookingTotals computes the booking price breakdown from base price and extras.
func CalculateBookingTotals(basePrice int64, extrasTotal int64, promoDiscount int64) dto.CalculatePriceResponse {
	total := basePrice + extrasTotal - promoDiscount
	if total < 0 {
		total = 0
	}
	return dto.CalculatePriceResponse{
		BasePrice:     basePrice,
		ExtrasTotal:   extrasTotal,
		PromoDiscount: promoDiscount,
		TotalPrice:    total,
	}
}

// CalculateExtrasTotal computes the total cost of the booking extras using snapshot prices.
func CalculateExtrasTotal(extras []models.BookingExtra) int64 {
	var total int64
	for _, extra := range extras {
		total += extra.PriceAtBooking * int64(extra.Quantity)
	}
	return total
}

// ApplyPromoCode applies a stubbed promo discount.
// TODO: integrate real promo_codes table and validation once that module exists.
func ApplyPromoCode(code string, currentTotal int64) (int64, error) {
	if code == "" {
		return 0, fmt.Errorf("promo code cannot be empty")
	}
	if code == "INVALID" {
		return 0, fmt.Errorf("promo code is invalid")
	}

	// Use a simple flat discount for now. This is a placeholder product rule.
	discount := int64(1000)
	if currentTotal < discount {
		discount = currentTotal
	}
	return discount, nil
}
