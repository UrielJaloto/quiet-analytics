package procstop

import (
	"os"
	"os/exec"
	"testing"
)

func TestStop_RunningProcess_Stops(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestHelperWaitsForSignal$")
	command.Env = append(os.Environ(), "PROCSTOP_HELPER=1")
	Configure(command)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}

	err := Stop(command.Process)

	if err != nil {
		command.Process.Kill()
		t.Fatalf("Stop = %v", err)
	}
	command.Wait()
}

func TestStop_FinishedProcess_Fails(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^$")
	Configure(command)
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}

	if err := Stop(command.Process); err == nil {
		t.Error("Stop of a finished process = nil, want an error")
	}
}

func TestHelperWaitsForSignal(t *testing.T) {
	if os.Getenv("PROCSTOP_HELPER") != "1" {
		t.Skip("helper process only")
	}
	select {}
}
