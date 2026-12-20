package scrape

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"javboss/internal/util"
)

type codeGroup string

const (
	censoredGroup   codeGroup = "censored"
	uncensoredGroup codeGroup = "uncensored"
	fc2Group        codeGroup = "fc2"
)

// Only the censored rule rejects a result based on the provider's classification.
func (group codeGroup) rejects(info *JavInfo) bool {
	return group == censoredGroup && info.IsUncensored != nil && *info.IsUncensored
}

// ResolveJavByCodes queries the default client using the automatic provider strategy.
func ResolveJavByCodes(ctx context.Context, candidates util.JavCodeCandidates) (*JavInfo, error) {
	return defaultMetadataClient.ResolveJavByCodes(ctx, candidates)
}

// ResolveJavByCodes tries censored, uncensored and FC2 candidates in order.
// Lookup failures are returned only if no candidate matches.
func (c *MetadataClient) ResolveJavByCodes(ctx context.Context, candidates util.JavCodeCandidates) (*JavInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var failures []error
	lookup := func(code string, group codeGroup) (*JavInfo, error) {
		for _, provider := range providersForCode(code, group) {
			info, err := c.lookupJavByCode(ctx, code, provider, group)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if err != nil {
				if !errors.Is(err, ErrNotFound) {
					failures = append(failures, fmt.Errorf("resolve jav provider=%s code=%s: %w", provider, code, err))
				}
				continue
			}
			if info == nil || group.rejects(info) {
				continue
			}
			return info, nil
		}
		return nil, nil
	}

	for _, code := range candidates.Censored {
		if info, err := lookup(code, censoredGroup); err != nil || info != nil {
			return info, err
		}
	}
	for _, code := range candidates.Uncensored {
		if info, err := lookup(code, uncensoredGroup); err != nil || info != nil {
			return info, err
		}
	}
	for _, code := range candidates.FC2 {
		if info, err := lookup(code, fc2Group); err != nil || info != nil {
			return info, err
		}
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return nil, ErrNotFound
}

// FC2Providers returns the lookup order shared by metadata and cover downloads.
func FC2Providers() []Provider {
	return []Provider{ProviderAirAV, ProviderFreeJavBT, ProviderAvsox}
}

func providersForCode(code string, group codeGroup) []Provider {
	switch group {
	case fc2Group:
		return FC2Providers()
	case uncensoredGroup:
		return []Provider{ProviderJavBus, ProviderAvsox}
	}

	code = strings.ToUpper(strings.TrimSpace(code))
	switch {
	case strings.HasPrefix(code, "GANA-"):
		return []Provider{ProviderJavMenu, ProviderJavBus}
	case strings.HasPrefix(code, "STARS-"):
		return []Provider{ProviderJavBus, ProviderAvmoo}
	case strings.HasPrefix(code, "AP-"):
		return []Provider{ProviderAvmoo}
	default:
		return []Provider{ProviderJavBus}
	}
}
