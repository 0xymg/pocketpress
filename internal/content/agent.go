package content

import (
	"context"

	"github.com/pocketpress/pocketpress/internal/store"
)

type agentContextKey struct{}

func WithAgent(ctx context.Context, key store.AgentKey) context.Context {
	return context.WithValue(ctx, agentContextKey{}, key)
}

func AgentFromContext(ctx context.Context) (store.AgentKey, bool) {
	key, ok := ctx.Value(agentContextKey{}).(store.AgentKey)
	return key, ok
}

func recordAgentActivity(ctx context.Context, db store.DBTX, id, action string) error {
	key, ok := AgentFromContext(ctx)
	if !ok {
		return nil
	}
	return store.RecordAgentActivity(ctx, db, id, key, action)
}
