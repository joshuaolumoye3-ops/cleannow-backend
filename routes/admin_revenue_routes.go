package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminRevenueRoutes(rg *gin.RouterGroup) {
	rg.GET("/revenue", admin.GetAdminRevenue)

	transactions := rg.Group("/transactions")
	{
		transactions.GET("", admin.ListAdminTransactions)
		transactions.GET(":id", admin.GetAdminTransaction)
		transactions.POST(":id/release-payout", admin.ReleaseTransactionPayout)
		transactions.POST(":id/hold-payout", admin.HoldTransactionPayout)
		transactions.POST(":id/issue-refund", admin.IssueTransactionRefund)
	}
}
