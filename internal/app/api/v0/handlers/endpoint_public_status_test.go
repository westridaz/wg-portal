package handlers

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/h44z/wg-portal/internal/config"
	"github.com/h44z/wg-portal/internal/domain"
)

type fakePublicRepo struct {
	ifaces []domain.Interface
	peers  map[domain.InterfaceIdentifier][]domain.Peer
	stats  map[domain.PeerIdentifier]domain.PeerStatus
}

func (f *fakePublicRepo) GetAllInterfaces(context.Context) ([]domain.Interface, error) {
	return f.ifaces, nil
}

func (f *fakePublicRepo) GetInterfacePeers(_ context.Context, id domain.InterfaceIdentifier) ([]domain.Peer, error) {
	return f.peers[id], nil
}

func (f *fakePublicRepo) GetPeersStats(_ context.Context, ids ...domain.PeerIdentifier) ([]domain.PeerStatus, error) {
	var out []domain.PeerStatus
	for _, id := range ids {
		if s, ok := f.stats[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func newTestEndpoint(t *testing.T, repo PublicStatusRepository, historyFile string) *PublicStatusEndpoint {
	t.Helper()
	cfg := &config.Config{}
	cfg.Statistics.CollectPeerData = true
	return &PublicStatusEndpoint{
		cfg:              cfg,
		repo:             repo,
		enabled:          true,
		started:          time.Now(),
		announcementFile: filepath.Join(t.TempDir(), "announcement.txt"),
		historyFile:      historyFile,
	}
}

func TestCounterDelta(t *testing.T) {
	if got := counterDelta(100, 150); got != 50 {
		t.Fatalf("normal delta: got %d", got)
	}
	if got := counterDelta(500, 20); got != 20 {
		t.Fatalf("counter reset: got %d", got)
	}
}

func TestPublicStatusHistorySurvivesRestart(t *testing.T) {
	// a remote-backend interface counts as up without a kernel link, which keeps the test machine-independent
	iface := domain.Interface{Identifier: "wg-test", Backend: "mikrotik-test"}
	hs := time.Now()
	repo := &fakePublicRepo{
		ifaces: []domain.Interface{iface},
		peers: map[domain.InterfaceIdentifier][]domain.Peer{
			"wg-test": {{Identifier: "p1"}, {Identifier: "p2"}},
		},
		stats: map[domain.PeerIdentifier]domain.PeerStatus{
			"p1": {PeerId: "p1", IsConnected: true, BytesReceived: 1000, BytesTransmitted: 5000, LastHandshake: &hs},
			"p2": {PeerId: "p2", IsConnected: false, BytesReceived: 10, BytesTransmitted: 10},
		},
	}
	file := filepath.Join(t.TempDir(), "history.json")

	e1 := newTestEndpoint(t, repo, file)
	e1.takeSample() // baseline
	repo.stats["p1"] = domain.PeerStatus{PeerId: "p1", IsConnected: true, BytesReceived: 1600, BytesTransmitted: 9000, LastHandshake: &hs}
	e1.takeSample() // +600 rx, +4000 tx

	st, err := e1.get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.ServiceUp || st.InterfacesUp != 1 || st.PeersConnected != 1 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.BytesFromDevice != 600 || st.BytesToDevices != 4000 {
		t.Fatalf("traffic before restart: from=%d to=%d", st.BytesFromDevice, st.BytesToDevices)
	}
	if len(st.History) != 2 {
		t.Fatalf("history before restart: %d samples", len(st.History))
	}

	// "restart": a new endpoint reads the same file
	e2 := newTestEndpoint(t, repo, file)
	e2.loadHistory()
	if len(e2.samples) != 2 {
		t.Fatalf("restored %d samples, want 2", len(e2.samples))
	}
	repo.stats["p1"] = domain.PeerStatus{PeerId: "p1", IsConnected: true, BytesReceived: 1700, BytesTransmitted: 9500, LastHandshake: &hs}
	e2.takeSample() // +100 rx, +500 tx against the restored counters

	st2, err := e2.get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.History) != 3 {
		t.Fatalf("history after restart: %d samples, want 3", len(st2.History))
	}
	if st2.BytesFromDevice != 700 || st2.BytesToDevices != 4500 {
		t.Fatalf("traffic after restart: from=%d to=%d, want 700/4500", st2.BytesFromDevice, st2.BytesToDevices)
	}
	if st2.LastActivity == nil {
		t.Fatal("last activity missing")
	}
}

func TestPublicStatusDropsOldSamples(t *testing.T) {
	file := filepath.Join(t.TempDir(), "history.json")
	e := newTestEndpoint(t, &fakePublicRepo{}, file)
	e.samples = []publicSample{
		{at: time.Now().Add(-25 * time.Hour), connected: 9},
		{at: time.Now().Add(-1 * time.Hour), connected: 2},
	}
	e.saveHistory()

	e2 := newTestEndpoint(t, &fakePublicRepo{}, file)
	e2.loadHistory()
	if len(e2.samples) != 1 || e2.samples[0].connected != 2 {
		t.Fatalf("expected only the recent sample, got %+v", e2.samples)
	}
}
