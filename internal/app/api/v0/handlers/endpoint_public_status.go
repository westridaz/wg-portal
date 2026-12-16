package handlers

// AdGuard Admin theme fork: a public, read-only status summary for the home page.
// It only exposes totals (no names, keys, addresses or users) and is cached briefly,
// so anonymous visitors cannot use it to hammer the database.
// Set WG_PORTAL_PUBLIC_STATUS=false to switch it off (the endpoint then answers 404).

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-pkgz/routegroup"

	"github.com/h44z/wg-portal/internal/app/api/core/respond"
	"github.com/h44z/wg-portal/internal/config"
	"github.com/h44z/wg-portal/internal/domain"
)

// PublicStatusRepository is the read-only data the public status needs.
type PublicStatusRepository interface {
	GetAllInterfaces(ctx context.Context) ([]domain.Interface, error)
	GetInterfacePeers(ctx context.Context, id domain.InterfaceIdentifier) ([]domain.Peer, error)
	GetPeersStats(ctx context.Context, ids ...domain.PeerIdentifier) ([]domain.PeerStatus, error)
}

// PublicStatus is the JSON answer of GET /api/v0/public/status.
type PublicStatus struct {
	ServiceUp       bool      `json:"ServiceUp"`       // at least one interface is enabled
	InterfacesTotal int       `json:"InterfacesTotal"` // all configured interfaces
	InterfacesUp    int       `json:"InterfacesUp"`    // interfaces that are not disabled
	StatsEnabled    bool      `json:"StatsEnabled"`    // false when peer statistics collection is off
	PeersConnected  int       `json:"PeersConnected"`  // peers with a recent handshake or ping
	StartedAt       time.Time `json:"StartedAt"`       // when this WireGuard Portal process started
	UpdatedAt       time.Time `json:"UpdatedAt"`       // when these numbers were computed
}

type PublicStatusEndpoint struct {
	cfg     *config.Config
	repo    PublicStatusRepository
	enabled bool
	started time.Time
	maxAge  time.Duration

	mu     sync.Mutex
	cached *PublicStatus
}

func NewPublicStatusEndpoint(cfg *config.Config, repo PublicStatusRepository) *PublicStatusEndpoint {
	enabled := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("WG_PORTAL_PUBLIC_STATUS"))); v == "false" || v == "0" || v == "no" {
		enabled = false
	}

	return &PublicStatusEndpoint{
		cfg:     cfg,
		repo:    repo,
		enabled: enabled,
		started: time.Now(),
		maxAge:  15 * time.Second,
	}
}

func (e *PublicStatusEndpoint) GetName() string {
	return "PublicStatusEndpoint"
}

func (e *PublicStatusEndpoint) RegisterRoutes(g *routegroup.Bundle) {
	apiGroup := g.Mount("/public")

	apiGroup.HandleFunc("GET /status", e.handleStatusGet())
}

// handleStatusGet returns the public status summary.
//
// @ID public_handleStatusGet
// @Tags Public
// @Summary Get a public, anonymous status summary (totals only).
// @Produce json
// @Success 200 {object} PublicStatus
// @Failure 404
// @Failure 500
// @Router /public/status [get]
func (e *PublicStatusEndpoint) handleStatusGet() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !e.enabled {
			respond.Status(w, http.StatusNotFound)
			return
		}

		status, err := e.get(r.Context())
		if err != nil {
			slog.Error("failed to compute public status", "error", err)
			respond.Status(w, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Cache-Control", "public, max-age=15")
		respond.JSON(w, http.StatusOK, status)
	}
}

func (e *PublicStatusEndpoint) get(ctx context.Context) (*PublicStatus, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.cached != nil && time.Since(e.cached.UpdatedAt) < e.maxAge {
		return e.cached, nil
	}

	status, err := e.compute(ctx)
	if err != nil {
		if e.cached != nil {
			return e.cached, nil // serve the last good numbers rather than an error
		}
		return nil, err
	}
	e.cached = status
	return status, nil
}

func (e *PublicStatusEndpoint) compute(ctx context.Context) (*PublicStatus, error) {
	status := &PublicStatus{
		StatsEnabled: e.cfg.Statistics.CollectPeerData,
		StartedAt:    e.started,
		UpdatedAt:    time.Now(),
	}

	interfaces, err := e.repo.GetAllInterfaces(ctx)
	if err != nil {
		return nil, err
	}

	var peerIds []domain.PeerIdentifier
	for i := range interfaces {
		iface := &interfaces[i]
		status.InterfacesTotal++
		if iface.IsDisabled() {
			continue
		}
		status.InterfacesUp++

		if !status.StatsEnabled {
			continue
		}
		peers, err := e.repo.GetInterfacePeers(ctx, iface.Identifier)
		if err != nil {
			return nil, err
		}
		for j := range peers {
			if !peers[j].IsDisabled() {
				peerIds = append(peerIds, peers[j].Identifier)
			}
		}
	}
	status.ServiceUp = status.InterfacesUp > 0

	if status.StatsEnabled && len(peerIds) > 0 {
		stats, err := e.repo.GetPeersStats(ctx, peerIds...)
		if err != nil {
			return nil, err
		}
		for i := range stats {
			if stats[i].IsConnected {
				status.PeersConnected++
			}
		}
	}

	return status, nil
}
