package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type adminCommissionUpdateRequest struct {
	Rate                        float64  `json:"rate" binding:"required,gt=0,lt=1"`
	TierName                    *string  `json:"tier_name"`
	LoyalProviderMinJobs        *int     `json:"loyal_provider_min_jobs"`
	TopProviderMinJobs          *int     `json:"top_provider_min_jobs"`
	TopProviderMinRating        *float64 `json:"top_provider_min_rating"`
	AutoUpgradeCleaners         *bool    `json:"auto_upgrade_cleaners"`
	NotifyCleanerTierChange     *bool    `json:"notify_cleaner_tier_change"`
	StandardCommissionRate      *float64 `json:"standard_commission_rate"`
	LoyalProviderCommissionRate *float64 `json:"loyal_provider_commission_rate"`
	TopProviderCommissionRate   *float64 `json:"top_provider_commission_rate"`
}

func GetAdminCommission(c *gin.Context) {
	data, err := services.ListPlatformCommissionRules()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	settings, err := services.GetPlatformSettings()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	data["tier_settings"] = gin.H{
		"loyal_provider_min_jobs":        settings.LoyalProviderMinJobs,
		"top_provider_min_jobs":          settings.TopProviderMinJobs,
		"top_provider_min_rating":        settings.TopProviderMinRating,
		"auto_upgrade_cleaners":          settings.AutoUpgradeCleaners,
		"notify_cleaner_tier_change":     settings.NotifyCleanerTierChange,
		"standard_commission_rate":       settings.StandardCommissionRate,
		"loyal_provider_commission_rate": settings.LoyalProviderCommissionRate,
		"top_provider_commission_rate":   settings.TopProviderCommissionRate,
	}

	utils.Success(c, http.StatusOK, "admin commission fetched", data)
}

func UpdateAdminCommission(c *gin.Context) {
	var req adminCommissionUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	current, err := services.GetActiveCommissionRule(nil, nil)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	tierName := req.TierName
	if tierName == nil {
		if current != nil && current.TierName != nil {
			tierName = current.TierName
		} else {
			defaultName := "standard"
			tierName = &defaultName
		}
	}

	rule, err := services.SetActiveCommissionRule(nil, req.Rate, tierName, nil)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	settings, err := services.GetPlatformSettings()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	_, err = services.UpdatePlatformSettings(services.PlatformSettingsUpdateRequest{
		LoyalProviderMinJobs:        req.LoyalProviderMinJobs,
		TopProviderMinJobs:          req.TopProviderMinJobs,
		TopProviderMinRating:        req.TopProviderMinRating,
		AutoUpgradeCleaners:         req.AutoUpgradeCleaners,
		NotifyCleanerTierChange:     req.NotifyCleanerTierChange,
		StandardCommissionRate:      req.StandardCommissionRate,
		LoyalProviderCommissionRate: req.LoyalProviderCommissionRate,
		TopProviderCommissionRate:   req.TopProviderCommissionRate,
	})
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	settings, err = services.GetPlatformSettings()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "commission rule updated", gin.H{
		"current_default": rule,
		"tier_settings": gin.H{
			"loyal_provider_min_jobs":        settings.LoyalProviderMinJobs,
			"top_provider_min_jobs":          settings.TopProviderMinJobs,
			"top_provider_min_rating":        settings.TopProviderMinRating,
			"auto_upgrade_cleaners":          settings.AutoUpgradeCleaners,
			"notify_cleaner_tier_change":     settings.NotifyCleanerTierChange,
			"standard_commission_rate":       settings.StandardCommissionRate,
			"loyal_provider_commission_rate": settings.LoyalProviderCommissionRate,
			"top_provider_commission_rate":   settings.TopProviderCommissionRate,
		},
	})
}
