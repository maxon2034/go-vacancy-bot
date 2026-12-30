package monitor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/skip2/go-qrcode"
	"golang.org/x/term"

	"github.com/maxdachevsky/go-vacancy-bot/internal/config"
)

// Login runs the interactive sign-in flow and stores the session in DataDir.
func Login(ctx context.Context, cfg config.Config) error {
	client := newClient(cfg)
	return client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(termAuth{phone: cfg.Phone}, auth.SendCodeOptions{})
		if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}
		fmt.Printf("Logged in as %s %s (id %d). Session saved to %s/session.json\n",
			self.FirstName, self.LastName, self.ID, cfg.DataDir)
		return nil
	})
}

// noSignUp rejects registration of new accounts: the userbot must be an existing one.
// gotd/td does not ship this helper, it is declared in the library's examples.
type noSignUp struct{}

func (noSignUp) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errors.New("sign up is not supported, use an existing Telegram account")
}

func (noSignUp) AcceptTermsOfService(_ context.Context, tos tg.HelpTermsOfService) error {
	return &auth.SignUpRequired{TermsOfService: tos}
}

// termAuth asks for the login code and 2FA password in the terminal.
type termAuth struct {
	noSignUp
	phone string
}

func (a termAuth) Phone(context.Context) (string, error) { return a.phone, nil }

func (termAuth) Code(_ context.Context, sent *tg.AuthSentCode) (string, error) {
	fmt.Println(describeCodeDelivery(sent))
	fmt.Print("Enter the code (digits only): ")
	code, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(code), err
}

func (termAuth) Password(context.Context) (string, error) {
	fmt.Print("Enter 2FA password: ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	return strings.TrimSpace(string(pw)), err
}

// describeCodeDelivery tells where Telegram sent the login code,
// so the user knows which app or channel to look at.
func describeCodeDelivery(sent *tg.AuthSentCode) string {
	switch sent.Type.(type) {
	case *tg.AuthSentCodeTypeApp:
		return "The code was sent INSIDE the Telegram app (not SMS): open the chat named \"Telegram\" on a device where this account is logged in."
	case *tg.AuthSentCodeTypeSMS:
		return "The code was sent by SMS to the phone number."
	case *tg.AuthSentCodeTypeCall:
		return "Telegram will CALL the phone number and dictate the code."
	case *tg.AuthSentCodeTypeFlashCall, *tg.AuthSentCodeTypeMissedCall:
		return "Telegram will make a missed call: the code is the last digits of the calling number."
	default:
		return fmt.Sprintf("The code was sent via: %T", sent.Type)
	}
}

// LoginQR signs in by scanning a QR code with the Telegram app on the phone
// (Settings -> Devices -> Link Desktop Device). No login code is needed.
func LoginQR(ctx context.Context, cfg config.Config) error {
	dispatcher := tg.NewUpdateDispatcher()
	loggedIn := qrlogin.OnLoginToken(dispatcher)
	client := telegram.NewClient(cfg.APIID, cfg.APIHash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: filepath.Join(cfg.DataDir, "session.json")},
		UpdateHandler:  dispatcher,
	})
	pngPath := filepath.Join(cfg.DataDir, "qr.png")

	return client.Run(ctx, func(ctx context.Context) error {
		defer os.Remove(pngPath)

		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		if !status.Authorized {
			show := func(_ context.Context, token qrlogin.Token) error {
				qr, err := qrcode.New(token.URL(), qrcode.Medium)
				if err != nil {
					return err
				}
				fmt.Println("\nScan this QR in Telegram: Settings -> Devices -> Link Desktop Device")
				fmt.Println(qr.ToSmallString(false))
				if err := qr.WriteFile(320, pngPath); err == nil {
					fmt.Printf("If the QR above does not scan, open the image: %s\n", pngPath)
				}
				return nil
			}

			_, err = client.QR().Auth(ctx, loggedIn, show)
			switch {
			case tgerr.Is(err, "SESSION_PASSWORD_NEEDED"):
				pw, perr := termAuth{}.Password(ctx)
				if perr != nil {
					return perr
				}
				if _, err := client.Auth().Password(ctx, pw); err != nil {
					return fmt.Errorf("2FA password: %w", err)
				}
			case err != nil:
				return fmt.Errorf("qr auth: %w", err)
			}
		}

		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}
		fmt.Printf("Logged in as %s %s (id %d). Session saved to %s\n",
			self.FirstName, self.LastName, self.ID, filepath.Join(cfg.DataDir, "session.json"))
		return nil
	})
}
