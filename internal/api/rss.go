package api

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	LastBuildDate string    `xml:"lastBuildDate"`
	Items         []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	GUID        string `xml:"guid"`
}

// RenderStatusRSS generates a valid RSS 2.0 XML feed for a status page's
// incidents and maintenance windows.
func RenderStatusRSS(payload model.PublicStatusPayload, baseURL string) ([]byte, error) {
	baseURL = strings.TrimRight(baseURL, "/")
	pageURL := fmt.Sprintf("%s/status/%s", baseURL, payload.Page.Slug)
	if baseURL == "" {
		pageURL = fmt.Sprintf("/status/%s", payload.Page.Slug)
	}

	items := make([]rssItem, 0, len(payload.ActiveIncidents)+len(payload.PastIncidents)+len(payload.Maintenance))

	appendIncident := func(inc model.Incident) {
		desc := inc.Summary
		if len(inc.Updates) > 0 {
			last := inc.Updates[len(inc.Updates)-1]
			desc = fmt.Sprintf("[%s] %s", strings.ToUpper(string(last.Status)), last.Message)
		}
		if inc.MonitorName != "" {
			desc = fmt.Sprintf("%s — %s", inc.MonitorName, desc)
		}
		pub := inc.StartedAt
		if !inc.UpdatedAt.IsZero() && inc.UpdatedAt.After(pub) {
			pub = inc.UpdatedAt
		}
		items = append(items, rssItem{
			Title:       fmt.Sprintf("[%s] %s", strings.ToUpper(string(inc.Status)), inc.Title),
			Link:        pageURL + "#incident-" + inc.ID.String(),
			Description: desc,
			PubDate:     pub.UTC().Format(time.RFC1123Z),
			GUID:        "upzo-incident-" + inc.ID.String(),
		})
	}

	for _, inc := range payload.ActiveIncidents {
		appendIncident(inc)
	}
	for _, inc := range payload.PastIncidents {
		appendIncident(inc)
	}
	for _, mw := range payload.Maintenance {
		label := "SCHEDULED"
		if mw.Active {
			label = "IN PROGRESS"
		}
		desc := fmt.Sprintf("%s (%s to %s UTC)",
			mw.Message,
			mw.StartsAt.UTC().Format("2006-01-02 15:04"),
			mw.EndsAt.UTC().Format("2006-01-02 15:04"),
		)
		items = append(items, rssItem{
			Title:       fmt.Sprintf("[MAINTENANCE %s] %s", label, mw.Title),
			Link:        pageURL + "#maintenance-" + mw.ID.String(),
			Description: desc,
			PubDate:     mw.CreatedAt.UTC().Format(time.RFC1123Z),
			GUID:        "upzo-maintenance-" + mw.ID.String(),
		})
	}

	desc := payload.Page.Description
	if desc == "" {
		desc = "Service status, incident updates, and scheduled maintenance."
	}

	feed := rssFeed{
		Version: "2.0",
		Channel: rssChannel{
			Title:         payload.Page.Title + " — Status Updates",
			Link:          pageURL,
			Description:   desc,
			LastBuildDate: time.Now().UTC().Format(time.RFC1123Z),
			Items:         items,
		},
	}

	raw, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), raw...), nil
}
