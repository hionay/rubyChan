package gif

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"github.com/hionay/rubyChan/internal/httpx"
)

type GifCmd struct {
	APIKey string
}

func (*GifCmd) Name() string      { return "gif" }
func (*GifCmd) Aliases() []string { return nil }
func (*GifCmd) Usage() string     { return "!gif <search terms> — Fetch a GIF from Tenor" }

func (c *GifCmd) Execute(ctx context.Context, cli *mautrix.Client, evt *event.Event, args []string) {
	if len(args) < 1 {
		cli.SendText(ctx, evt.RoomID, "Usage: "+c.Usage())
		return
	}
	if c.APIKey == "" {
		cli.SendText(ctx, evt.RoomID, "TENOR_API_KEY not configured")
		return
	}

	query := strings.Join(args, " ")
	gifURL, err := fetchGif(ctx, c.APIKey, query)
	if err != nil {
		cli.SendText(ctx, evt.RoomID, fmt.Sprintf("Error fetching GIF: %v", err))
		return
	}
	if gifURL == "" {
		cli.SendText(ctx, evt.RoomID, "No GIFs found.")
		return
	}

	mention := fmt.Sprintf(`<a href="https://matrix.to/#/%s">%s</a>`, evt.Sender, evt.Sender)
	content := event.MessageEventContent{
		MsgType:       event.MsgText,
		Body:          fmt.Sprintf("%s: %s", evt.Sender, gifURL),
		Format:        event.FormatHTML,
		FormattedBody: fmt.Sprintf("%s: <a href=%q>%s</a>", mention, gifURL, gifURL),
	}
	cli.SendMessageEvent(ctx, evt.RoomID, event.EventMessage, content)
}

func fetchGif(ctx context.Context, apiKey, query string) (string, error) {
	q := url.Values{"q": {query}, "key": {apiKey}, "limit": {"1"}}
	var tr struct {
		Results []struct {
			MediaFormats struct {
				GIF struct {
					URL string `json:"url"`
				} `json:"gif"`
			} `json:"media_formats"`
		} `json:"results"`
	}
	if err := httpx.GetJSON(ctx, "https://tenor.googleapis.com/v2/search?"+q.Encode(), &tr); err != nil {
		return "", err
	}
	if len(tr.Results) == 0 {
		return "", nil
	}
	return tr.Results[0].MediaFormats.GIF.URL, nil
}
