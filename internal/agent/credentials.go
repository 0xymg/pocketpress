package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/store"
)

const (
	ReadContent = "content:read"
	WriteDrafts = "draft:write"
	ReadMedia   = "media:read"
	WriteMedia  = "media:write"
	ReadPreview = "preview:read"
	Publish     = "content:publish"
	tokenPrefix = "pp_agent_"
)

var defaultScopes = []string{ReadContent, WriteDrafts, ReadMedia, ReadPreview}
var scopes = []string{ReadContent, WriteDrafts, ReadMedia, WriteMedia, ReadPreview, Publish}

func CreateKey(ctx context.Context, db store.DBTX, key store.AgentKey) (store.AgentKey, string, error) {
	key.Name = strings.TrimSpace(key.Name)
	if len(key.Name) == 0 || len(key.Name) > 120 {
		return store.AgentKey{}, "", &content.ValidationError{Fields: map[string]string{"name": "Enter an agent name of up to 120 bytes."}}
	}
	if key.ExpiresAt != nil && !key.ExpiresAt.After(time.Now()) {
		return store.AgentKey{}, "", &content.ValidationError{Fields: map[string]string{"expires_at": "Expiration must be in the future."}}
	}
	if len(key.Scopes) == 0 {
		key.Scopes = slices.Clone(defaultScopes)
	}
	for i, scope := range key.Scopes {
		if !slices.Contains(scopes, scope) || slices.Contains(key.Scopes[:i], scope) {
			return store.AgentKey{}, "", &content.ValidationError{Fields: map[string]string{"scopes": "Choose unique supported agent scopes."}}
		}
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return store.AgentKey{}, "", err
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(random[:])
	key.Prefix = token[:len(tokenPrefix)+6]
	key, err := store.CreateAgentKey(ctx, db, key, tokenHash(token))
	if err != nil {
		return store.AgentKey{}, "", err
	}
	return key, token, nil
}

func ResolveKey(ctx context.Context, db store.DBTX, authorization string) (store.AgentKey, error) {
	scheme, token, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, tokenPrefix) ||
		len(token) != len(tokenPrefix)+43 {
		return store.AgentKey{}, store.ErrNotFound
	}
	return store.ResolveAgentKey(ctx, db, tokenHash(token), time.Now().UTC())
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
