package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The captcha is proof of work, in the style of ALTCHA. The server picks a
// secret number and sends SHA-256(salt.number); the browser tries numbers
// until one fits. The salt is "random.expiry.highest number".

const captchaLife = 10 * time.Minute

// baseWork is the highest secret number for a visitor's first links, so the
// browser needs half as many hashes on average. A variable for the tests.
var baseWork int64 = 600_000

type captcha struct {
	key  [32]byte // new at every start, which makes older challenges invalid
	mu   sync.Mutex
	used map[string]time.Time // solved challenges, until they expire
	now  func() time.Time
}

type challenge struct {
	Salt      string `json:"salt"`
	Hash      string `json:"hash"`
	Signature string `json:"signature"`
	Max       int64  `json:"max"`
}

type solution struct {
	Salt      string
	Number    int64
	Signature string
}

func newCaptcha() *captcha {
	c := &captcha{used: map[string]time.Time{}, now: time.Now}
	rand.Read(c.key[:])
	return c
}

func (c *captcha) sign(hash string) string {
	m := hmac.New(sha256.New, c.key[:])
	m.Write([]byte(hash))
	return hex.EncodeToString(m.Sum(nil))
}

func captchaHash(salt string, number int64) string {
	sum := sha256.Sum256([]byte(salt + "." + strconv.FormatInt(number, 10)))
	return hex.EncodeToString(sum[:])
}

func (c *captcha) issue(work int64) challenge {
	n, err := rand.Int(rand.Reader, big.NewInt(work+1))
	if err != nil {
		panic(err)
	}
	// Short enough for salt and number to fit in one SHA-256 block.
	salt := fmt.Sprintf("%s.%d.%d", rand.Text()[:16], c.now().Add(captchaLife).Unix(), work)
	hash := captchaHash(salt, n.Int64())
	return challenge{salt, hash, c.sign(hash), work}
}

// accept checks a solution. Each one is accepted only once.
func (c *captcha) accept(s solution) bool {
	hash := captchaHash(s.Salt, s.Number)
	if !hmac.Equal([]byte(c.sign(hash)), []byte(s.Signature)) {
		return false
	}
	parts := strings.Split(s.Salt, ".")
	if len(parts) != 3 {
		return false
	}
	unix, err := strconv.ParseInt(parts[1], 10, 64)
	expires, now := time.Unix(unix, 0), c.now()
	if err != nil || !now.Before(expires) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, t := range c.used {
		if !now.Before(t) {
			delete(c.used, k)
		}
	}
	if _, again := c.used[hash]; again {
		return false
	}
	c.used[hash] = expires
	return true
}

// getCaptcha hands out a challenge, a harder one to whoever made many links.
func (s *Server) getCaptcha(w http.ResponseWriter, r *http.Request) {
	recent := s.creations.lastHour(s.visitor(r))
	reply(w, http.StatusOK, s.captcha.issue(baseWork<<min(recent/5, 3)))
}

const captchaMessage = "The check that you're not a robot didn't work. Try again."

// badCaptcha refuses a request. The page knows this field and tries once more
// by itself, for example after the server restarted.
func badCaptcha(w http.ResponseWriter) {
	fail(w, http.StatusForbidden, "captcha", captchaMessage)
}
