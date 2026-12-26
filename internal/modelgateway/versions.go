package modelgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"sync"
	"time"
)

const (
	versionTime = 30 * time.Second // for one catalog
	maxVersion  = 200              // characters, the limit of the column
)

// Catalog is a public list of a provider that says which version of each model it
// runs now. It is for providers that change the model behind a name.
type Catalog struct {
	Address string
	// Read returns the versions by the name of the model.
	Read func(body []byte) (map[string]string, error)
}

// versions are those that the catalogs named last, by the name of the model.
type versions struct {
	mu sync.Mutex
	of map[string]string
}

func (v *versions) get(model string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.of[model]
}

func (v *versions) set(p *Provider, found map[string]string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.of == nil {
		v.of = map[string]string{}
	}
	for _, m := range p.Models {
		version := found[m.Name]
		if len(version) > maxVersion || version != clean(version) {
			version = ""
		}
		if before := v.of[m.Name]; before != version {
			log.Printf("the model %s of %s has the version %q now, before %q", m.Name, p.Name, version, before)
		}
		v.of[m.Name] = version
	}
}

// WatchVersions reads the catalogs again and again until the context ends. A call
// never waits for it: decide holds a lock in the database, so it takes what is
// known. A call soon after a change can therefore get the version before.
func (g *Gateway) WatchVersions(ctx context.Context, every time.Duration) {
	for {
		g.readVersions(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// readVersions asks only providers for which there is a key, so a deployment
// without one sends nothing. After a failure, the last known versions stay.
func (g *Gateway) readVersions(ctx context.Context) {
	providers := map[string]*Provider{}
	for _, t := range targets {
		providers[t.provider.Name] = t.provider
	}
	for p := range maps.Values(providers) {
		if p.Catalog == nil {
			continue
		}
		if _, err := g.key(p.Name); err != nil {
			continue
		}
		found, err := g.readCatalog(ctx, p.Catalog)
		if err != nil {
			log.Printf("the versions of the models of %s cannot be read, so the last known ones stay: %s", p.Name, shorten(err.Error()))
			continue
		}
		g.versions.set(p, found)
	}
}

// readCatalog sends no key: the list is public.
func (g *Gateway) readCatalog(ctx context.Context, c *Catalog) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Address, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	return c.Read(body)
}

// huggingFaceVersions reads a list of models in which hugging_face_id names the
// weights, such as deepseek-ai/DeepSeek-V4.1-Flash-1214.
func huggingFaceVersions(body []byte) (map[string]string, error) {
	var list struct {
		Data []struct {
			ID      string `json:"id"`
			Weights string `json:"hugging_face_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("the catalog cannot be read: %w", err)
	}
	if len(list.Data) == 0 {
		return nil, errors.New("the catalog has no models")
	}
	found := map[string]string{}
	for _, m := range list.Data {
		found[m.ID] = m.Weights
	}
	return found, nil
}
