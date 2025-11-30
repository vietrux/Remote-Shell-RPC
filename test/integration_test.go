package test
package integration

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "remote-shell-rpc/proto"

	"remote-shell-rpc/internal/server"
	"remote-shell-rpc/pkg/logger"
)

func startTestServer(t *testing.T, port int) *server.Server {
	cfg := server.DefaultConfig()
	cfg.Port = port
	cfg.Host = "127.0.0.1"

	log := logger.New(logger.Config{
		Level:  logger.LevelError,
		Format: "text",
	})

	srv := server.New(cfg, log)

	go func() {
		if err := srv.Start(); err != nil {
			t.Logf("Server stopped: %v", err)
		}
	}()

	// Wait for server to start
	time.Sleep(100 * time.Millisecond)

	return srv
}

func createTestClient(t *testing.T, port int) (pb.ShellServiceClient, *grpc.ClientConn) {
	address := fmt.Sprintf("127.0.0.1:%d", port)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	return pb.NewShellServiceClient(conn), conn
}

func TestIntegration_CreateSession(t *testing.T) {
	port := 50100
	srv := startTestServer(t, port)
	defer srv.Stop()

	client, conn := createTestClient(t, port)
	defer conn.Close()

	ctx := context.Background()

	// Create session
	resp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{
		ClientId: "test-client-1",
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	if resp.SessionId == "" {
		t.Error("Session ID is empty")
	}

	if resp.WorkingDirectory == "" {
		t.Error("Working directory is empty")
	}

	t.Logf("Session created: %s, WorkingDir: %s", resp.SessionId, resp.WorkingDirectory)
}

func TestIntegration_ExecuteCommand(t *testing.T) {
	port := 50101
	srv := startTestServer(t, port)
	defer srv.Stop()

	client, conn := createTestClient(t, port)
	defer conn.Close()

	ctx := context.Background()

	// Create session
	sessionResp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{
		ClientId: "test-client-2",
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// Execute command
	cmdResp, err := client.ExecuteCommand(ctx, &pb.CommandRequest{
		SessionId: sessionResp.SessionId,
		Command:   "echo hello world",
	})
	if err != nil {
		t.Fatalf("ExecuteCommand failed: %v", err)
	}

	expected := "hello world\n"
	if cmdResp.Output != expected {
		t.Errorf("Output = %q, want %q", cmdResp.Output, expected)
	}

	if cmdResp.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", cmdResp.ExitCode)
	}
}

func TestIntegration_ExecuteCommandStream(t *testing.T) {
	port := 50102
	srv := startTestServer(t, port)
	defer srv.Stop()

	client, conn := createTestClient(t, port)
	defer conn.Close()

	ctx := context.Background()

	// Create session
	sessionResp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{
		ClientId: "test-client-3",
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// Execute command with stream
	stream, err := client.ExecuteCommandStream(ctx, &pb.CommandRequest{
		SessionId: sessionResp.SessionId,
		Command:   "echo line1; echo line2; echo line3",
	})
	if err != nil {
		t.Fatalf("ExecuteCommandStream failed: %v", err)
	}

	var outputs []string
	var completed bool

	for {
		output, err := stream.Recv()
		if err != nil {
			break
		}

		if output.IsComplete {
			completed = true
			break
		}

		outputs = append(outputs, strings.TrimSpace(string(output.Data)))
	}

	if !completed {
		t.Error("Did not receive completion signal")
	}

	if len(outputs) != 3 {
		t.Errorf("Got %d outputs, want 3", len(outputs))
	}
}

func TestIntegration_CloseSession(t *testing.T) {
	port := 50103
	srv := startTestServer(t, port)
	defer srv.Stop()

	client, conn := createTestClient(t, port)
	defer conn.Close()

	ctx := context.Background()

	// Create session
	sessionResp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{
		ClientId: "test-client-4",
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// Close session
	closeResp, err := client.CloseSession(ctx, &pb.CloseSessionRequest{
		SessionId: sessionResp.SessionId,
	})
	if err != nil {
		t.Fatalf("CloseSession failed: %v", err)
	}

	if !closeResp.Success {
		t.Error("CloseSession returned success=false")
	}

	// Try to execute command on closed session
	_, err = client.ExecuteCommand(ctx, &pb.CommandRequest{
		SessionId: sessionResp.SessionId,
		Command:   "echo test",
	})
	if err == nil {
		t.Error("Expected error when executing on closed session")
	}
}

func TestIntegration_MultipleClients(t *testing.T) {
	port := 50104
	srv := startTestServer(t, port)
	defer srv.Stop()

	numClients := 5
	clients := make([]pb.ShellServiceClient, numClients)
	conns := make([]*grpc.ClientConn, numClients)
	sessions := make([]string, numClients)

	// Create multiple clients
	for i := 0; i < numClients; i++ {
		clients[i], conns[i] = createTestClient(t, port)
		defer conns[i].Close()
	}

	ctx := context.Background()

	// Create sessions for all clients
	for i := 0; i < numClients; i++ {
		resp, err := clients[i].CreateSession(ctx, &pb.CreateSessionRequest{
			ClientId: fmt.Sprintf("multi-client-%d", i),
		})
		if err != nil {
			t.Fatalf("CreateSession for client %d failed: %v", i, err)
		}
		sessions[i] = resp.SessionId
	}

	// Execute commands from all clients
	for i := 0; i < numClients; i++ {
		expected := fmt.Sprintf("client %d", i)
		resp, err := clients[i].ExecuteCommand(ctx, &pb.CommandRequest{
			SessionId: sessions[i],
			Command:   fmt.Sprintf("echo client %d", i),
		})
		if err != nil {
			t.Fatalf("ExecuteCommand for client %d failed: %v", i, err)
		}
		if strings.TrimSpace(resp.Output) != expected {
			t.Errorf("Client %d: output = %q, want %q", i, resp.Output, expected)
		}
	}

	// Check session count
	if srv.GetSessionCount() != numClients {
		t.Errorf("Session count = %d, want %d", srv.GetSessionCount(), numClients)
	}
}

func TestIntegration_ChangeDirectory(t *testing.T) {
	port := 50105
	srv := startTestServer(t, port)
	defer srv.Stop()

	client, conn := createTestClient(t, port)
	defer conn.Close()

	ctx := context.Background()

	// Create session
	sessionResp, err := client.CreateSession(ctx, &pb.CreateSessionRequest{
		ClientId: "test-client-cd",
	})
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// Change to /tmp
	_, err = client.ExecuteCommand(ctx, &pb.CommandRequest{
		SessionId: sessionResp.SessionId,
		Command:   "cd /tmp",
	})
	if err != nil {
		t.Fatalf("cd /tmp failed: %v", err)
	}

	// Verify working directory
	pwdResp, err := client.ExecuteCommand(ctx, &pb.CommandRequest{
		SessionId: sessionResp.SessionId,
		Command:   "pwd",
	})
	if err != nil {
		t.Fatalf("pwd failed: %v", err)
	}

	if strings.TrimSpace(pwdResp.Output) != "/tmp" {
		t.Errorf("pwd = %q, want /tmp", strings.TrimSpace(pwdResp.Output))
	}
}
