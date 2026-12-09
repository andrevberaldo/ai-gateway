package store

import (
	"context"
	"testing"
)

func TestMCPExport(t *testing.T) {
	s := openTestDB(t)
	ctx := context.Background()
	handle := "m" + NewID()[:8]
	u, err := s.CreateUser(ctx, handle+"@example.com", handle, "x", "user")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := s.CreateService(ctx, NewService{Namespace: handle, Alias: "agent", Type: TypeA2A, Name: "agent",
		BaseURL: "https://" + handle + ".example", OwnerUserID: u.ID, Status: StatusActive, MCPExport: true})
	if err != nil {
		t.Fatal(err)
	}
	if !svc.MCPExport || !svc.ExportsMCP() {
		t.Fatalf("new service mcp_export = %v", svc.MCPExport)
	}
	// Registering again without the option keeps it.
	if err := s.UpdateServiceRegistration(ctx, svc.ID, "agent", "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if svc, _ = s.GetService(ctx, svc.ID); !svc.MCPExport {
		t.Error("registering again dropped mcp_export")
	}
	off := false
	if svc, err = s.PatchService(ctx, svc, ServicePatch{MCPExport: &off}); err != nil || svc.MCPExport {
		t.Fatalf("patch = %v, %v", svc.MCPExport, err)
	}
	if err := s.UpdateServiceRegistration(ctx, svc.ID, "agent", "", "", "", ptr(true)); err != nil {
		t.Fatal(err)
	}
	if svc, _ = s.GetService(ctx, svc.ID); !svc.MCPExport {
		t.Error("registering again with mcp_export=true did not turn it on")
	}
	reach, err := s.ListServices(ctx, ServiceFilter{Namespace: handle})
	if err != nil || len(reach) != 1 || !reach[0].MCPExport {
		t.Errorf("list = %+v, %v", reach, err)
	}
}

func ptr[T any](v T) *T { return &v }
