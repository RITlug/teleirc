// Package telegram handles all Telegram-side logic.
package telegram

import (
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api"
	"github.com/ritlug/teleirc/internal"
)

// newBotAPI is swapped out in tests to avoid calling the Telegram API.
var newBotAPI = tgbotapi.NewBotAPI

/*
Client contains information for the Telegram bridge, including
the TelegramSettings needed to run the bot
*/
type Client struct {
	// apiMu guards api, which StartBot sets while the IRC bot may already be calling SendMessage.
	apiMu         sync.RWMutex
	api           *tgbotapi.BotAPI
	Settings      *internal.TelegramSettings
	IRCSettings   *internal.IRCSettings
	ImgurSettings *internal.ImgurSettings
	logger        internal.DebugLogger
	sendToIrc     func(string)
}

/*
NewClient creates a new Telegram bot client
*/
func NewClient(settings *internal.TelegramSettings, ircsettings *internal.IRCSettings, imgur *internal.ImgurSettings, tgapi *tgbotapi.BotAPI, logger internal.DebugLogger) *Client {
	logger.LogInfo("Creating new Telegram bot client...")
	return &Client{api: tgapi, Settings: settings, IRCSettings: ircsettings, ImgurSettings: imgur, logger: logger}
}

/*
SendMessage sends a message to the Telegram channel specified in the settings
*/
func (tg *Client) SendMessage(msg string) {
	api := tg.getAPI()
	if api == nil {
		tg.logger.LogWarning("Not connected to Telegram, dropping message:", msg)
		return
	}

	newMsg := tgbotapi.NewMessage(tg.Settings.ChatID, "")
	newMsg.Text = msg
	if tg.Settings.QuoteNick {
		newMsg.ParseMode = "HTML"
	}

	if _, err := api.Send(newMsg); err != nil {
		var attempts int = 0
		// Try resending 3 times if the message is successfully sent
		for err != nil && attempts < 3 {
			tg.logger.LogError(err)
			attempts++
			_, err = api.Send(newMsg)
		}
	}
}

func (tg *Client) getAPI() *tgbotapi.BotAPI {
	tg.apiMu.RLock()
	defer tg.apiMu.RUnlock()
	return tg.api
}

/*
StartBot adds necessary handlers to the client and then connects,
returning any errors that occur
*/
func (tg *Client) StartBot(errChan chan<- error, sendMessage func(string)) {
	tg.logger.LogInfo("Starting up Telegram bot...")
	api, err := newBotAPI(tg.Settings.Token)
	if err != nil {
		tg.logger.LogError("Failed to authenticate to Telegram:", err)
		errChan <- err
		return
	}

	tg.apiMu.Lock()
	tg.api = api
	tg.apiMu.Unlock()

	tg.logger.LogInfo("Authorized on account", api.Self.UserName)
	tg.sendToIrc = sendMessage

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates, err := api.GetUpdatesChan(u)
	if err != nil {
		tg.logger.LogError(err)
		errChan <- err
		return
	}

	updateHandler(tg, updates)

	errChan <- nil
}
