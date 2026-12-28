package gig

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// CalendarConfig holds configuration for calendar generation.
type CalendarConfig struct {
	// BusyOnly lists the days that are taken and nothing else: no event,
	// place, fee or promoter.
	BusyOnly bool
}

// busyToken derives the secret of the busy-only link. It is one-way: whoever
// holds the busy-only link cannot work out the full one.
func busyToken(secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("calendar-busy-only"))
	return hex.EncodeToString(mac.Sum(nil))
}

// GenerateCalendar generates an RFC 5545 compliant iCal VCALENDAR string
// containing all non-cancelled gigs from the gig service.
func GenerateCalendar(ctx context.Context, gigSvc *Service, config CalendarConfig) (string, error) {
	gigs, err := gigSvc.ListGigs(ctx, GigFilter{})
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	sb.WriteString("BEGIN:VCALENDAR\r\n")
	sb.WriteString("VERSION:2.0\r\n")
	sb.WriteString("PRODID:-//KlubHub//Gig Tracker//EN\r\n")
	sb.WriteString("CALSCALE:GREGORIAN\r\n")
	sb.WriteString("METHOD:PUBLISH\r\n")

	for _, gig := range gigs {
		if gig.Status == GigStatusCancelled {
			continue
		}

		if config.BusyOnly {
			fmt.Fprintf(&sb, "BEGIN:VEVENT\r\nUID:%s@klubhub\r\nDTSTART;VALUE=DATE:%s\r\nSUMMARY:Busy\r\nEND:VEVENT\r\n",
				gig.ID, gig.Date.In(time.UTC).Format("20060102"))
			continue
		}

		// Determine summary: event name if set, otherwise venue
		summary := gig.Venue
		if gig.EventName != "" {
			summary = gig.EventName
		}

		// Location: venue, city, country
		location := gig.Venue
		if gig.City != "" {
			location += ", " + gig.City
		}
		if gig.Country != "" {
			location += ", " + gig.Country
		}

		// Description: fee + currency, promoter email if present
		description := fmt.Sprintf("Fee: %s %s", gig.FeeAmount.String(), gig.FeeCurrency)
		if gig.PromoterEmail != "" {
			description += fmt.Sprintf("\\nPromoter: %s", gig.PromoterEmail)
		}

		// Format DTSTART as YYYYMMDDTHHmmss in Europe/Berlin timezone
		dtStart := gig.Date.In(time.UTC).Format("20060102T150405")

		sb.WriteString("BEGIN:VEVENT\r\n")
		sb.WriteString(fmt.Sprintf("UID:%s@klubhub\r\n", gig.ID.String()))
		sb.WriteString(fmt.Sprintf("DTSTART;TZID=Europe/Berlin:%s\r\n", dtStart))
		sb.WriteString(fmt.Sprintf("SUMMARY:%s\r\n", escapeICalText(summary)))
		sb.WriteString(fmt.Sprintf("LOCATION:%s\r\n", escapeICalText(location)))
		sb.WriteString(fmt.Sprintf("DESCRIPTION:%s\r\n", escapeICalText(description)))
		sb.WriteString("END:VEVENT\r\n")
	}

	sb.WriteString("END:VCALENDAR\r\n")
	return sb.String(), nil
}

// ValidateSecret checks if the provided secret matches the expected secret
// using constant-time comparison to prevent timing attacks.
//
// Deprecated: this helper compares raw byte slices with no minimum
// length and is no longer used by the HTTP handler. Plan B.5 replaced
// the calendar/PDF auth path with Handler.validateICalSecret, which
// reads the secret from config.ICALSecret and explicitly rejects the
// historical placeholder "ICAL_SECRET". Kept here only so the existing
// TestValidateSecret unit test continues to compile; do not introduce
// new callers.
func ValidateSecret(provided, expected string) bool {
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

// escapeICalText escapes special characters in iCal text fields per RFC 5545.
func escapeICalText(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}
