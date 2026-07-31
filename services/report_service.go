package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const MAX_EXPORT_ROWS = 10000

func ExportAdminReport(reportType string, filters map[string]interface{}, format string) ([]byte, string, error) {
	if format != "csv" {
		return nil, "", errors.New("pdf export is not implemented; only csv is supported at this time")
	}

	switch reportType {
	case "bookings":
		return exportBookings(filters)
	case "customers":
		return exportCustomers(filters)
	case "cleaners":
		return exportCleaners(filters)
	case "transactions":
		return exportTransactions(filters)
	case "revenue":
		return exportRevenue(filters)
	default:
		return nil, "", fmt.Errorf("unsupported report type: %s", reportType)
	}
}

func exportBookings(filters map[string]interface{}) ([]byte, string, error) {
	status := parseStringFilter(filters, "status")
	serviceID := parseStringFilter(filters, "service_id")
	cleanerID := parseStringFilter(filters, "cleaner_id")
	clientID := parseStringFilter(filters, "client_id")
	dateFrom := parseStringFilter(filters, "date_from")
	dateTo := parseStringFilter(filters, "date_to")
	search := parseStringFilter(filters, "search")

	items, meta, err := ListAdminBookings(status, stringPointerOrNil(serviceID), stringPointerOrNil(cleanerID), stringPointerOrNil(clientID), dateFrom, dateTo, search, 1, MAX_EXPORT_ROWS, "created_at", "desc")
	if err != nil {
		return nil, "", err
	}
	if meta["total"].(int64) > MAX_EXPORT_ROWS {
		return nil, "", fmt.Errorf("export exceeds max %d rows; please narrow your filters", MAX_EXPORT_ROWS)
	}

	headers := []string{"booking_id", "client_name", "cleaner_name", "service_name", "scheduled_date", "scheduled_time", "status", "total_price", "created_at"}
	rows := [][]string{headers}
	for _, item := range items {
		rows = append(rows, []string{
			item.ID,
			item.ClientName,
			stringOrEmpty(item.CleanerName),
			item.ServiceName,
			item.ScheduledDate,
			item.ScheduledTime,
			item.Status,
			fmt.Sprint(item.TotalPrice),
			fmt.Sprint(item.CreatedAt),
		})
	}

	return buildCSV(rows)
}

func exportCustomers(filters map[string]interface{}) ([]byte, string, error) {
	status := parseStringFilter(filters, "status")
	search := parseStringFilter(filters, "search")

	items, meta, err := ListAdminCustomers(status, search, 1, MAX_EXPORT_ROWS)
	if err != nil {
		return nil, "", err
	}
	if meta["total"].(int64) > MAX_EXPORT_ROWS {
		return nil, "", fmt.Errorf("export exceeds max %d rows; please narrow your filters", MAX_EXPORT_ROWS)
	}

	headers := []string{"customer_id", "full_name", "email", "phone", "is_active", "created_at", "total_bookings_count", "total_spent"}
	rows := [][]string{headers}
	for _, item := range items {
		rows = append(rows, []string{
			fmt.Sprint(item["id"]),
			fmt.Sprint(item["full_name"]),
			fmt.Sprint(item["email"]),
			fmt.Sprint(item["phone"]),
			fmt.Sprint(item["is_active"]),
			fmt.Sprint(item["created_at"]),
			fmt.Sprint(item["total_bookings_count"]),
			fmt.Sprint(item["total_spent"]),
		})
	}

	return buildCSV(rows)
}

func exportCleaners(filters map[string]interface{}) ([]byte, string, error) {
	status := parseStringFilter(filters, "status")
	search := parseStringFilter(filters, "search")

	items, meta, err := ListAdminCleaners(status, search, 1, MAX_EXPORT_ROWS)
	if err != nil {
		return nil, "", err
	}
	if meta["total"].(int64) > MAX_EXPORT_ROWS {
		return nil, "", fmt.Errorf("export exceeds max %d rows; please narrow your filters", MAX_EXPORT_ROWS)
	}

	headers := []string{"cleaner_id", "full_name", "email", "phone_number", "status", "created_at", "average_rating", "completed_jobs", "commission_rate"}
	rows := [][]string{headers}
	for _, item := range items {
		rows = append(rows, []string{
			fmt.Sprint(item["id"]),
			fmt.Sprint(item["full_name"]),
			fmt.Sprint(item["email"]),
			fmt.Sprint(item["phone_number"]),
			fmt.Sprint(item["status"]),
			fmt.Sprint(item["created_at"]),
			fmt.Sprint(item["average_rating"]),
			fmt.Sprint(item["completed_jobs"]),
			fmt.Sprint(item["commission_rate"]),
		})
	}

	return buildCSV(rows)
}

