package nacos

import (
	"errors"
	"reflect"
	"testing"

	kitsd "github.com/go-kit/kit/sd"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/model"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type fakeNamingClient struct {
	naming_client.INamingClient
	registered   []vo.RegisterInstanceParam
	deregistered []vo.DeregisterInstanceParam
	param        *vo.SubscribeParam
	instances    []model.Instance
	onSelect     func()
	registerErr  error
	queryErr     error
	subscribeErr error
	reject       bool
	unsubscribed int
}

func (f *fakeNamingClient) RegisterInstance(p vo.RegisterInstanceParam) (bool, error) {
	f.registered = append(f.registered, p)
	return !f.reject, f.registerErr
}

func (f *fakeNamingClient) DeregisterInstance(p vo.DeregisterInstanceParam) (bool, error) {
	f.deregistered = append(f.deregistered, p)
	return !f.reject, nil
}

func (f *fakeNamingClient) Subscribe(p *vo.SubscribeParam) error {
	f.param = p
	return f.subscribeErr
}

func (f *fakeNamingClient) Unsubscribe(p *vo.SubscribeParam) error {
	if p != f.param {
		panic("unsubscribe must use the original callback")
	}

	f.unsubscribed++
	return nil
}

func (f *fakeNamingClient) GetService(p vo.GetServiceParam) (model.Service, error) {
	if p.ServiceName != f.param.ServiceName || p.GroupName != f.param.GroupName || !reflect.DeepEqual(p.Clusters, f.param.Clusters) {
		panic("query must match subscription")
	}

	if f.onSelect != nil {
		f.onSelect()
	}

	return model.Service{Hosts: f.instances}, f.queryErr
}

func TestRegisterAndDeregister(t *testing.T) {
	backend := &fakeNamingClient{}
	c := &Client{registry: backend, cfg: Config{GroupName: "app", ClusterName: "zone", Metadata: map[string]string{"version": "v1"}}}
	for _, address := range []string{"nacos://127.0.0.1:8080", "[::1]:8081"} {
		if err := c.Register(address, "users"); err != nil {
			t.Fatal(err)
		}
	}

	first := backend.registered[0]
	if first.Ip != "127.0.0.1" || first.Port != 8080 || first.ServiceName != "users" || first.GroupName != "app" || first.ClusterName != "zone" || first.Metadata["version"] != "v1" || !first.Ephemeral || !first.Enable || !first.Healthy || first.Weight != 10 {
		t.Fatalf("unexpected registration: %+v", first)
	}

	if len(backend.deregistered) != 1 || backend.deregistered[0].Ip != first.Ip {
		t.Fatalf("previous registration not removed: %+v", backend.deregistered)
	}

	if err := c.Deregister(); err != nil {
		t.Fatal(err)
	}

	if err := c.Deregister(); err != nil {
		t.Fatal(err)
	}

	if len(backend.deregistered) != 2 || backend.deregistered[1].Ip != "::1" || !backend.deregistered[1].Ephemeral || backend.deregistered[1].Cluster != "zone" {
		t.Fatalf("unexpected deregistration: %+v", backend.deregistered)
	}
}

func TestRegisterFailure(t *testing.T) {
	backend := &fakeNamingClient{registerErr: errors.New("unavailable")}
	c := &Client{registry: backend}
	if err := c.Register("127.0.0.1:8080", "users"); !errors.Is(err, backend.registerErr) {
		t.Fatalf("expected backend error, got %v", err)
	}

	backend.registerErr = nil
	backend.reject = true
	if err := c.Register("127.0.0.1:8080", "users"); err == nil {
		t.Fatal("expected rejected registration error")
	}

	if c.service.ServiceName != "" {
		t.Fatal("failed registration was saved")
	}
}

func TestInvalidConfigAndAddress(t *testing.T) {
	for _, cfg := range []*Config{nil, {}} {
		if _, err := New(nil, cfg); err == nil {
			t.Fatal("expected missing server error")
		}
	}

	c := &Client{}
	for _, address := range []string{
		"invalid", "127.0.0.1:0", "127.0.0.1:65536", "127.0.0.1:abc", ":8080",
		"nacos://[invalid", "https://localhost:8848", "nacos://localhost:8848/path",
	} {
		if err := c.Register(address, "users"); err == nil {
			t.Fatalf("expected invalid address error for %q", address)
		}
	}

	if err := c.Register("127.0.0.1:8080", " "); err == nil {
		t.Fatal("expected empty service error")
	}

	if _, err := c.Instancer(" "); err == nil {
		t.Fatal("expected empty service error")
	}
}

