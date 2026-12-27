package api

import (
	"fmt"
	"html"
	"strings"

	"github.com/SachinD6/upzo/internal/model"
)

// RenderStatusBadgeSVG generates a crisp minimal flat SVG uptime badge
// (e.g. "up | 99.98%", "degraded | 98.40%", "down | 91.20%", "paused").
func RenderStatusBadgeSVG(status model.MonitorStatus, uptimePct float64) string {
	label := "up"
	color := "#0D9488"
	value := fmt.Sprintf("%.2f%%", uptimePct)

	switch status {
	case model.StatusUp:
		label = "up"
		color = "#0D9488"
	case model.StatusDegraded:
		label = "degraded"
		color = "#D97706"
	case model.StatusDown:
		label = "down"
		color = "#DC2626"
	case model.StatusPaused:
		label = "paused"
		color = "#64748B"
		value = "paused"
	case model.StatusMaintenance:
		label = "maintenance"
		color = "#2563EB"
		value = "scheduled"
	default:
		label = "unknown"
		color = "#64748B"
		if uptimePct <= 0 {
			value = "pending"
		}
	}

	leftText := html.EscapeString(strings.ToLower(label))
	rightText := html.EscapeString(value)

	leftWidth := max(42, len(label)*7+16)
	rightWidth := max(54, len(value)*7+16)
	totalWidth := leftWidth + rightWidth
	leftCenter := float64(leftWidth) / 2.0
	rightCenter := float64(leftWidth) + float64(rightWidth)/2.0

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s: %s">
  <title>%s: %s</title>
  <clipPath id="r">
    <rect width="%d" height="20" rx="4" fill="#fff"/>
  </clipPath>
  <g clip-path="url(#r)">
    <rect width="%d" height="20" fill="#18181B"/>
    <rect x="%d" width="%d" height="20" fill="%s"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="ui-sans-serif,system-ui,-apple-system,Segoe UI,Roboto,sans-serif" font-size="11" font-weight="600">
    <text x="%.1f" y="14">%s</text>
    <text x="%.1f" y="14">%s</text>
  </g>
</svg>`,
		totalWidth, leftText, rightText,
		leftText, rightText,
		totalWidth,
		leftWidth,
		leftWidth, rightWidth, color,
		leftCenter, leftText,
		rightCenter, rightText,
	)
}
