package executor
package executor

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestExecute(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		wantOutput string
		wantErr    bool
		wantExit   int
	}{
		{
			name:       "echo command",
			command:    "echo hello",
			wantOutput: "hello\n",
			wantErr:    false,
			wantExit:   0,
		},
		{
			name:       "echo with variable",
			command:    "echo $((1+1))",
			wantOutput: "2\n",
			wantErr:    false,
			wantExit:   0,
		},
		{
			name:     "empty command",
			command:  "",
			wantErr:  true,
			wantExit: 0,
		},
		{
			name:     "whitespace only command",
			command:  "   ",
			wantErr:  true,
			wantExit: 0,
		},
		{
			name:       "command with non-zero exit",
			command:    "exit 1",
			wantOutput: "",
			wantErr:    false,
			wantExit:   1,
		},
		{
			name:       "pwd command",
			command:    "pwd",
			wantErr:    false,
			wantExit:   0,
		},
	}

	exec := New(DefaultConfig())

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			result, err := exec.Execute(ctx, tt.command)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Execute() error = nil, wantErr = true")
				}
				return
			}

			if err != nil {
				t.Errorf("Execute() error = %v, wantErr = false", err)
				return
			}

			if tt.wantOutput != "" && result.Output != tt.wantOutput {
				t.Errorf("Execute() output = %q, want %q", result.Output, tt.wantOutput)
			}

			if result.ExitCode != tt.wantExit {
				t.Errorf("Execute() exitCode = %d, want %d", result.ExitCode, tt.wantExit)
			}
		})
	}
}

func TestExecuteWithTimeout(t *testing.T) {
	exec := New(DefaultConfig())

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := exec.Execute(ctx, "sleep 10")

	if err != ErrCommandTimeout {
		t.Errorf("Execute() error = %v, want %v", err, ErrCommandTimeout)
	}
}

func TestExecuteWithCancel(t *testing.T) {
	exec := New(DefaultConfig())

	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	_, err := exec.Execute(ctx, "sleep 10")

	if err != ErrCommandKilled {
		t.Errorf("Execute() error = %v, want %v", err, ErrCommandKilled)
	}
}

func TestExecuteStream(t *testing.T) {
	exec := New(DefaultConfig())
	ctx := context.Background()

	ch, err := exec.ExecuteStream(ctx, "echo line1; echo line2; echo line3")
	if err != nil {
		t.Fatalf("ExecuteStream() error = %v", err)
	}

	var outputs []string
	var completed bool
	var exitCode int

	for output := range ch {
		if output.IsComplete {
			completed = true
			exitCode = output.ExitCode
		} else {
			outputs = append(outputs, strings.TrimSpace(string(output.Data)))
		}
	}

	if !completed {
		t.Error("ExecuteStream() did not receive completion signal")
	}

	if exitCode != 0 {
		t.Errorf("ExecuteStream() exitCode = %d, want 0", exitCode)
	}

	expectedOutputs := []string{"line1", "line2", "line3"}
	if len(outputs) != len(expectedOutputs) {
		t.Errorf("ExecuteStream() got %d outputs, want %d", len(outputs), len(expectedOutputs))
	}
}

func TestSetWorkingDir(t *testing.T) {
	exec := New(DefaultConfig())
	exec.SetWorkingDir("/tmp")

	ctx := context.Background()
	result, err := exec.Execute(ctx, "pwd")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if strings.TrimSpace(result.Output) != "/tmp" {
		t.Errorf("Execute() pwd = %q, want /tmp", strings.TrimSpace(result.Output))
	}
}

func TestIsDangerousCommand(t *testing.T) {
	tests := []struct {
		command   string
		dangerous bool
	}{
		{"echo hello", false},
		{"ls -la", false},
		{"rm -rf /", true},
		{"rm -rf /*", true},
		{"mkfs.ext4 /dev/sda", true},
		{"cat /etc/passwd", false},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if got := IsDangerousCommand(tt.command); got != tt.dangerous {
				t.Errorf("IsDangerousCommand(%q) = %v, want %v", tt.command, got, tt.dangerous)
			}
		})
	}
}

func TestValidateCommand(t *testing.T) {
	tests := []struct {
		command string
		wantErr error
	}{
		{"echo hello", nil},
		{"", ErrEmptyCommand},
		{"   ", ErrEmptyCommand},
		{"\t\n", ErrEmptyCommand},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			err := validateCommand(tt.command)
			if err != tt.wantErr {
				t.Errorf("validateCommand(%q) = %v, want %v", tt.command, err, tt.wantErr)
			}
		})
	}
}
