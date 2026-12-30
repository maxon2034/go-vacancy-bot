// Package bot implements the control bot: commands, notifications and the
// cover-letter buttons. It uses the Bot API, so it only ever talks to the owner.
package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/maxdachevsky/go-vacancy-bot/internal/domain"
	"github.com/maxdachevsky/go-vacancy-bot/internal/storage"
)

const (
	keyLetter = "letter_" // + lang
	keyCV     = "cv_"     // + lang (Telegram file_id of the uploaded PDF)

	callbackLetter = "letter:" // + lang
	maxPostRunes   = 3800      // Telegram limit is 4096 characters per message
)

// Resolver turns a username into a channel (implemented by the monitor).
type Resolver interface {
	Resolve(ctx context.Context, username string) (domain.Channel, error)
}

// Bot is the owner-only control bot.
type Bot struct {
	api      *tgbot.Bot
	store    *storage.Store
	resolver Resolver
	ownerID  int64
	log      *slog.Logger
}

// New creates the bot and registers its handlers.
func New(token string, ownerID int64, store *storage.Store, log *slog.Logger) (*Bot, error) {
	b := &Bot{store: store, ownerID: ownerID, log: log}

	api, err := tgbot.New(token,
		tgbot.WithMiddlewares(b.ownerOnly),
		tgbot.WithDefaultHandler(b.onOther),
	)
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}
	b.api = api

	text := tgbot.HandlerTypeMessageText
	api.RegisterHandler(text, "/start", tgbot.MatchTypePrefix, b.onHelp)
	api.RegisterHandler(text, "/help", tgbot.MatchTypePrefix, b.onHelp)
	api.RegisterHandler(text, "/add", tgbot.MatchTypePrefix, b.onAdd)
	api.RegisterHandler(text, "/list", tgbot.MatchTypePrefix, b.onList)
	api.RegisterHandler(text, "/remove", tgbot.MatchTypePrefix, b.onRemove)
	api.RegisterHandler(text, "/setletter", tgbot.MatchTypePrefix, b.onSetLetter)
	api.RegisterHandler(text, "/setcv", tgbot.MatchTypePrefix, b.onSetCVHint)
	api.RegisterHandler(tgbot.HandlerTypeCallbackQueryData, callbackLetter, tgbot.MatchTypePrefix, b.onLetter)

	return b, nil
}

// SetResolver wires the monitor in (it is created after the bot).
func (b *Bot) SetResolver(r Resolver) { b.resolver = r }

// Run blocks, polling for updates until ctx is cancelled.
func (b *Bot) Run(ctx context.Context) {
	b.log.Info("control bot started")
	b.api.Start(ctx)
}

// Notify sends a vacancy post to the owner with action buttons.
func (b *Bot) Notify(ctx context.Context, p domain.Post) error {
	text := fmt.Sprintf("📌 %s (@%s)\n\n%s", p.ChannelTitle, p.ChannelUsername, truncate(p.Text, maxPostRunes))
	_, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: b.ownerID,
		Text:   text,
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
			{{Text: "✉️ Сопроводительное письмо", CallbackData: callbackLetter + "ru"}},
			{{Text: "🔗 Открыть пост", URL: p.Link()}},
		}},
	})
	return err
}

// ownerOnly drops every update that does not come from the owner.
func (b *Bot) ownerOnly(next tgbot.HandlerFunc) tgbot.HandlerFunc {
	return func(ctx context.Context, api *tgbot.Bot, u *models.Update) {
		var from int64
		switch {
		case u.Message != nil && u.Message.From != nil:
			from = u.Message.From.ID
		case u.CallbackQuery != nil:
			from = u.CallbackQuery.From.ID
		}
		if from != b.ownerID {
			b.log.Warn("ignored update from a stranger", "from", from)
			return
		}
		next(ctx, api, u)
	}
}

