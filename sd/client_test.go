package sd

import (
	"errors"
	"strings"
	"testing"

	configjson "github.com/fino-io/finokit/config/reader/json"

	"github.com/fino-io/gokit/sd/direct"
	"github.com/fino-io/gokit/sd/nacos"
)

type recordingRegistrar struct {
	url          string
	service      string
	deregistered bool
}

func TestNewNacosRequiresServerConfig(t *testing.T) {
	for _, cfg := range []*config{{Mode: nacosMode}, {Nacos: &nacos.Config{}}} {
		if _, err := newClient(cfg); err == nil {
			t.Fatal("expected missing nacos server error")
		}
	}
	if mode := inferMode(&config{Nacos: &nacos.Config{}}); mode != nacosMode {
		t.Fatalf("inferred mode = %q, want nacos", mode)
	}
}

func TestNewNacosUsesTopLevelURL(t *testing.T) {
	_, err := newClient(&config{Mode: nacosMode, Url: "invalid"})
	if err == nil || !strings.Contains(err.Error(), "sd/nacos: invalid server address") {
		t.Fatalf("expected top-level URL to reach nacos, got %v", err)
	}
}

func TestNacosConfigScan(t *testing.T) {
	values, err := configjson.NewValues([]byte(`{
		"nacos": {
			"serverConfigs": [{"ipAddr": "127.0.0.1", "port": 8848, "grpcPort": 9848}],
			"clientConfig": {"namespaceId": "tenant", "timeoutMs": 5000},
			"groupName": "app", "clusterName": "zone", "clusters": ["zone", "backup"]
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	var cfg config
	if err := values.Scan(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Nacos == nil || len(cfg.Nacos.ServerConfigs) != 1 {
		t.Fatalf("missing nacos config: %+v", cfg.Nacos)
	}
	server := cfg.Nacos.ServerConfigs[0]
	if server.IpAddr != "127.0.0.1" || server.Port != 8848 || server.GrpcPort != 9848 || cfg.Nacos.ClientConfig.NamespaceId != "tenant" || cfg.Nacos.ClientConfig.TimeoutMs != 5000 || cfg.Nacos.GroupName != "app" || cfg.Nacos.ClusterName != "zone" {
		t.Fatalf("unexpected nacos config: %+v", cfg.Nacos)
	}
	if len(cfg.Nacos.Clusters) != 2 || cfg.Nacos.Clusters[0] != "zone" || cfg.Nacos.Clusters[1] != "backup" {
		t.Fatalf("unexpected discovery clusters: %v", cfg.Nacos.Clusters)
	}
}

func (registrar *recordingRegistrar) Register(url, service string) error {
	registrar.url = url
	registrar.service = service
	return nil
}

func (registrar *recordingRegistrar) Deregister() error {
	registrar.deregistered = true
	return nil
}

func TestNewDirectDoesNotRequireTopLevelURL(t *testing.T) {
	client, err := newClient(&config{
		Mode: directMode,
		Direct: map[string]*direct.Config{
			"users": {Urls: []string{" http://127.0.0.1:8080 "}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if client == nil {
		t.Fatal("expected client")
	}
}

func TestNewEtcdRequiresURL(t *testing.T) {
	_, err := newClient(&config{Mode: etcdMode})
	if !errors.Is(err, errEtcdURLRequired) {
		t.Fatalf("expected %v, got %v", errEtcdURLRequired, err)
	}
}

func TestRegisterServiceUsesConfiguredTransport(t *testing.T) {
	t.Setenv("SERVICE_HOST", " service.example ")

	tests := []struct {
		name      string
		transport string
		wantPort  string
	}{
		{name: "http", transport: "http", wantPort: "32101"},
		{name: "grpc", wantPort: "32102"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registrar := &recordingRegistrar{}
			client := &Client{Registrar: registrar, transport: test.transport}

			err := client.RegisterService(
				"identity.v1.UserService",
				"127.0.0.1:32101",
				"127.0.0.1:32102",
			)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := registrar.url, "service.example:"+test.wantPort; got != want {
				t.Fatalf("registered URL = %q, want %q", got, want)
			}
			if got, want := registrar.service, "identity.v1.UserService"; got != want {
				t.Fatalf("registered service = %q, want %q", got, want)
			}
		})
	}
}

func TestRegisterServiceWithoutRegistrarIsNoop(t *testing.T) {
	var client *Client
	if err := client.RegisterService("service", "invalid", "invalid"); err != nil {
		t.Fatal(err)
	}
	if err := client.Deregister(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterServiceRejectsInvalidAddress(t *testing.T) {
	client := &Client{Registrar: &recordingRegistrar{}}
	if err := client.RegisterService("service", "invalid", "invalid"); err == nil {
		t.Fatal("expected invalid address error")
	}
}

func TestDeregisterDelegatesToRegistrar(t *testing.T) {
	registrar := &recordingRegistrar{}
	client := &Client{Registrar: registrar}

	if err := client.Deregister(); err != nil {
		t.Fatal(err)
	}
	if !registrar.deregistered {
		t.Fatal("expected registrar to be deregistered")
	}
}
