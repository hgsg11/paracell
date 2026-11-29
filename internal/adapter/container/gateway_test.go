package container

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func TestGatewayLabelsは単一PortをServiceRoleCellProjectのHostだけへRouteする(t *testing.T) {
	resources := gatewayTestCell()

	labels := gatewayLabels(resources, "paracell-myapp-123-web", "frontend", map[string][]dockerPortBinding{
		"3000/tcp": {{HostPort: "13000"}},
	})

	name := "paracell-myapp-123-web-p3000"
	want := map[string]string{
		"traefik.enable":                                              "true",
		"traefik.docker.network":                                      "paracell-myapp-123",
		"traefik.http.routers." + name + ".entrypoints":               "web",
		"traefik.http.routers." + name + ".rule":                      "Host(`frontend.123.myapp.localhost`)",
		"traefik.http.routers." + name + ".service":                   name,
		"traefik.http.services." + name + ".loadbalancer.server.port": "3000",
	}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("gateway labels = %#v, want %#v", labels, want)
	}
}

func TestGatewayLabelsは複数PortへPortPrefix付きHostを作る(t *testing.T) {
	resources := gatewayTestCell()

	labels := gatewayLabels(resources, "paracell-myapp-123-web", "frontend", map[string][]dockerPortBinding{
		"8080/tcp": nil,
		"3000/tcp": nil,
		"53/udp":   nil,
	})

	if got := labels["traefik.http.routers.paracell-myapp-123-web-p3000.rule"]; got != "Host(`p3000.frontend.123.myapp.localhost`)" {
		t.Fatalf("3000 route = %q", got)
	}
	if got := labels["traefik.http.routers.paracell-myapp-123-web-p8080.rule"]; got != "Host(`p8080.frontend.123.myapp.localhost`)" {
		t.Fatalf("8080 route = %q", got)
	}
	if _, exists := labels["traefik.http.services.paracell-myapp-123-web-p53.loadbalancer.server.port"]; exists {
		t.Fatal("UDP port must not produce an HTTP gateway route")
	}
}

func TestEnsureGatewayはLoopbackにGatewayを作りCellNetworkへ接続する(t *testing.T) {
	empty := ""
	runner := &fakeRunner{
		gatewayInspectOutput: &empty,
		gatewayInspectError:  errors.New("No such container: paracell-gateway"),
	}
	adapter := DockerCLIAdapter{Runner: runner}

	if err := adapter.ensureGateway(context.Background(), "paracell-myapp-123"); err != nil {
		t.Fatalf("ensureGateway returned error: %v", err)
	}

	want := []string{
		gatewayRunCommand("127.0.0.1:80:80"),
		"docker network connect paracell-myapp-123 paracell-gateway",
	}
	if !reflect.DeepEqual(runner.runCalls, want) {
		t.Fatalf("run calls = %#v, want %#v", runner.runCalls, want)
	}
}

func TestEnsureGatewayは実行中かつ接続済みのGatewayを再利用する(t *testing.T) {
	output := `{"Config":{"Labels":{"io.paracell.gateway":"true","io.paracell.gateway.config-version":"3"}},"State":{"Running":true},"NetworkSettings":{"Networks":{"paracell-myapp-123":{}}}}`
	runner := &fakeRunner{gatewayInspectOutput: &output}
	adapter := DockerCLIAdapter{Runner: runner}

	if err := adapter.ensureGateway(context.Background(), "paracell-myapp-123"); err != nil {
		t.Fatalf("ensureGateway returned error: %v", err)
	}
	if len(runner.runCalls) != 0 {
		t.Fatalf("run calls = %#v, want none", runner.runCalls)
	}
}

func TestEnsureGatewayは既存Gatewayを別CellNetworkへ接続する(t *testing.T) {
	output := `{"Config":{"Labels":{"io.paracell.gateway":"true","io.paracell.gateway.config-version":"3"}},"State":{"Running":true},"NetworkSettings":{"Networks":{"paracell-myapp-122":{}}}}`
	runner := &fakeRunner{gatewayInspectOutput: &output}
	adapter := DockerCLIAdapter{Runner: runner}

	if err := adapter.ensureGateway(context.Background(), "paracell-myapp-123"); err != nil {
		t.Fatalf("ensureGateway returned error: %v", err)
	}
	want := []string{"docker network connect paracell-myapp-123 paracell-gateway"}
	if !reflect.DeepEqual(runner.runCalls, want) {
		t.Fatalf("run calls = %#v, want %#v", runner.runCalls, want)
	}
}