const helpText = `Бот мониторит каналы с вакансиями и присылает посты про junior/trainee Go developer.

/add @канал [@канал2 ...] — добавить каналы (можно ссылки t.me/...)
/list — список каналов
/remove @канал — удалить канал

Сопроводительные письма:
/setletter ru — текст письма на русском (сам текст со второй строки или reply на сообщение)
/setletter en — то же для английского
/setcv ru|en — отправь PDF с резюме и подписью /setcv ru (или /setcv en)`

func (b *Bot) onHelp(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	b.reply(ctx, u.Message.Chat.ID, helpText)
}

func (b *Bot) onAdd(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	chatID := u.Message.Chat.ID
	args := strings.Fields(u.Message.Text)[1:]
	if len(args) == 0 {
		b.reply(ctx, chatID, "Использование: /add @канал [@канал2 ...]")
		return
	}
	if b.resolver == nil {
		b.reply(ctx, chatID, "Монитор ещё не запущен, попробуй чуть позже.")
		return
	}

	var lines []string
	for _, arg := range args {
		username, err := ParseChannelRef(arg)
		if err != nil {
			lines = append(lines, "❌ "+err.Error())
			continue
		}
		ch, err := b.resolver.Resolve(ctx, username)
		if err != nil {
			lines = append(lines, fmt.Sprintf("❌ @%s: %v", username, err))
			continue
		}
		switch err := b.store.AddChannel(ctx, ch); {
		case errors.Is(err, storage.ErrExists):
			lines = append(lines, fmt.Sprintf("ℹ️ @%s уже в списке", ch.Username))
		case err != nil:
			b.log.Error("add channel", "err", err)
			lines = append(lines, fmt.Sprintf("❌ @%s: ошибка сохранения", ch.Username))
		default:
			lines = append(lines, fmt.Sprintf("✅ @%s — %s", ch.Username, ch.Title))
		}
	}
	b.reply(ctx, chatID, strings.Join(lines, "\n"))
}

func (b *Bot) onList(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	chatID := u.Message.Chat.ID
	channels, err := b.store.ListChannels(ctx)
	if err != nil {
		b.log.Error("list channels", "err", err)
		b.reply(ctx, chatID, "Не удалось получить список каналов.")
		return
	}
	if len(channels) == 0 {
		b.reply(ctx, chatID, "Каналов пока нет. Добавь первый: /add @канал")
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Отслеживаю каналов: %d\n", len(channels))
	for _, c := range channels {
		fmt.Fprintf(&sb, "• @%s — %s\n", c.Username, c.Title)
	}
	b.reply(ctx, chatID, sb.String())
}

func (b *Bot) onRemove(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	chatID := u.Message.Chat.ID
	args := strings.Fields(u.Message.Text)[1:]
	if len(args) == 0 {
		b.reply(ctx, chatID, "Использование: /remove @канал")
		return
	}
	var lines []string
	for _, arg := range args {
		username, err := ParseChannelRef(arg)
		if err != nil {
			lines = append(lines, "❌ "+err.Error())
			continue
		}
		removed, err := b.store.RemoveChannel(ctx, username)
		switch {
		case err != nil:
			b.log.Error("remove channel", "err", err)
			lines = append(lines, fmt.Sprintf("❌ @%s: ошибка удаления", username))
		case removed:
			lines = append(lines, fmt.Sprintf("🗑 @%s удалён", username))
		default:
			lines = append(lines, fmt.Sprintf("ℹ️ @%s не найден в списке", username))
		}
	}
	b.reply(ctx, chatID, strings.Join(lines, "\n"))
}

func (b *Bot) onSetLetter(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	m := u.Message
	lang, body, err := parseSetLetter(m.Text)
	if err != nil {
		b.reply(ctx, m.Chat.ID, "Использование:\n/setletter ru\n<текст письма со второй строки>\n\nили ответь командой /setletter ru на сообщение с текстом.")
		return
	}
	if body == "" && m.ReplyToMessage != nil {
		body = strings.TrimSpace(m.ReplyToMessage.Text)
	}
	if body == "" {
		b.reply(ctx, m.Chat.ID, "Текст письма пустой. Напиши его со второй строки или ответь на сообщение с текстом.")
		return
	}
	if err := b.store.SetSetting(ctx, keyLetter+lang, body); err != nil {
		b.log.Error("save letter", "err", err)
		b.reply(ctx, m.Chat.ID, "Не удалось сохранить письмо.")
		return
	}
	b.reply(ctx, m.Chat.ID, fmt.Sprintf("✅ Письмо (%s) сохранено, %d символов.", lang, len([]rune(body))))
}

// onSetCVHint handles "/setcv" sent as plain text (without a file).
func (b *Bot) onSetCVHint(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	b.reply(ctx, u.Message.Chat.ID, "Прикрепи PDF-файл и в подписи к нему напиши /setcv ru или /setcv en.")
}

// onOther is the default handler: it catches documents with a /setcv caption.
func (b *Bot) onOther(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	m := u.Message
	if m == nil {
		return
	}
	if m.Document != nil && strings.HasPrefix(m.Caption, "/setcv") {
		b.saveCV(ctx, m)
		return
	}
	if m.Text != "" {
		b.reply(ctx, m.Chat.ID, "Не знаю такой команды. Список команд: /help")
	}
}

func (b *Bot) saveCV(ctx context.Context, m *models.Message) {
	fields := strings.Fields(m.Caption)
	if len(fields) < 2 {
		b.onSetCVHint(ctx, nil, &models.Update{Message: m})
		return
	}
	lang, err := parseLang(fields[1])
	if err != nil {
		b.onSetCVHint(ctx, nil, &models.Update{Message: m})
		return
	}
	if err := b.store.SetSetting(ctx, keyCV+lang, m.Document.FileID); err != nil {
		b.log.Error("save cv", "err", err)
		b.reply(ctx, m.Chat.ID, "Не удалось сохранить резюме.")
		return
	}
	b.reply(ctx, m.Chat.ID, fmt.Sprintf("✅ Резюме (%s) сохранено: %s", lang, m.Document.FileName))
}

func (b *Bot) onLetter(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	if _, err := api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID}); err != nil {
		b.log.Warn("answer callback", "err", err)
	}
	lang := strings.TrimPrefix(cq.Data, callbackLetter)
	if lang != "ru" && lang != "en" {
		return
	}
	b.sendLetter(ctx, cq.From.ID, lang)
}

