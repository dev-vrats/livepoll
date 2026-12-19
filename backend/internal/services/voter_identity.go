package services

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	VoterCookieName   = "lp_voter"
	voterCookieMaxAge = 365 * 24 * 60 * 60
)

type VoterIdentity struct {
	secret       []byte
	isProduction bool
}

func NewVoterIdentity(secret string, isProduction bool) *VoterIdentity {
	return &VoterIdentity{
		secret:       []byte(secret),
		isProduction: isProduction,
	}
}

// Resolve reads and verifies the signed voter cookie (or generates a new one),
// sets the HttpOnly cookie if needed, and returns voterKey = HMAC(secret, cookieId + hashedIP).
func (v *VoterIdentity) Resolve(w http.ResponseWriter, r *http.Request, clientIP string) string {
	cookieID := v.ensureCookieID(w, r)
	ipHash := v.hmacHex("ip:" + clientIP)
	return v.hmacHex(cookieID + ":" + ipHash)
}

func (v *VoterIdentity) EnsureCookie(w http.ResponseWriter, r *http.Request) {
	v.ensureCookieID(w, r)
}

func (v *VoterIdentity) ensureCookieID(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(VoterCookieName); err == nil {
		if id, ok := v.verifyCookieValue(c.Value); ok {
			return id
		}
	}

	id := newRandomHex(16)
	signed := id + "." + v.hmacHex("cookie:"+id)
	sameSite := http.SameSiteLaxMode
	if v.isProduction {
		sameSite = http.SameSiteNoneMode
	}

	http.SetCookie(w, &http.Cookie{
		Name:     VoterCookieName,
		Value:    signed,
		Path:     "/",
		MaxAge:   voterCookieMaxAge,
		HttpOnly: true,
		Secure:   v.isProduction,
		SameSite: sameSite,
	})
	return id
}

func (v *VoterIdentity) verifyCookieValue(value string) (string, bool) {
	id, sigHex, ok := strings.Cut(value, ".")
	if !ok || id == "" || sigHex == "" {
		return "", false
	}

	expectedSig := v.hmacBytes("cookie:" + id)
	actualSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return "", false
	}
	if !hmac.Equal(expectedSig, actualSig) {
		return "", false
	}
	return id, true
}

func (v *VoterIdentity) hmacBytes(msg string) []byte {
	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write([]byte(msg))
	return mac.Sum(nil)
}

func (v *VoterIdentity) hmacHex(msg string) string {
	return hex.EncodeToString(v.hmacBytes(msg))
}

func newRandomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(buf)
}
