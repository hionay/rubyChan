package quote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/hionay/rubyChan/history"
	"github.com/hionay/rubyChan/internal/httpx"
)

const quoteWebsite = "https://quotes.halil.io"

// Match on the URL only: the site's classes and layout change.
var quotePathRe = regexp.MustCompile(`\shref="(/quote/\d+)"`)

type QuoteCmd struct {
	History *history.HistoryStore
}

func (*QuoteCmd) Name() string      { return "quote" }
func (*QuoteCmd) Aliases() []string { return []string{"q"} }
func (*QuoteCmd) Usage() string {
	return "!quote <n> [comment] - Quote the last n messages with optional comment"
}

func (q *QuoteCmd) Execute(ctx context.Context, cli *mautrix.Client, evt *event.Event, args []string) {
	if len(args) < 1 {
		cli.SendText(ctx, evt.RoomID, "Usage: "+q.Usage())
		return
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 {
		cli.SendText(ctx, evt.RoomID, "Invalid number of lines")
		return
	}
	comment := ""
	if len(args) > 1 {
		comment = strings.Join(args[1:], " ")
	}

	// Commands run async, so newer messages may already be in history; anchor on the command's own event.
	hist := q.History.GetBefore(evt.RoomID, evt.ID, n)
	if len(hist) == 0 {
		cli.SendText(ctx, evt.RoomID, "No messages to quote.")
		return
	}
	n = len(hist)

	lines := make([]string, len(hist))
	for i, m := range hist {
		body := m.Body
		parts := strings.Fields(body)
		for j, p := range parts {
			sigil, localPart, _ := id.ParseCommonIdentifier(p)
			if sigil == '@' && localPart != "" {
				parts[j] = localPart
				if j == 0 {
					parts[j] += ":"
				}
			}
		}
		lines[i] = fmt.Sprintf("<%s> %s", m.Sender, strings.Join(parts, " "))
	}
	quoteText := strings.Join(lines, "\n")
	fullLink, err := postQuote(ctx, quoteText, comment)
	if err != nil {
		cli.SendText(ctx, evt.RoomID, "Failed to post quote: "+err.Error())
		return
	}
	reply := fmt.Sprintf("Quoted %d messages: %s", n, fullLink)
	cli.SendText(ctx, evt.RoomID, reply)
}

func postQuote(ctx context.Context, quoteText, comment string) (string, error) {
	form := url.Values{"quote": {quoteText}, "comment": {comment}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, quoteWebsite+"/add", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	b, err := httpx.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to post quote: %w", err)
	}
	linkPath, err := latestQuotePath(string(b))
	if err != nil {
		return "", err
	}
	return quoteWebsite + linkPath, nil
}

// latestQuotePath returns the path of the first quote on the page, which is the newest one.
func latestQuotePath(html string) (string, error) {
	m := quotePathRe.FindStringSubmatch(html)
	if m == nil {
		return "", errors.New("quote was sent, but its link was not found in the response")
	}
	return m[1], nil
}
