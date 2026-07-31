package services

import (
	"errors"
	"fmt"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func toAddressResponse(a models.Address) dto.AddressResponse {
	return dto.AddressResponse{
		ID:           a.ID.String(),
		Label:        a.Label,
		AddressLine1: a.AddressLine1,
		AddressLine2: a.AddressLine2,
		City:         a.City,
		State:        a.State,
		PostalCode:   a.PostalCode,
		Country:      a.Country,
		Lat:          a.Lat,
		Lng:          a.Lng,
		IsDefault:    a.IsDefault,
		CreatedAt:    a.CreatedAt,
		UpdatedAt:    a.UpdatedAt,
	}
}

// GetClientAddresses returns all addresses for the authenticated client, most recent first.
func GetClientAddresses(userID uuid.UUID) ([]dto.AddressResponse, error) {
	var addresses []models.Address
	if err := database.DB.Where("user_id = ?", userID).
		Order("is_default DESC, created_at DESC").
		Find(&addresses).Error; err != nil {
		return nil, fmt.Errorf("fetching addresses: %w", err)
	}

	result := make([]dto.AddressResponse, len(addresses))
	for i, a := range addresses {
		result[i] = toAddressResponse(a)
	}
	return result, nil
}

// CreateAddress adds a new address for the client.
//   - If is_default is true, every other address for this user is unset as default first.
//   - If this is the client's very first address, it is always forced to be the default,
//     regardless of what was requested, so the client is never left without a default address.
func CreateAddress(userID uuid.UUID, req dto.CreateAddressRequest) (*dto.AddressResponse, error) {
	country := req.Country
	if country == "" {
		country = "DE"
	}

	address := &models.Address{
		UserID:       userID,
		Label:        req.Label,
		AddressLine1: req.AddressLine1,
		AddressLine2: req.AddressLine2,
		City:         req.City,
		State:        req.State,
		PostalCode:   req.PostalCode,
		Country:      country,
		Lat:          req.Lat,
		Lng:          req.Lng,
		IsDefault:    req.IsDefault,
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var existingCount int64
		if err := tx.Model(&models.Address{}).Where("user_id = ?", userID).Count(&existingCount).Error; err != nil {
			return err
		}

		if existingCount == 0 {
			address.IsDefault = true
		}

		if address.IsDefault {
			if err := tx.Model(&models.Address{}).
				Where("user_id = ?", userID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		return tx.Create(address).Error
	})

	if err != nil {
		return nil, fmt.Errorf("creating address: %w", err)
	}

	resp := toAddressResponse(*address)
	return &resp, nil
}

// UpdateAddress applies a partial update to one of the client's addresses.
// If is_default is being set to true, every other address for this user is
// unset as default first, in the same transaction.
func UpdateAddress(userID uuid.UUID, addressID string, req dto.UpdateAddressRequest) (*dto.AddressResponse, error) {
	addrUUID, err := uuid.Parse(addressID)
	if err != nil {
		return nil, errors.New("invalid address id")
	}

	var address models.Address
	if err := database.DB.First(&address, "id = ? AND user_id = ?", addrUUID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("address not found")
		}
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.Label != nil {
		updates["label"] = *req.Label
	}
	if req.AddressLine1 != nil {
		updates["address_line1"] = *req.AddressLine1
	}
	if req.AddressLine2 != nil {
		updates["address_line2"] = *req.AddressLine2
	}
	if req.City != nil {
		updates["city"] = *req.City
	}
	if req.State != nil {
		updates["state"] = *req.State
	}
	if req.PostalCode != nil {
		updates["postal_code"] = *req.PostalCode
	}
	if req.Country != nil {
		updates["country"] = *req.Country
	}
	if req.Lat != nil {
		updates["lat"] = *req.Lat
	}
	if req.Lng != nil {
		updates["lng"] = *req.Lng
	}

	makingDefault := req.IsDefault != nil && *req.IsDefault
	unsettingDefault := req.IsDefault != nil && !*req.IsDefault && address.IsDefault

	if unsettingDefault {
		// Don't allow removing default status via a direct update if it would
		// leave the client with no default address at all — the client should
		// set a different address as default instead, which un-defaults this
		// one automatically.
		return nil, errors.New("cannot unset the only default address directly; set another address as default instead")
	}

	if req.IsDefault != nil {
		updates["is_default"] = *req.IsDefault
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if makingDefault {
			if err := tx.Model(&models.Address{}).
				Where("user_id = ? AND id != ?", userID, addrUUID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		if len(updates) > 0 {
			if err := tx.Model(&address).Updates(updates).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("updating address: %w", err)
	}

	// Refresh from DB to return the latest state
	if err := database.DB.First(&address, "id = ?", addrUUID).Error; err != nil {
		return nil, fmt.Errorf("refreshing address: %w", err)
	}

	resp := toAddressResponse(address)
	return &resp, nil
}

// DeleteAddress removes an address belonging to the authenticated client.
// If the deleted address was the default and others remain, the most
// recently created remaining address is promoted to default.
func DeleteAddress(userID uuid.UUID, addressID string) error {
	addrUUID, err := uuid.Parse(addressID)
	if err != nil {
		return errors.New("invalid address id")
	}

	var address models.Address
	if err := database.DB.First(&address, "id = ? AND user_id = ?", addrUUID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("address not found")
		}
		return err
	}

	wasDefault := address.IsDefault

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&address).Error; err != nil {
			return err
		}

		if wasDefault {
			var remaining models.Address
			if err := tx.Where("user_id = ?", userID).
				Order("created_at DESC").
				First(&remaining).Error; err == nil {
				return tx.Model(&remaining).Update("is_default", true).Error
			}
		}

		return nil
	})
}
