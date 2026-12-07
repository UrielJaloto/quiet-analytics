package httpserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	return address
}

func waitListening(t *testing.T, address string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if connection, err := net.Dial("tcp", address); err == nil {
			connection.Close()
			return
		}
	}
	t.Fatalf("%s is not listening", address)
}

func sleepingHandler(delay time.Duration, started chan<- struct{}) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		time.Sleep(delay)
		writer.WriteHeader(http.StatusOK)
	})
}

func runTask(server *http.Server, shutdown time.Duration) (context.CancelFunc, chan error) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- NewTask(server, shutdown)(ctx) }()
	return cancel, done
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestNewServer_Timeouts(t *testing.T) {
	server := NewServer(":0", http.NotFoundHandler(), discardLogger())

	if server.ReadHeaderTimeout != 5*time.Second || server.ReadTimeout != 10*time.Second || server.WriteTimeout != 30*time.Second {
		t.Errorf("timeouts = %v %v %v, want 5s 10s 30s", server.ReadHeaderTimeout, server.ReadTimeout, server.WriteTimeout)
	}
	if server.IdleTimeout != 120*time.Second || server.MaxHeaderBytes != 16<<10 || server.ErrorLog == nil {
		t.Errorf("idle %v, max header %d, error log %v", server.IdleTimeout, server.MaxHeaderBytes, server.ErrorLog)
	}
}

func TestTask_ServesAndDrains(t *testing.T) {
	address := freeAddress(t)
	started := make(chan struct{}, 1)
	cancel, done := runTask(NewServer(address, sleepingHandler(200*time.Millisecond, started), discardLogger()), 5*time.Second)
	waitListening(t, address)
	responses := make(chan int, 1)
	go func() {
		response, err := http.Get("http://" + address)
		if err != nil {
			responses <- 0
			return
		}
		response.Body.Close()
		responses <- response.StatusCode
	}()

	<-started
	cancel()

	if status := <-responses; status != http.StatusOK {
		t.Errorf("in-flight request status = %d, want 200", status)
	}
	if err := <-done; err != nil {
		t.Errorf("Task = %v, want nil", err)
	}
}

func TestTask_ListenError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	err = NewTask(NewServer(listener.Addr().String(), http.NotFoundHandler(), discardLogger()), time.Second)(context.Background())

	if err == nil || !strings.HasPrefix(err.Error(), "serve ") {
		t.Errorf("Task = %v, want a serve error", err)
	}
}

func TestTask_ShutdownTimeout(t *testing.T) {
	address := freeAddress(t)
	started := make(chan struct{}, 1)
	cancel, done := runTask(NewServer(address, sleepingHandler(5*time.Second, started), discardLogger()), 100*time.Millisecond)
	waitListening(t, address)
	go http.Get("http://" + address)

	<-started
	cancel()

	if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Task = %v, want a wrapped context.DeadlineExceeded", err)
	}
}
