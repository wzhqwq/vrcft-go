package main

import (
	"crypto/rand"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

type RepositoryItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Token   string `json:"token"`
}

type RepositoryListing struct {
	Items []RepositoryItem `json:"items"`
	Issue string           `json:"issue,omitempty"`
}

// ListRepository fetches metadata only. The ZIP name and expected hash stay
// in the session, so the renderer cannot substitute either during download.
func (api *PluginsAPI) ListRepository(index string) RepositoryListing {
	failure := RepositoryListing{Issue: "repository"}
	cmd, err := api.admitFor("", 20*time.Second)
	if err != nil {
		return failure
	}
	defer cmd.release()
	picker := &api.packages
	if !picker.mu.TryLock() {
		return failure
	}
	defer picker.mu.Unlock()
	picker.releases = nil
	picker.pending.cleanup()
	picker.pending = packageSelection{}
	entries, err := picker.repository.List(cmd.ctx, index)
	if err != nil || cmd.ctx.Err() != nil {
		return failure
	}
	picker.releases = make(map[string]pluginpackage.Release)
	picker.generation = cmd.generation
	listing := RepositoryListing{Items: make([]RepositoryItem, 0, len(entries))}
	for _, release := range entries {
		if validatePublicPluginID(release.ID) != nil || release.ID == "steamlink" || release.ID == "pico-connect" {
			continue
		}
		token := rand.Text()
		picker.releases[token] = release
		listing.Items = append(listing.Items, RepositoryItem{ID: release.ID, Name: release.Name, Version: release.Version, Token: token})
	}
	return listing
}

func (api *PluginsAPI) PreviewRelease(token string) PackagePreview {
	failure := PackagePreview{Issue: "download"}
	cmd, err := api.admitFor("", 2*time.Minute)
	if err != nil {
		return failure
	}
	defer cmd.release()
	picker := &api.packages
	if !picker.mu.TryLock() {
		return failure
	}
	defer picker.mu.Unlock()
	release, ok := picker.releases[token]
	if !ok || picker.generation != cmd.generation {
		return failure
	}
	delete(picker.releases, token)
	picker.pending.cleanup()
	picker.pending = packageSelection{}
	path, result, err := picker.repository.Download(cmd.ctx, release, "")
	if err != nil {
		return failure
	}
	preview := picker.review(cmd.backend, cmd.generation, path, release.Origin(), result)
	if preview.Token == "" {
		packageSelection{repository: release.Origin(), path: path}.cleanup()
	}
	return preview
}

func (api *PluginsAPI) DiscardPackage(token string) {
	picker := &api.packages
	picker.mu.Lock()
	defer picker.mu.Unlock()
	if token != "" && token == picker.pending.token {
		picker.pending.cleanup()
		picker.pending = packageSelection{}
	}
}
