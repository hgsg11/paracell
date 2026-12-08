package session

import (
	"context"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

func TestHeadlessAdapter_AC3_Workspaceを作らず消さず入る操作はWorkspaceがないことを伝える(t *testing.T) {
	adapter := NewHeadlessAdapter()
	resource := cell.NewWorkspaceResource("myapp-209", "209", "myapp", "209", ".", nil)

	createErr := adapter.CreateWorkspace(context.Background(), resource)
	cleanErr := adapter.CleanWorkspace(context.Background(), resource)
	cmd, commandErr := adapter.EnterCommand(context.Background(), resource)
	enterErr := adapter.EnterWorkspace(context.Background(), resource)
	rootErr := adapter.EnterRootWorkspace(context.Background(), "myapp")
	exitErr := adapter.ExitWorkspace(context.Background())

	if createErr != nil || cleanErr != nil {
		t.Fatalf("create = %v, clean = %v", createErr, cleanErr)
	}
	if cmd != nil {
		t.Fatalf("command = %#v", cmd)
	}
	for _, err := range []error{commandErr, enterErr} {
		if err == nil || !strings.Contains(err.Error(), "cell 209 has no workspace because its workspace driver is headless") {
			t.Fatalf("error = %v", err)
		}
	}
	if rootErr == nil || !strings.Contains(rootErr.Error(), "project myapp has no root workspace because the workspace driver is headless") {
		t.Fatalf("root error = %v", rootErr)
	}
	if exitErr == nil || !strings.Contains(exitErr.Error(), "there is no workspace to exit because the workspace driver is headless") {
		t.Fatalf("exit error = %v", exitErr)
	}
}
