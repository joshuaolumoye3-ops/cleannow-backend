package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type walletTransactionsQuery struct {
	Page  int    `form:"page" binding:"omitempty,min=1"`
	Limit int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Type  string `form:"type" binding:"omitempty,oneof=earning payout"`
}

type payoutsQuery struct {
	Page   int    `form:"page" binding:"omitempty,min=1"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Status string `form:"status" binding:"omitempty,oneof=pending processing paid failed held"`
}

func GetCleanerWallet(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	summary, err := services.GetCleanerWalletSummary(cleanerID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "wallet summary retrieved", summary)
}

func GetCleanerWalletTransactions(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var query walletTransactionsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		fieldErrs := utils.ValidationErrors(err)
		if len(fieldErrs) > 0 {
			utils.BadRequest(c, "validation failed", fieldErrs)
		} else {
			utils.BadRequest(c, err.Error(), nil)
		}
		return
	}
	if query.Page == 0 {
		query.Page = 1
	}
	if query.Limit == 0 {
		query.Limit = 20
	}

	transactions, meta, err := services.GetCleanerWalletTransactions(cleanerID, query.Page, query.Limit, query.Type)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "wallet transactions retrieved", map[string]interface{}{"data": transactions, "meta": meta})
}

func GetCleanerWalletTransactionDetail(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil {
		utils.BadRequest(c, "invalid transaction id", nil)
		return
	}

	detail, err := services.GetCleanerWalletTransactionDetail(cleanerID, id)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "wallet transaction retrieved", detail)
}

func GetCleanerPayouts(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var query payoutsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		fieldErrs := utils.ValidationErrors(err)
		if len(fieldErrs) > 0 {
			utils.BadRequest(c, "validation failed", fieldErrs)
		} else {
			utils.BadRequest(c, err.Error(), nil)
		}
		return
	}
	if query.Page == 0 {
		query.Page = 1
	}
	if query.Limit == 0 {
		query.Limit = 10
	}

	payouts, meta, err := services.GetCleanerPayouts(cleanerID, query.Page, query.Limit, query.Status)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "payout history retrieved", map[string]interface{}{"data": payouts, "meta": meta})
}

func GetCleanerPayoutDetail(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil {
		utils.BadRequest(c, "invalid payout id", nil)
		return
	}

	payout, err := services.GetCleanerPayoutDetail(cleanerID, id)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "payout detail retrieved", payout)
}
