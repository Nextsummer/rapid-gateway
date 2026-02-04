package filters

import (
	"context"
	"strings"

	"github.com/Nextsummer/rapid-gateway/pkg/core/filter"
	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
	"github.com/Nextsummer/rapid-gateway/pkg/log"
)

const (
	AuthFilterName = "auth"
	HeaderAuth     = "Authorization"
	HeaderXApiKey  = "X-Api-Key"
)

// AuthFilter does simple auth: validates Authorization Bearer or X-Api-Key (placeholder; extend for real token check).
type AuthFilter struct {
	// ApiKeys allowed API keys; empty means only check header presence.
	ApiKeys map[string]struct{}
	// RequireAuth if true, require auth header; if false, only validate when header present.
	RequireAuth bool
}

// NewAuthFilter creates an auth filter; empty apiKeys only checks header presence; requireAuth true returns 401 when missing.
func NewAuthFilter(apiKeys []string, requireAuth bool) *AuthFilter {
	m := make(map[string]struct{})
	for _, k := range apiKeys {
		if k != "" {
			m[k] = struct{}{}
		}
	}
	return &AuthFilter{ApiKeys: m, RequireAuth: requireAuth}
}

// NewAuthFilterAllowAll does not validate auth, placeholder only (pluggable in chain).
func NewAuthFilterAllowAll() *AuthFilter {
	return &AuthFilter{RequireAuth: false}
}

func (f *AuthFilter) Name() string { return AuthFilterName }

func (f *AuthFilter) Do(ctx context.Context, req *model.RapidRequest, next filter.FilterChain) (*model.RapidResponse, error) {
	token := ""
	if auth := req.Header[HeaderAuth]; auth != "" {
		if strings.HasPrefix(strings.TrimSpace(auth), "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if token == "" {
		token = req.Header[HeaderXApiKey]
	}
	if token == "" {
		if f.RequireAuth {
			log.Logger().WithField("trace_id", req.Trace.TraceID).Warn("auth: missing credentials")
			return &model.RapidResponse{
				StatusCode: 401,
				Header:     map[string]string{"Content-Type": "text/plain"},
				Body:       []byte("unauthorized"),
			}, nil
		}
		return next.Next(ctx, req)
	}
	if len(f.ApiKeys) > 0 {
		if _, ok := f.ApiKeys[token]; !ok {
			log.Logger().WithField("trace_id", req.Trace.TraceID).Warn("auth: invalid key")
			return &model.RapidResponse{
				StatusCode: 403,
				Header:     map[string]string{"Content-Type": "text/plain"},
				Body:       []byte("forbidden"),
			}, nil
		}
	}
	return next.Next(ctx, req)
}
