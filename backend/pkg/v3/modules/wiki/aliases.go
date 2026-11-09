package wiki

import "context"

type acceptedAliasGroupResolver interface {
	ResolveAliasGroup(context.Context, string) ([]string, error)
}

func (w *Wiki) acceptedTagGroup(ctx context.Context, tag string) ([]string, error) {
	if w.aliases == nil {
		return []string{tag}, nil
	}
	return w.aliases.ResolveAliasGroup(ctx, tag)
}