func TestInstancerUpdatesAndStops(t *testing.T) {
	healthy := model.Instance{Ip: "::1", Port: 8080, Healthy: true, Enable: true, Weight: 1}
	unhealthy, disabled, zeroWeight := healthy, healthy, healthy
	unhealthy.Healthy, disabled.Enable, zeroWeight.Weight = false, false, 0
	backend := &fakeNamingClient{instances: []model.Instance{healthy, unhealthy, disabled, zeroWeight}}
	i, err := newInstancer(backend, "users", "app", []string{"zone"})
	if err != nil {
		t.Fatal(err)
	}

	events := make(chan kitsd.Event, 1)
	i.Register(events)
	if got := (<-events).Instances; !reflect.DeepEqual(got, []string{"[::1]:8080"}) {
		t.Fatalf("unexpected addresses: %v", got)
	}

	backend.param.SubscribeCallback(nil, nil)
	if got := (<-events).Instances; len(got) != 0 {
		t.Fatalf("last instance was not removed: %v", got)
	}

	wantErr := errors.New("discovery failed")
	backend.param.SubscribeCallback(nil, wantErr)
	if got := (<-events).Err; !errors.Is(got, wantErr) {
		t.Fatalf("expected callback error, got %v", got)
	}

	i.Deregister(events)
	i.Stop()
	i.Stop()
	if backend.unsubscribed != 1 {
		t.Fatalf("unsubscribe called %d times", backend.unsubscribed)
	}

	backend.param.SubscribeCallback([]model.Instance{healthy}, nil)
	if got := i.State(); !errors.Is(got.Err, wantErr) {
		t.Fatalf("stopped instancer accepted a late callback: %+v", got)
	}
}

func TestInitialQueryDoesNotOverwriteCallback(t *testing.T) {
	backend := &fakeNamingClient{instances: []model.Instance{{Ip: "127.0.0.1", Port: 8080, Healthy: true, Enable: true, Weight: 1}}}
	backend.onSelect = func() { backend.param.SubscribeCallback(nil, nil) }
	i, err := newInstancer(backend, "users", "app", nil)
	if err != nil {
		t.Fatal(err)
	}

	defer i.Stop()

	if got := i.State().Instances; len(got) != 0 {
		t.Fatalf("stale query overwrote callback: %v", got)
	}
}

func TestInstancerFailureUnsubscribes(t *testing.T) {
	wantErr := errors.New("unavailable")
	for _, backend := range []*fakeNamingClient{{queryErr: wantErr}, {subscribeErr: wantErr}} {
		if _, err := newInstancer(backend, "users", "app", nil); !errors.Is(err, wantErr) {
			t.Fatalf("expected backend error, got %v", err)
		}

		if backend.unsubscribed != 1 {
			t.Fatal("subscription was not cleaned up")
		}
	}
}

func TestSplitAddress(t *testing.T) {
	for _, address := range []string{" nacos.example:8848 ", "nacos://nacos.example:8848"} {
		host, port, err := splitAddress(address)
		if err != nil || host != "nacos.example" || port != 8848 {
			t.Fatalf("splitAddress(%q) = %q, %d, %v", address, host, port, err)
		}
	}

	if _, err := New([]string{"invalid"}, nil); err == nil {
		t.Fatal("expected invalid server address error")
	}
}

func TestInstancerDefaultsToAllClusters(t *testing.T) {
	backend := &fakeNamingClient{}
	c := &Client{registry: backend, cfg: Config{GroupName: "app", ClusterName: "registration-zone"}}
	i, err := c.Instancer("users")
	if err != nil {
		t.Fatal(err)
	}

	defer i.Stop()

	if len(backend.param.Clusters) != 0 {
		t.Fatalf("discovery restricted to registration cluster: %v", backend.param.Clusters)
	}

	if got := backend.param.GroupName; got != "app" {
		t.Fatalf("discovery group = %q, want app", got)
	}

	events := make(chan kitsd.Event, 1)
	i.Register(events)
	defer i.Deregister(events)

	if got := (<-events).Instances; len(got) != 0 {
		t.Fatalf("expected empty initial state, got %v", got)
	}
}
