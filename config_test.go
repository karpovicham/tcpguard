package tcpguard

import (
	"testing"
	"time"
)

func TestSettings(t *testing.T) {
	var s Server

	cfg, err := s.settings()

	want := settings{5, 10, 100, 30 * time.Second, 2 * time.Minute, 30 * time.Second, 10 * time.Second, 30 * time.Minute}
	if err != nil || cfg != want {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}

	s.Timeout = time.Second
	s.IdleTimeout = 3 * time.Second

	cfg, err = s.settings()
	if err != nil || cfg.idle != 3*time.Second || cfg.request != time.Second || cfg.ttl != DefaultSessionTTL {
		t.Fatalf("overrides: %+v %v", cfg, err)
	}

	for _, invalid := range []*Server{
		{MaxPeers: -1}, {MaxConnections: -1}, {MessagesPerMinute: -1}, {Timeout: -1},
		{RequestTimeout: -1}, {HandshakeTimeout: -1}, {IdleTimeout: -1}, {WriteTimeout: -1}, {SessionTTL: -1},
	} {
		if _, err := invalid.settings(); err == nil {
			t.Fatal("negative value accepted")
		}
	}
}
