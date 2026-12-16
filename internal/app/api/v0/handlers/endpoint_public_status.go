package handlers

// AdGuard Admin theme fork: a public, read-only status summary for the home page.
// It only exposes totals (no names, keys, addresses or users) and is cached briefly,
// so anonymous visitors cannot use it to hammer the database.
//
// Switches:
//   WG_PORTAL_PUBLIC_STATUS=false        turn the endpoint off (it then answers 404)
//   WG_PORTAL_ANNOUNCEMENT_FILE=<path>   announcement text file; default: announcement.txt next to the
//                                        config file. Edit it any time; empty or missing = no banner.

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-pkgz/routegroup"

	"github.com/h44z/wg-portal/internal/app/api/core/respond"
	"github.com/h44z/wg-portal/internal/config"
	"github.com/h44z/wg-portal/internal/domain"
)

const (
	publicStatusMaxAge     = 15 * time.Second
	publicSampleInterval   = 5 * time.Minute
	publicHistoryWindow    = 24 * time.Hour
	publicAnnouncementSize = 500 // characters
)

// PublicStatusRepository is the read-only data the public status needs.
type PublicStatusRepository interface {
	GetAllInterfaces(ctx context.Context) ([]domain.Interface, error)
	GetInterfacePeers(ctx context.Context, id domain.InterfaceIdentifier) ([]domain.Peer, error)
	GetPeersStats(ctx context.Context, ids ...domain.PeerIdentifier) ([]domain.PeerStatus, error)
}

// PublicStatusSample is one point of the 24 hour history.
type PublicStatusSample struct {
	Time      time.Time `json:"T"`
	Connected int       `json:"C"`
}

// PublicStatus is the JSON answer of GET /api/v0/public/status.
type PublicStatus struct {
	ServiceUp       bool       `json:"ServiceUp"`       // at least one enabled interface is actually up
	InterfacesTotal int        `json:"InterfacesTotal"` // all configured interfaces
	InterfacesUp    int        `json:"InterfacesUp"`    // enabled interfaces whose network link is up
	StatsEnabled    bool       `json:"StatsEnabled"`    // false when peer statistics collection is off
	PeersConnected  int        `json:"PeersConnected"`  // peers with a recent handshake or ping
	LastActivity    *time.Time `json:"LastActivity"`    // newest handshake of any peer
	StartedAt       time.Time  `json:"StartedAt"`       // when this WireGuard Portal process started
	UpdatedAt       time.Time  `json:"UpdatedAt"`       // when these numbers were computed

	History         []PublicStatusSample `json:"History"`         // connected peers, every 5 minutes, last 24 h
	PeakConnected   int                  `json:"PeakConnected"`   // highest value in History (and now)
	HistorySince    time.Time            `json:"HistorySince"`    // oldest sample (history restarts with the service)
	BytesToDevices  uint64               `json:"BytesToDevices"`  // sent by the server to peers, last 24 h
	BytesFromDevice uint64               `json:"BytesFromDevice"` // received by the server from peers, last 24 h

	Announcement string `json:"Announcement"` // admin notice, empty = none
}

// one sampler point: connected count and the traffic since the previous sample
type publicSample struct {
	at        time.Time
	connected int
	rx, tx    uint64
}

// a snapshot of the numbers computed from the database
type publicSnapshot struct {
	status   PublicStatus
	counters map[domain.PeerIdentifier][2]uint64 // per peer: received, transmitted
}

type PublicStatusEndpoint struct {
	cfg              *config.Config
	repo             PublicStatusRepository
	enabled          bool
	started          time.Time
	announcementFile string

	mu       sync.Mutex
	cached   *PublicStatus
	samples  []publicSample
	counters map[domain.PeerIdentifier][2]uint64
}

func NewPublicStatusEndpoint(cfg *config.Config, repo PublicStatusRepository) *PublicStatusEndpoint {
	enabled := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("WG_PORTAL_PUBLIC_STATUS"))); v == "false" || v == "0" || v == "no" {
		enabled = false
	}

	e := &PublicStatusEndpoint{
		cfg:              cfg,
		repo:             repo,
		enabled:          enabled,
		started:          time.Now(),
		announcementFile: announcementPath(),
	}

	if enabled {
		go e.sampler()
	}

	return e
}

// announcementPath: explicit env var, else announcement.txt next to the config file
// (same lookup as config.GetConfig).
func announcementPath() string {
	if p := strings.TrimSpace(os.Getenv("WG_PORTAL_ANNOUNCEMENT_FILE")); p != "" {
		return p
	}
	cfgFile := "config/config.yaml"
	if env := os.Getenv("WG_PORTAL_CONFIG"); env != "" {
		cfgFile = env
	} else if _, err := os.Stat(cfgFile); os.IsNotExist(err) {
		cfgFile = "config/config.yml"
	}
	return filepath.Join(filepath.Dir(cfgFile), "announcement.txt")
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

		w.Header().Set("Cache-Control", "no-cache")
		respond.JSON(w, http.StatusOK, status)
	}
}

