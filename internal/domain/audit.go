package domain

import (
	"encoding/json"
	"time"
)

type AuditEntry struct {
	AdminID   *int
	Action    string
	Details   any
	IP        string
	UserAgent string
}

type AuditSummaryItem struct {
	IP            string    `json:"ip"`
	LastActive    time.Time `json:"lastActive"`
	TotalRequests int       `json:"totalRequests"`
	Admins        []string  `json:"admins"`
}

type AuditLog struct {
	ID        int             `json:"id"`
	AdminID   *int            `json:"admin_id"`
	Action    string          `json:"action"`
	Details   json.RawMessage `json:"details"`
	IPAddress string          `json:"ip_address"`
	IP        string          `json:"ip"`
	UserAgent *string         `json:"user_agent"`
	Timestamp time.Time       `json:"timestamp"`
	Username  *string         `json:"username"`
}

type AuditLogFilter struct {
	IP        string
	Action    string
	StartDate string
	EndDate   string
	Page      int
	Limit     int
}

type AuditPagination struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}