func TestEnsureGatewayは旧ManagedGatewayをDashboard設定付きで再作成しNetworkを復元する(t *testing.T) {
	output := `{"Config":{"Labels":{"io.paracell.gateway":"true"}},"HostConfig":{"PortBindings":{"80/tcp":[{"HostIp":"127.0.0.1","HostPort":"49152"}]}},"State":{"Running":true},"NetworkSettings":{"Networks":{"bridge":{},"paracell-zeta-456":{},"paracell-alpha-123":{}},"Ports":{"80/tcp":[{"HostIp":"127.0.0.1","HostPort":"49152"}]}}}`
	runner := &fakeRunner{gatewayInspectOutput: &output}
	adapter := DockerCLIAdapter{Runner: runner}

	if err := adapter.ensureGateway(context.Background(), "paracell-new-789"); err != nil {
		t.Fatalf("ensureGateway returned error: %v", err)
	}
	want := []string{
		"docker rename paracell-gateway paracell-gateway-replaced",
		"docker stop paracell-gateway-replaced",
		gatewayRunCommand("127.0.0.1:49152:80"),
		"docker network connect paracell-alpha-123 paracell-gateway",
		"docker network connect paracell-zeta-456 paracell-gateway",
		"docker rm paracell-gateway-replaced",
		"docker network connect paracell-new-789 paracell-gateway",
	}
	if !reflect.DeepEqual(runner.runCalls, want) {
		t.Fatalf("run calls = %#v, want %#v", runner.runCalls, want)
	}
}

func TestEnsureGatewayは旧Gateway再作成失敗時に元のGatewayを復元する(t *testing.T) {
	output := `{"Config":{"Labels":{"io.paracell.gateway":"true"}},"State":{"Running":true},"NetworkSettings":{"Networks":{"paracell-alpha-123":{}},"Ports":{"80/tcp":[{"HostIp":"127.0.0.1","HostPort":"80"}]}}}`
	gatewayRun := gatewayRunCommand("127.0.0.1:80:80")
	runner := &fakeRunner{
		gatewayInspectOutput: &output,
		runErrors: map[string]error{
			gatewayRun: errors.New("replacement failed"),
		},
	}
	adapter := DockerCLIAdapter{Runner: runner}

	err := adapter.ensureGateway(context.Background(), "paracell-alpha-123")
	if err == nil || !strings.Contains(err.Error(), "replacement failed") {
		t.Fatalf("error = %v, want replacement failure", err)
	}
	want := []string{
		"docker rename paracell-gateway paracell-gateway-replaced",
		"docker stop paracell-gateway-replaced",
		gatewayRun,
		"docker rm -f paracell-gateway",
		"docker rename paracell-gateway-replaced paracell-gateway",
		"docker start paracell-gateway",
	}
	if !reflect.DeepEqual(runner.runCalls, want) {
		t.Fatalf("run calls = %#v, want %#v", runner.runCalls, want)
	}
}

func TestGatewayRunArgsはInternalAPIだけをWebEntryPointへ公開する(t *testing.T) {
	command := gatewayRunCommand("127.0.0.1:80:80")
	for _, want := range []string{
		"--api.dashboard=true",
		"--accesslog=true",
		"--metrics.prometheus=true",
		"--metrics.prometheus.manualrouting=true",
		"--tracing=true",
		"--label traefik.enable=true",
		"--label traefik.http.routers.paracell-gateway-dashboard.entrypoints=web",
		"--label traefik.http.routers.paracell-gateway-dashboard.rule=Host(`gateway.paracell.localhost`) && (PathPrefix(`/dashboard/`) || PathPrefix(`/api`))",
		"--label traefik.http.routers.paracell-gateway-dashboard.service=api@internal",
		"--label traefik.http.routers.paracell-gateway-metrics.entrypoints=web",
		"--label traefik.http.routers.paracell-gateway-metrics.rule=Host(`gateway.paracell.localhost`) && Path(`/metrics`)",
		"--label traefik.http.routers.paracell-gateway-metrics.service=prometheus@internal",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("gateway command = %q, want fragment %q", command, want)
		}
	}
	for _, unwanted := range []string{"api.insecure", "8080:8080", "--entrypoints.traefik"} {
		if strings.Contains(command, unwanted) {
			t.Fatalf("gateway command = %q, must not contain %q", command, unwanted)
		}
	}
}

