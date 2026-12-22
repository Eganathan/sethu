package platform

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/store"
)

// A second step for the owner: with it on, the owner key alone opens nothing.
// It only asks for a code, sent to a private Telegram chat, and the code gives
// a session that stands in for the key.

const (
	signInPath   = "/api/v1/signin"
	sessionLasts = 12 * time.Hour
	codeLasts    = 5 * time.Minute
	codeWait     = 30 * time.Second // between two messages
	codeTries    = 5
)

type signInCodes struct {
	mu     sync.Mutex
	code   string
	sentAt time.Time
	tries  int
}

// twoFactorChat is where codes go, or "" when the second step is off. It is
// fixed when turned on, so changing the Telegram settings cannot move it.
func (p *Platform) twoFactorChat() (string, error) {
	rows, err := p.Store.ListKeys("")
	if err != nil {
		return "", err
	}
	for _, k := range rows {
		if k.Name == auth.TwoFactorName && k.RevokedAt == "" {
			return k.Addresses, nil
		}
	}
	return "", nil
}

func (p *Platform) twoFactorOn() bool {
	chat, err := p.twoFactorChat()
	return err != nil || chat != ""
}

// privateChat is the owner's own chat with the bot. A group or a channel has a
// name or a negative number, and others would read the code there.
func (p *Platform) privateChat() string {
	s := p.Defs.Settings()
	for _, chat := range []string{s.TelegramUser, s.TelegramChat} {
		if n, err := strconv.ParseInt(chat, 10, 64); err == nil && n > 0 {
			return chat
		}
	}
	return ""
}

// sendCode sends a new code, unless one has just gone out.
func (p *Platform) sendCode(r *http.Request, chat string) error {
	p.codes.mu.Lock()
	defer p.codes.mu.Unlock()
	if p.codes.code != "" && time.Since(p.codes.sentAt) < codeWait {
		return nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n)
	if err := p.sendTo(r.Context(), chat, "Sethu sign-in code: "+code+"\nIt works once, for five minutes. If you did not ask for it, replace your owner key."); err != nil {
		return err
	}
	p.codes.code, p.codes.sentAt, p.codes.tries = code, time.Now(), 0
	return nil
}

// useCode spends the code if it is right.
func (p *Platform) useCode(given string) bool {
	p.codes.mu.Lock()
	defer p.codes.mu.Unlock()
	if p.codes.code == "" || p.codes.tries >= codeTries || time.Since(p.codes.sentAt) > codeLasts {
		return false
	}
	p.codes.tries++
	if subtle.ConstantTimeCompare([]byte(given), []byte(p.codes.code)) != 1 {
		return false
	}
	p.codes.code = ""
	return true
}

func (p *Platform) wrongCode(w http.ResponseWriter, r *http.Request) {
	p.fail(w, r, 422, "WRONG_CODE", "That code is wrong or has expired.", false)
}

func (p *Platform) newSession(w http.ResponseWriter, r *http.Request) {
	plain, hash := auth.NewAPIKey()
	if err := p.Store.SweepSessions(auth.SessionName, time.Now().Add(-sessionLasts)); err != nil {
		p.failed(w, r, err)
		return
	}
	if err := p.Store.AddSignInRow(auth.SessionName, auth.OwnerScopes, hash); err != nil {
		p.failed(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, envelope{Data: map[string]any{"key": plain}})
}

// signIn takes the owner key, and the code when the second step is on. It
// answers with the key to use from now on.
func (p *Platform) signIn(w http.ResponseWriter, r *http.Request) {
	given := r.Header.Get("X-API-Key")
	key, err := p.Store.KeyByHash(auth.HashKey(given))
	if err != nil || key.RevokedAt != "" || onPublicDomain(r) {
		if !p.failures.take(failuresPerMinute) {
			p.tooMany(w, r, "Too many wrong keys. Try again in a minute.")
			return
		}
		p.unauthorized(w, r)
		return
	}
	if key.Project != "" || key.Name != auth.OwnerName {
		p.fail(w, r, 403, "NOT_OWNER", "That is not the owner key. Sign in with your owner key.", false)
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !p.decode(w, r, &in, 1024) {
		return
	}
	chat, err := p.twoFactorChat()
	switch {
	case err != nil:
		p.failed(w, r, err)
	case chat == "":
		writeJSON(w, 200, envelope{Data: map[string]any{"key": given}})
	case in.Code == "":
		if err := p.sendCode(r, chat); err != nil {
			p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error()+" On the server, sethu owner reset turns the code off.", true)
			return
		}
		writeJSON(w, 200, envelope{Data: map[string]any{"code_sent": true}})
	case !p.useCode(in.Code):
		p.wrongCode(w, r)
	default:
		p.newSession(w, r)
	}
}

// turnOnTwoFactor first sends a code, and turns on only when it comes back.
func (p *Platform) turnOnTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !p.decode(w, r, &in, 1024) {
		return
	}
	chat := p.privateChat()
	if p.Defs.Secret(telegramToken) == "" || chat == "" {
		p.fail(w, r, 409, "NOT_SET_UP", "Under Connections, Telegram, save the bot token and your own chat number first. A group or channel will not do.", false)
		return
	}
	if in.Code == "" {
		if err := p.sendCode(r, chat); err != nil {
			p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
			return
		}
		writeJSON(w, 200, envelope{Data: map[string]any{"code_sent": true}})
		return
	}
	if !p.useCode(in.Code) {
		p.wrongCode(w, r)
		return
	}
	_, hash := auth.NewAPIKey() // the row only records that it is on, and where
	if err := p.Store.CreateKey(store.APIKey{Name: auth.TwoFactorName, KeyHash: hash, Addresses: chat}); err != nil {
		p.failed(w, r, err)
		return
	}
	p.newSession(w, r)
}

func (p *Platform) turnOffTwoFactor(w http.ResponseWriter, r *http.Request) {
	if err := auth.EndTwoFactor(p.Store, auth.HashKey(r.Header.Get("X-API-Key"))); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// endSession is sign-out. With the owner key itself there is nothing to end.
func (p *Platform) endSession(w http.ResponseWriter, r *http.Request) {
	key, err := p.Store.KeyByHash(auth.HashKey(r.Header.Get("X-API-Key")))
	if err == nil && key.Name == auth.SessionName && key.Project == "" {
		err = p.Store.RevokeKey(key.ID)
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// secondStep turns what a key resolved to into what it may do now.
func (p *Platform) secondStep(r *http.Request, pr auth.Principal) (auth.Principal, error) {
	if pr.Kind != "api_key" || pr.Project != "" {
		return pr, nil
	}
	switch pr.Name {
	case auth.OwnerName:
		if chat, err := p.twoFactorChat(); err != nil || chat != "" {
			return auth.Principal{}, auth.ErrBadCredential
		}
	case auth.SessionName:
		key, err := p.Store.KeyByHash(auth.HashKey(r.Header.Get("X-API-Key")))
		if err != nil {
			return auth.Principal{}, auth.ErrBadCredential
		}
		if made, err := time.Parse(time.RFC3339, key.CreatedAt); err != nil || time.Since(made) > sessionLasts {
			return auth.Principal{}, auth.ErrBadCredential
		}
		pr.Name = auth.OwnerName
	}
	return pr, nil
}
