package network_test

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/adapters/network"
	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

func TestCheckSucceedsAgainstTLSServer(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	prober := network.New(5 * time.Second)
	prober.TLSConfig = &tls.Config{InsecureSkipVerify: true}

	result, err := prober.Check(context.Background(), model.CheckTarget{URL: server.URL})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK {
		t.Fatalf("OK = false, причина: %s", result.Err)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d", result.StatusCode)
	}
	if len(result.Resolved) == 0 {
		t.Fatal("ожидали хотя бы один адрес в Resolved")
	}
}

func TestCheckRejectsNonHTTPS(t *testing.T) {
	prober := network.New(time.Second)
	if _, err := prober.Check(context.Background(), model.CheckTarget{URL: "http://example.org/"}); err == nil {
		t.Fatal("ожидали ошибку для http://")
	}
	if _, err := prober.Check(context.Background(), model.CheckTarget{URL: "не-url"}); err == nil {
		t.Fatal("ожидали ошибку для некорректного URL")
	}
}

func TestCheckReportsConnectionFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	prober := network.New(2 * time.Second)
	result, err := prober.Check(context.Background(), model.CheckTarget{URL: "https://" + address})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if result.OK {
		t.Fatal("OK = true для закрытого порта")
	}
	if !strings.HasPrefix(result.Err, "tcp:") {
		t.Fatalf("Err = %q, ожидали префикс tcp:", result.Err)
	}
}
