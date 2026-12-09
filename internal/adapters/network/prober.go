// Package network проверяет доступность цели настоящим TLS-handshake.
//
// Быстрый ответ сам по себе ничего не доказывает: DPI умеет мгновенно
// присылать поддельный RST. Признак успеха — завершённый handshake с валидным
// сертификатом и HTTP-ответ.
package network

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/Talos-hub/GoHomeDPI/internal/core/model"
)

// Prober выполняет проверку по HTTPS.
type Prober struct {
	// Timeout — общий бюджет одной проверки.
	Timeout time.Duration
	// TLSConfig позволяет подменить настройки TLS (например, в тестах).
	TLSConfig *tls.Config
}

// New создаёт проверяльщик с заданным таймаутом.
func New(timeout time.Duration) *Prober {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &Prober{Timeout: timeout}
}

// Check выполняет DNS-запрос, TCP-соединение, TLS-handshake и HTTP-запрос.
//
// Ошибка возвращается только если проверку невозможно выполнить вообще
// (некорректный URL, не https). Сетевые сбои попадают в CheckResult.Err.
func (p *Prober) Check(ctx context.Context, target model.CheckTarget) (model.CheckResult, error) {
	parsed, err := url.Parse(target.URL)
	if err != nil {
		return model.CheckResult{}, fmt.Errorf("разбор URL %q: %w", target.URL, err)
	}
	if parsed.Scheme != "https" {
		return model.CheckResult{}, fmt.Errorf("поддерживается только https, получено %q", parsed.Scheme)
	}
	host := parsed.Hostname()
	if host == "" {
		return model.CheckResult{}, fmt.Errorf("в URL %q нет хоста", target.URL)
	}
	port := parsed.Port()
	if port == "" {
		port = "443"
	}

	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	result := model.CheckResult{Target: target.URL}
	start := time.Now()

	addresses, lookupErr := net.DefaultResolver.LookupHost(ctx, host)
	result.Resolved = addresses
	if lookupErr != nil || len(addresses) == 0 {
		result.Err = "dns: " + errorText(lookupErr)
		result.TotalMS = elapsedMS(start)
		return result, nil
	}

	dialStart := time.Now()
	var dialer net.Dialer
	connection, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		result.ConnectMS = elapsedMS(dialStart)
		result.TotalMS = elapsedMS(start)
		result.Err = "tcp: " + err.Error()
		return result, nil
	}
	defer func() { _ = connection.Close() }()
	result.ConnectMS = elapsedMS(dialStart)

	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}

	tlsStart := time.Now()
	tlsConnection := tls.Client(connection, p.tlsConfigFor(host))
	if err := tlsConnection.HandshakeContext(ctx); err != nil {
		result.TLSMS = elapsedMS(tlsStart)
		result.TotalMS = elapsedMS(start)
		result.Err = "tls: " + err.Error()
		return result, nil
	}
	result.TLSMS = elapsedMS(tlsStart)

	request := fmt.Sprintf(
		"HEAD %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: GoHomeDPI/0.1\r\nAccept: */*\r\nConnection: close\r\n\r\n",
		requestPath(parsed), host)

	ttfbStart := time.Now()
	if _, err := io.WriteString(tlsConnection, request); err != nil {
		result.TotalMS = elapsedMS(start)
		result.Err = "http: " + err.Error()
		return result, nil
	}

	response, err := http.ReadResponse(bufio.NewReader(tlsConnection), &http.Request{Method: http.MethodHead})
	if err != nil {
		result.TotalMS = elapsedMS(start)
		result.Err = "http: " + err.Error()
		return result, nil
	}
	result.TTFBMS = elapsedMS(ttfbStart)
	result.StatusCode = response.StatusCode
	_ = response.Body.Close()

	result.TotalMS = elapsedMS(start)
	result.OK = response.StatusCode < 500
	return result, nil
}

func (p *Prober) tlsConfigFor(host string) *tls.Config {
	var base *tls.Config
	if p.TLSConfig != nil {
		base = p.TLSConfig.Clone()
	} else {
		base = &tls.Config{}
	}
	if base.ServerName == "" {
		base.ServerName = host
	}
	if base.MinVersion == 0 {
		base.MinVersion = tls.VersionTLS12
	}
	return base
}

func requestPath(parsed *url.URL) string {
	if parsed.RequestURI() == "" {
		return "/"
	}
	return parsed.RequestURI()
}

func elapsedMS(start time.Time) int64 {
	return time.Since(start).Milliseconds()
}

func errorText(err error) string {
	if err == nil {
		return errors.New("неизвестная ошибка").Error()
	}
	return err.Error()
}