func TestEnsureGatewayは同名の非管理Containerを変更しない(t *testing.T) {
	output := `{"Config":{"Image":"nginx:alpine"},"State":{"Running":false},"NetworkSettings":{"Networks":{}}}`
	runner := &fakeRunner{gatewayInspectOutput: &output}
	adapter := DockerCLIAdapter{Runner: runner}

	err := adapter.ensureGateway(context.Background(), "paracell-myapp-123")
	if err == nil || !strings.Contains(err.Error(), "not managed by Paracell") {
		t.Fatalf("error = %v, want ownership error", err)
	}
	if len(runner.runCalls) != 0 {
		t.Fatalf("run calls = %#v, want none", runner.runCalls)
	}
}

func TestCreateContainersはCellContainerへGatewayRouteを登録する(t *testing.T) {
	empty := ""
	runner := &fakeRunner{
		gatewayInspectOutput: &empty,
		gatewayInspectError:  errors.New("No such container: paracell-gateway"),
		outputs: []string{
			`{"Config":{"Image":"myapp-web:latest","Env":["APP_ENV=source","KEEP_VALUE=keep"]},"HostConfig":{"PortBindings":{"3000/tcp":[{"HostPort":"13000"}]}},"Mounts":[],"NetworkSettings":{"Networks":{"myapp_default":{"Aliases":["web"]}}}}`,
		},
	}
	adapter := DockerCLIAdapter{Runner: runner, Root: "/project"}
	resources := gatewayTestCell()
	templates := []template.ContainerTemplate{{
		Name: "web",
		Mode: template.Target,
		Environments: []template.Environment{
			{Name: "APP_ENV", Value: "cell"},
			{Name: "EMPTY_VALUE", Value: ""},
		},
	}}

	if _, err := adapter.CreateContainers(context.Background(), withContainerTemplates(resources, templates)); err != nil {
		t.Fatalf("CreateContainers returned error: %v", err)
	}
	if len(runner.runCalls) != 4 {
		t.Fatalf("run calls = %#v, want network, gateway, connect, and application container", runner.runCalls)
	}
	applicationRun := runner.runCalls[3]
	for _, want := range []string{
		"--label traefik.docker.network=paracell-myapp-123",
		"--label traefik.enable=true",
		"--label traefik.http.routers.paracell-myapp-123-web-p3000.rule=Host(`web.123.myapp.localhost`)",
		"--label traefik.http.services.paracell-myapp-123-web-p3000.loadbalancer.server.port=3000",
		"-e APP_ENV=cell",
		"-e KEEP_VALUE=keep",
		"-e EMPTY_VALUE=",
	} {
		if !strings.Contains(applicationRun, want) {
			t.Fatalf("application run = %q, want fragment %q", applicationRun, want)
		}
	}
}

func TestCreateContainersはAliasやPortがなくてもGatewayをCellNetworkへ接続する(t *testing.T) {
	empty := ""
	runner := &fakeRunner{
		gatewayInspectOutput: &empty,
		gatewayInspectError:  errors.New("No such container: paracell-gateway"),
		outputs: []string{
			`{"Config":{"Image":"myapp-worker:latest"},"Mounts":[],"NetworkSettings":{"Networks":{"myapp_default":{}}}}`,
		},
	}
	adapter := DockerCLIAdapter{Runner: runner}
	resources := gatewayTestCell()
	templates := []template.ContainerTemplate{{Name: "web", Mode: template.Target}}

	if _, err := adapter.CreateContainers(context.Background(), withContainerTemplates(resources, templates)); err != nil {
		t.Fatalf("CreateContainers returned error: %v", err)
	}
	if got := runner.runCalls[2]; got != "docker network connect paracell-myapp-123 paracell-gateway" {
		t.Fatalf("gateway connect = %q", got)
	}
	if strings.Contains(runner.runCalls[3], "traefik.") {
		t.Fatalf("container without alias/port has gateway labels: %q", runner.runCalls[3])
	}
}

