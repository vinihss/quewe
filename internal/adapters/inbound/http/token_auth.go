package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/vinihss/quewe/services/quewe/internal/ports/auth"
)

var errInvalidToken = errors.New("http: invalid or inactive token")

// BearerTokenAuthResolver resolves principals from Authorization: Bearer <token>
// by looking up the token hash through the auth store.
type BearerTokenAuthResolver struct {
	store auth.Store
}

func NewBearerTokenAuthResolver(store auth.Store) BearerTokenAuthResolver {
	return BearerTokenAuthResolver{store: store}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func GenerateAPIToken() (plaintext, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plaintext = "qwt_" + base64.RawURLEncoding.EncodeToString(b)
	hash = hashToken(plaintext)
	return plaintext, hash, nil
}

func (r BearerTokenAuthResolver) Resolve(ctx context.Context) (auth.Principal, error) {
	req, _ := ctx.Value(httpRequestContextKey{}).(*http.Request)
	if req == nil {
		return auth.Principal{}, errAuthRequired
	}
	h := strings.TrimSpace(req.Header.Get("Authorization"))
	if len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") {
		return auth.Principal{}, errAuthRequired
	}
	token := strings.TrimSpace(h[7:])
	if token == "" {
		return auth.Principal{}, errAuthRequired
	}
	if r.store == nil {
		return auth.Principal{}, errAuthNotConfigured
	}
	p, err := r.store.ResolveByTokenHash(ctx, hashToken(token))
	if err != nil {
		return auth.Principal{}, errInvalidToken
	}
	return p, nil
}

// ChainAuthResolver tries resolvers in order; returns first success.
// If a resolver returns errAuthRequired it continues; other errors stop (except
// invalid token treated as unauthorized path).
type ChainAuthResolver struct {
	resolvers []auth.Resolver
}

func NewChainAuthResolver(resolvers ...auth.Resolver) ChainAuthResolver {
	return ChainAuthResolver{resolvers: resolvers}
}

func (c ChainAuthResolver) Resolve(ctx context.Context) (auth.Principal, error) {
	var lastErr error = errAuthRequired
	for _, r := range c.resolvers {
		p, err := r.Resolve(ctx)
		if err == nil {
			return p, nil
		}
		if errors.Is(err, errAuthRequired) {
			lastErr = err
			continue
		}
		if errors.Is(err, errInvalidToken) {
			// explicit bad token: fail as unauthorized
			return auth.Principal{}, errAuthRequired
		}
		return auth.Principal{}, err
	}
	return auth.Principal{}, lastErr
}

// Helper for handlers needing request from context.
func requestFromContext(ctx context.Context) *http.Request {
	req, _ := ctx.Value(httpRequestContextKey{}).(*http.Request)
	return req
}

var _ auth.Resolver = BearerTokenAuthResolver{}
var _ auth.Resolver = ChainAuthResolver{}
