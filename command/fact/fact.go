package fact

import (
	"context"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"github.com/hionay/rubyChan/internal/httpx"
)

type FactCmd struct{}

func (*FactCmd) Name() string      { return "fact" }
func (*FactCmd) Aliases() []string { return []string{} }
func (*FactCmd) Usage() string     { return "!fact - Get today's useless fact" }

func (*FactCmd) Execute(ctx context.Context, cli *mautrix.Client, evt *event.Event, _ []string) {
	fact, err := fetchFact(ctx)
	if err != nil {
		cli.SendText(ctx, evt.RoomID, "Error fetching fact: "+err.Error())
		return
	}
	cli.SendText(ctx, evt.RoomID, fact)
}

func fetchFact(ctx context.Context) (string, error) {
	var factResponse struct {
		Text string `json:"text"`
	}
	err := httpx.GetJSON(ctx, "https://uselessfacts.jsph.pl/api/v2/facts/today?language=en", &factResponse)
	return factResponse.Text, err
}