func TestCreateContainersはGatewayのPort競合時に空きPortへFallbackする(t *testing.T) {
	empty := ""
	gatewayRun := gatewayRunCommand("127.0.0.1:80:80")
	runner := &fakeRunner{
		gatewayInspectOutput: &empty,
		gatewayInspectError:  errors.New("No such container: paracell-gateway"),
		runErrors: map[string]error{
			gatewayRun: errors.New("Bind for 127.0.0.1:80 failed: port is already allocated"),
		},
	}
	adapter := DockerCLIAdapter{Runner: runner}
	resources := cell.NewContainerResources("123", "myapp", "paracell-myapp-123", "", nil)

	_, err := adapter.CreateContainers(context.Background(), resources)
	if err != nil {
		t.Fatalf("CreateContainers returned error: %v", err)
	}
	want := []string{
		"docker network create paracell-myapp-123",
		gatewayRun,
		"docker rm -f paracell-gateway",
		gatewayRunCommand("127.0.0.1::80"),
		"docker network connect paracell-myapp-123 paracell-gateway",
	}
	if !reflect.DeepEqual(runner.runCalls, want) {
		t.Fatalf("run calls = %#v, want %#v", runner.runCalls, want)
	}
}

func TestCreateContainersは途中失敗時に作成済みContainerとNetworkをRollbackする(t *testing.T) {
	runner := &fakeRunner{
		outputs: []string{
			`{"Config":{"Image":"myapp-db:latest"},"Mounts":[],"NetworkSettings":{"Networks":{"myapp_default":{}}}}`,
			`{"Config":{"Image":"myapp-web:latest"},"Mounts":[],"NetworkSettings":{"Networks":{"myapp_default":{}}}}`,
		},
		runErrors: map[string]error{
			"docker run -d --name paracell-myapp-123-web --network paracell-myapp-123 --network-alias web --label com.docker.compose.project=paracell-myapp-123 --label com.docker.compose.service=web myapp-web:latest": errors.New("container start failed"),
		},
	}
	adapter := DockerCLIAdapter{Runner: runner}
	containerResources := gatewayTestCell()
	containerResources.Items = append(containerResources.Items, cell.NewContainerResource("paracell-myapp-123-db", nil, "db", template.Target, nil, nil))
	templates := []template.ContainerTemplate{
		{Name: "db", Mode: template.Target},
		{Name: "web", Mode: template.Target},
	}

	_, err := adapter.CreateContainers(context.Background(), withContainerTemplates(containerResources, templates))
	if err == nil || !strings.Contains(err.Error(), "container start failed") {
		t.Fatalf("error = %v", err)
	}
	wantTail := []string{
		"docker rm -f paracell-myapp-123-db",
		"docker network disconnect -f paracell-myapp-123 paracell-gateway",
		"docker network rm paracell-myapp-123",
	}
	if !reflect.DeepEqual(runner.runCalls[len(runner.runCalls)-3:], wantTail) {
		t.Fatalf("rollback calls = %#v, want tail %#v", runner.runCalls, wantTail)
	}
}

func gatewayTestCell() cell.ContainerResources {
	return cell.NewContainerResources("123", "myapp", "paracell-myapp-123", "", []cell.ContainerResource{
		func() cell.ContainerResource {
			r := cell.NewContainerResource("paracell-myapp-123-web", nil, "web", template.Target, nil, nil)
			r.SourcePath = ".paracell/cells/123/source"
			return r
		}(),
	})
}

func withContainerTemplates(resources cell.ContainerResources, templates []template.ContainerTemplate) cell.ContainerResources {
	byName := make(map[string]template.ContainerTemplate, len(templates))
	for _, containerTemplate := range templates {
		byName[containerTemplate.Name] = containerTemplate
	}
	for index := range resources.Items {
		containerTemplate, ok := byName[resources.Items[index].SourceContainer]
		if !ok {
			continue
		}
		resources.Items[index].Mode = containerTemplate.Mode
		resources.Items[index].Environments = containerTemplate.Environments
		resources.Items[index].Mounts = containerTemplate.Mounts
	}
	return resources
}

func gatewayRunCommand(publish string) string {
	return "docker " + strings.Join(gatewayRunArgs(publish), " ")
}
