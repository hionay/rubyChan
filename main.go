package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.mau.fi/util/dbutil"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/cryptohelper"
	"maunium.net/go/mautrix/event"
	_ "modernc.org/sqlite" // pure-Go "sqlite" driver; upstream sqlite3-fk-wal needs cgo

	"github.com/hionay/rubyChan/command"
	"github.com/hionay/rubyChan/command/calc"
	"github.com/hionay/rubyChan/command/fact"
	"github.com/hionay/rubyChan/command/gif"
	"github.com/hionay/rubyChan/command/joke"
	"github.com/hionay/rubyChan/command/ping"
	"github.com/hionay/rubyChan/command/poll"
	"github.com/hionay/rubyChan/command/quote"
	"github.com/hionay/rubyChan/command/reminder"
	"github.com/hionay/rubyChan/command/repo"
	"github.com/hionay/rubyChan/command/roulette"
	"github.com/hionay/rubyChan/command/search"
	"github.com/hionay/rubyChan/command/typerace"
	"github.com/hionay/rubyChan/command/weather"
	"github.com/hionay/rubyChan/history"
	"github.com/hionay/rubyChan/state"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx); err != nil {
		cancel()
		log.Fatalf("run(): %v", err)
	}
}

func run(ctx context.Context) error {
	storePath := "bot_state.db"
	if v := os.Getenv("BOT_STATE_DB_PATH"); v != "" {
		storePath = v
	}
	store, err := state.NewStore(storePath)
	if err != nil {
		return fmt.Errorf("state.NewStore(): %w", err)
	}
	defer store.Close()

	rouletteNS, err := store.Namespace("roulette")
	if err != nil {
		return fmt.Errorf("store.Namespace(roulette): %w", err)
	}
	weatherNS, err := store.Namespace("weather")
	if err != nil {
		return fmt.Errorf("store.Namespace(weather): %w", err)
	}
	typeraceNS, err := store.Namespace("typerace")
	if err != nil {
		return fmt.Errorf("store.Namespace(typerace): %w", err)
	}

	cfg, err := NewConfig()
	if err != nil {
		return fmt.Errorf("NewConfig(): %w", err)
	}

	cli, err := mautrix.NewClient(cfg.MatrixServer, "", "")
	if err != nil {
		return fmt.Errorf("mautrix.NewClient(%q): %w", cfg.MatrixServer, err)
	}

	historyStore := history.NewHistoryStore(100)
	tr := typerace.NewTypeRaceCmd(typeraceNS)
	command.Register(
		&calc.CalcCmd{},
		&command.HelpCmd{},
		&joke.JokeCmd{},
		&quote.QuoteCmd{History: historyStore},
		&reminder.RemindMeCmd{},
		&roulette.RouletteCmd{Store: rouletteNS},
		&search.SearchCmd{GoogleAPIKey: cfg.GoogleAPIKey, GoogleCX: cfg.GoogleCX},
		&weather.WeatherCmd{Store: weatherNS},
		&repo.RepoCmd{},
		&fact.FactCmd{},
		&poll.PollCmd{},
		&gif.GifCmd{APIKey: cfg.TenorAPIKey},
		&ping.PingCmd{},
		tr,
	)
	command.RegisterMessageHandler(tr)

	// Tracks the sync loop and in-flight commands so shutdown waits for both before closing the crypto DB.
	var wg sync.WaitGroup
	syncer := cli.Syncer.(*mautrix.DefaultSyncer)
	syncer.OnEventType(event.EventMessage, parseMessage(ctx, cli, historyStore, &wg))
	names := newRoomNames(cli)
	syncer.OnEventType(event.StateRoomName, names.onName)
	syncer.OnEventType(event.StateMember, names.onMember)
	syncer.OnEventType(event.StateMember, func(ctx context.Context, evt *event.Event) {
		if evt.GetStateKey() == cli.UserID.String() && evt.Content.AsMember().Membership == event.MembershipInvite {
			_, err := cli.JoinRoomByID(ctx, evt.RoomID)
			if err != nil {
				log.Printf("JoinRoomByID error: %v", err)
				return
			}
			var content struct {
				Name string `json:"name,omitempty"`
			}
			err = cli.StateEvent(ctx, evt.RoomID, event.StateRoomName, "", &content)
			if err != nil {
				log.Printf("StateEvent error: %v", err)
				return
			}
			log.Printf("Joined room %s: %s", evt.RoomID, content.Name)
		}
	})

	// Same pragmas as go.mau.fi/util's cgo-only sqlite3-fk-wal driver.
	cryptoDB, err := dbutil.NewWithDialect("file:db/crypto.db?_txlock=immediate"+
		"&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", "sqlite")
	if err != nil {
		return fmt.Errorf("dbutil.NewWithDialect(): %w", err)
	}
	// Creates the SQL state store and crypto store; also persists the sync token and device ID.
	cryptoHelper, err := cryptohelper.NewCryptoHelper(cli, []byte("onay"), cryptoDB)
	if err != nil {
		return fmt.Errorf("cryptohelper.NewCryptoHelper(): %w", err)
	}
	defer cryptoHelper.Close()
	// Device ID and StoreCredentials are handled by the helper.
	cryptoHelper.LoginAs = &mautrix.ReqLogin{
		Type: mautrix.AuthTypePassword,
		Identifier: mautrix.UserIdentifier{
			User: cfg.MatrixUsername,
			Type: mautrix.IdentifierTypeUser,
		},
		Password: cfg.MatrixPassword,
	}
	if err := cryptoHelper.Init(ctx); err != nil {
		return fmt.Errorf("cryptoHelper.Init(): %w", err)
	}
	// Encrypts outgoing messages in encrypted rooms; incoming ones are decrypted and re-dispatched as EventMessage.
	cli.Crypto = cryptoHelper
	log.Printf("Logged in as %s", cli.UserID)

	srv := newWebhookServer(cli, names, cfg.WebhookAddr)
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			if errors.Is(err, http.ErrServerClosed) {
				log.Println("Server closed")
				return
			}
			log.Printf("Server error: %v", err)
		}
	}()

	wg.Go(func() {
		if err := cli.SyncWithContext(ctx); err != nil {
			if errors.Is(err, context.Canceled) {
				log.Println("Sync canceled")
				return
			}
			log.Printf("Sync error: %v", err)
		}
	})

	<-ctx.Done()
	sCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(sCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}
	wg.Wait()
	return nil
}