// sendLetter sends the letter and the CV as two separate messages, so that
// both can be forwarded to a recruiter ("Hide sender name" in the forward dialog).
func (b *Bot) sendLetter(ctx context.Context, chatID int64, lang string) {
	letter, okLetter, err1 := b.store.GetSetting(ctx, keyLetter+lang)
	cv, okCV, err2 := b.store.GetSetting(ctx, keyCV+lang)
	if err := errors.Join(err1, err2); err != nil {
		b.log.Error("load letter", "err", err)
		b.reply(ctx, chatID, "Не удалось загрузить письмо из базы.")
		return
	}
	if !okLetter || !okCV {
		b.reply(ctx, chatID, fmt.Sprintf("Для языка %q не хватает данных. Загрузи текст: /setletter %s, и резюме: PDF с подписью /setcv %s.", lang, lang, lang))
		return
	}

	b.reply(ctx, chatID, letter)
	if _, err := b.api.SendDocument(ctx, &tgbot.SendDocumentParams{
		ChatID:   chatID,
		Document: &models.InputFileString{Data: cv},
	}); err != nil {
		b.log.Error("send cv", "err", err)
		b.reply(ctx, chatID, "Не удалось отправить резюме.")
		return
	}

	otherLang, label := "en", "🇬🇧 English version"
	if lang == "en" {
		otherLang, label = "ru", "🇷🇺 Русская версия"
	}
	if _, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: chatID,
		Text:   "Нужна другая версия?",
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
			{{Text: label, CallbackData: callbackLetter + otherLang}},
		}},
	}); err != nil {
		b.log.Error("send language switch", "err", err)
	}
}

func (b *Bot) reply(ctx context.Context, chatID int64, text string) {
	if _, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: chatID, Text: text}); err != nil {
		b.log.Error("send message", "err", err)
	}
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