func exportTransactions(filters map[string]interface{}) ([]byte, string, error) {
	status := parseStringFilter(filters, "status")
	dateFrom := parseStringFilter(filters, "date_from")
	dateTo := parseStringFilter(filters, "date_to")
	search := parseStringFilter(filters, "search")

	items, meta, err := ListAdminTransactions(status, dateFrom, dateTo, search, 1, MAX_EXPORT_ROWS)
	if err != nil {
		return nil, "", err
	}
	if meta["total"].(int64) > MAX_EXPORT_ROWS {
		return nil, "", fmt.Errorf("export exceeds max %d rows; please narrow your filters", MAX_EXPORT_ROWS)
	}

	headers := []string{"transaction_id", "client_name", "booking_id", "amount", "status", "provider", "provider_reference", "held_for_payout", "created_at"}
	rows := [][]string{headers}
	for _, item := range items {
		rows = append(rows, []string{
			fmt.Sprint(item["id"]),
			fmt.Sprint(item["client_name"]),
			fmt.Sprint(item["booking_id"]),
			fmt.Sprint(item["amount"]),
			fmt.Sprint(item["status"]),
			fmt.Sprint(item["provider"]),
			fmt.Sprint(item["provider_reference"]),
			fmt.Sprint(item["held_for_payout"]),
			fmt.Sprint(item["created_at"]),
		})
	}

	return buildCSV(rows)
}

func exportRevenue(filters map[string]interface{}) ([]byte, string, error) {
	status := parseStringFilter(filters, "status")
	serviceID := parseStringFilter(filters, "service_id")
	cleanerID := parseStringFilter(filters, "cleaner_id")
	clientID := parseStringFilter(filters, "client_id")
	dateFrom := parseStringFilter(filters, "date_from")
	dateTo := parseStringFilter(filters, "date_to")
	search := parseStringFilter(filters, "search")

	items, meta, err := ListAdminBookings(status, stringPointerOrNil(serviceID), stringPointerOrNil(cleanerID), stringPointerOrNil(clientID), dateFrom, dateTo, search, 1, MAX_EXPORT_ROWS, "created_at", "desc")
	if err != nil {
		return nil, "", err
	}
	if meta["total"].(int64) > MAX_EXPORT_ROWS {
		return nil, "", fmt.Errorf("export exceeds max %d rows; please narrow your filters", MAX_EXPORT_ROWS)
	}

	headers := []string{"booking_id", "client_name", "cleaner_name", "service_name", "total_price", "status", "scheduled_date", "scheduled_time", "created_at"}
	rows := [][]string{headers}
	for _, item := range items {
		rows = append(rows, []string{
			item.ID,
			item.ClientName,
			stringOrEmpty(item.CleanerName),
			item.ServiceName,
			fmt.Sprint(item.TotalPrice),
			item.Status,
			item.ScheduledDate,
			item.ScheduledTime,
			fmt.Sprint(item.CreatedAt),
		})
	}

	return buildCSV(rows)
}

func buildCSV(rows [][]string) ([]byte, string, error) {
	buf := &bytes.Buffer{}
	writer := csv.NewWriter(buf)
	writer.Comma = ','
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return nil, "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("cleannow_report_%s_%s.csv", time.Now().Format("20060102_150405"), strconv.FormatInt(time.Now().Unix(), 10))
	return buf.Bytes(), filename, nil
}

func parseStringFilter(filters map[string]interface{}, key string) string {
	if filters == nil {
		return ""
	}
	if val, ok := filters[key]; ok {
		switch v := val.(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(v)
		default:
			return fmt.Sprint(v)
		}
	}
	return ""
}

func stringPointerOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
