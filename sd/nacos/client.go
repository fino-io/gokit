package nacos

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	kitsd "github.com/go-kit/kit/sd"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type Client struct {
	registry naming_client.INamingClient
	cfg      Config
	mtx      sync.Mutex
	service  vo.RegisterInstanceParam
}

func New(cfg *Config) (*Client, error) {
	if cfg == nil || (len(cfg.ServerConfigs) == 0 && cfg.ClientConfig.Endpoint == "") {
		return nil, errors.New("sd/nacos: server configs or endpoint are required")
	}
	options := *cfg
	options.ServerConfigs = append([]constant.ServerConfig(nil), cfg.ServerConfigs...)
	if options.GroupName == "" {
		options.GroupName = constant.DEFAULT_GROUP
	}
	if options.ClusterName == "" {
		options.ClusterName = "DEFAULT"
	}
	// Empty updates must evict stale addresses when the last instance leaves.
	options.ClientConfig.UpdateCacheWhenEmpty = true
	registry, err := clients.NewNamingClient(vo.NacosClientParam{
		ServerConfigs: options.ServerConfigs,
		ClientConfig:  &options.ClientConfig,
	})
	if err != nil {
		return nil, fmt.Errorf("sd/nacos: create naming client: %w", err)
	}
	return &Client{registry: registry, cfg: options}, nil
}

func (c *Client) Register(address, service string) error {
	service = strings.TrimSpace(service)
	if service == "" {
		return errors.New("sd/nacos: service name is required")
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil {
		return fmt.Errorf("sd/nacos: invalid instance address: %w", err)
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 || net.ParseIP(host) == nil {
		return fmt.Errorf("sd/nacos: instance address must contain an IP and port: %q", address)
	}
	c.mtx.Lock()
	defer c.mtx.Unlock()
	if err := c.deregister(); err != nil {
		return err
	}
	param := vo.RegisterInstanceParam{
		Ip: host, Port: number, ServiceName: service,
		GroupName: c.cfg.GroupName, ClusterName: c.cfg.ClusterName,
		Metadata: c.cfg.Metadata, Weight: 1,
		Enable: true, Healthy: true, Ephemeral: true,
	}
	ok, err := c.registry.RegisterInstance(param)
	if err != nil {
		return fmt.Errorf("sd/nacos: register instance: %w", err)
	}
	if !ok {
		return errors.New("sd/nacos: register instance rejected")
	}
	c.service = param
	return nil
}

func (c *Client) Deregister() error {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	return c.deregister()
}

func (c *Client) deregister() error {
	p := c.service
	if p.ServiceName == "" {
		return nil
	}
	ok, err := c.registry.DeregisterInstance(vo.DeregisterInstanceParam{
		Ip: p.Ip, Port: p.Port, ServiceName: p.ServiceName,
		GroupName: p.GroupName, Cluster: p.ClusterName, Ephemeral: p.Ephemeral,
	})
	if err != nil {
		return fmt.Errorf("sd/nacos: deregister instance: %w", err)
	}
	if !ok {
		return errors.New("sd/nacos: deregister instance rejected")
	}
	c.service = vo.RegisterInstanceParam{}
	return nil
}

func (c *Client) Instancer(service string) (kitsd.Instancer, error) {
	service = strings.TrimSpace(service)
	if service == "" {
		return nil, errors.New("sd/nacos: service name is required")
	}
	return newInstancer(c.registry, service, c.cfg.GroupName, c.cfg.ClusterName)
}

// Close releases the SDK connections after instancers have stopped and the service is deregistered.
func (c *Client) Close() {
	c.registry.CloseClient()
}