// sampler records the connected count and traffic every 5 minutes for the 24 hour history.
func (e *PublicStatusEndpoint) sampler() {
	e.takeSample()
	ticker := time.NewTicker(publicSampleInterval)
	defer ticker.Stop()
	for range ticker.C {
		e.takeSample()
	}
}

func (e *PublicStatusEndpoint) takeSample() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	snap, err := e.compute(ctx)
	if err != nil {
		slog.Warn("public status sample failed", "error", err)
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	var rx, tx uint64
	if e.counters != nil { // first sample is only a baseline for traffic
		for id, cur := range snap.counters {
			last, seen := e.counters[id]
			if !seen {
				continue // new peer: its counter becomes the baseline
			}
			rx += counterDelta(last[0], cur[0])
			tx += counterDelta(last[1], cur[1])
		}
	}
	e.counters = snap.counters

	now := time.Now()
	e.samples = append(e.samples, publicSample{at: now, connected: snap.status.PeersConnected, rx: rx, tx: tx})
	cut := 0
	for cut < len(e.samples) && now.Sub(e.samples[cut].at) > publicHistoryWindow {
		cut++
	}
	e.samples = e.samples[cut:]
}

// counterDelta handles WireGuard counters that restart from zero (interface or peer reset).
func counterDelta(last, cur uint64) uint64 {
	if cur >= last {
		return cur - last
	}
	return cur
}

func (e *PublicStatusEndpoint) get(ctx context.Context) (*PublicStatus, error) {
	e.mu.Lock()
	cached := e.cached
	e.mu.Unlock()
	if cached != nil && time.Since(cached.UpdatedAt) < publicStatusMaxAge {
		return cached, nil
	}

	snap, err := e.compute(ctx)
	if err != nil {
		if cached != nil {
			return cached, nil // serve the last good numbers rather than an error
		}
		return nil, err
	}

	status := snap.status
	status.Announcement = e.readAnnouncement()

	e.mu.Lock()
	defer e.mu.Unlock()

	status.PeakConnected = status.PeersConnected
	status.HistorySince = status.UpdatedAt
	status.History = make([]PublicStatusSample, 0, len(e.samples))
	for i, s := range e.samples {
		if i == 0 {
			status.HistorySince = s.at
		}
		status.History = append(status.History, PublicStatusSample{Time: s.at, Connected: s.connected})
		if s.connected > status.PeakConnected {
			status.PeakConnected = s.connected
		}
		status.BytesFromDevice += s.rx
		status.BytesToDevices += s.tx
	}
	// traffic since the newest sample, so the total moves between samples too
	if e.counters != nil {
		for id, cur := range snap.counters {
			if last, seen := e.counters[id]; seen {
				status.BytesFromDevice += counterDelta(last[0], cur[0])
				status.BytesToDevices += counterDelta(last[1], cur[1])
			}
		}
	}

	e.cached = &status
	return &status, nil
}

func (e *PublicStatusEndpoint) readAnnouncement() string {
	data, err := os.ReadFile(e.announcementFile)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("cannot read announcement file", "file", e.announcementFile, "error", err)
		}
		return ""
	}
	text := strings.TrimSpace(string(data))
	if r := []rune(text); len(r) > publicAnnouncementSize {
		text = string(r[:publicAnnouncementSize])
	}
	return text
}

// linkUp reports whether the interface really exists and is up on this machine.
// Interfaces managed by a remote backend (MikroTik, pfSense, ...) cannot be checked here and count as up.
func linkUp(iface *domain.Interface) bool {
	if iface.Backend != "" && string(iface.Backend) != config.LocalBackendName {
		return true
	}
	nic, err := net.InterfaceByName(string(iface.Identifier))
	if err != nil {
		return false
	}
	return nic.Flags&net.FlagUp != 0
}

func (e *PublicStatusEndpoint) compute(ctx context.Context) (*publicSnapshot, error) {
	snap := &publicSnapshot{
		status: PublicStatus{
			StatsEnabled: e.cfg.Statistics.CollectPeerData,
			StartedAt:    e.started,
			UpdatedAt:    time.Now(),
		},
		counters: make(map[domain.PeerIdentifier][2]uint64),
	}
	status := &snap.status

	interfaces, err := e.repo.GetAllInterfaces(ctx)
	if err != nil {
		return nil, err
	}

	var peerIds []domain.PeerIdentifier
	for i := range interfaces {
		iface := &interfaces[i]
		status.InterfacesTotal++
		if iface.IsDisabled() || !linkUp(iface) {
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
			s := &stats[i]
			if s.IsConnected {
				status.PeersConnected++
			}
			if s.LastHandshake != nil && (status.LastActivity == nil || s.LastHandshake.After(*status.LastActivity)) {
				t := *s.LastHandshake
				status.LastActivity = &t
			}
			snap.counters[s.PeerId] = [2]uint64{s.BytesReceived, s.BytesTransmitted}
		}
	}

	return snap, nil
}
