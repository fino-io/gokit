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
	service  vo.DeregisterInstanceParam
}

func New(urls []string, cfg *Config) (*Client, error) {
	if cfg == nil {
		cfg = &Config{}
	}

	options := *cfg
	options.ServerConfigs = append([]constant.ServerConfig(nil), cfg.ServerConfigs...)
	if len(urls) > 0 {
		options.ServerConfigs = make([]constant.ServerConfig, 0, len(urls))
		for _, address := range urls {
			host, port, err := splitAddress(address)
			if err != nil {
				return nil, fmt.Errorf("sd/nacos: invalid server address: %w", err)
			}

			options.ServerConfigs = append(options.ServerConfigs, constant.ServerConfig{
				IpAddr:      host,
				Port:        port,
				ContextPath: "/nacos",
			})
		}
	}

	if len(options.ServerConfigs) == 0 && options.ClientConfig.Endpoint == "" {
		return nil, errors.New("sd/nacos: server urls, server configs or endpoint are required")
	}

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

	host, port, err := splitAddress(address)
	if err != nil {
		return fmt.Errorf("sd/nacos: invalid instance address: %w", err)
	}

	c.mtx.Lock()
	defer c.mtx.Unlock()

	if err := c.deregister(); err != nil {
		return err
	}

	param := vo.RegisterInstanceParam{
		Ip:          host,
		Port:        port,
		ServiceName: service,
		GroupName:   c.cfg.GroupName,
		ClusterName: c.cfg.ClusterName,
		Metadata:    c.cfg.Metadata,
		Weight:      10,
		Enable:      true,
		Healthy:     true,
		Ephemeral:   true,
	}

	ok, err := c.registry.RegisterInstance(param)
	if err != nil {
		return fmt.Errorf("sd/nacos: register instance: %w", err)
	}

	if !ok {
		return errors.New("sd/nacos: register instance rejected")
	}

	c.service = vo.DeregisterInstanceParam{
		Ip:          param.Ip,
		Port:        param.Port,
		ServiceName: param.ServiceName,
		GroupName:   param.GroupName,
		Cluster:     param.ClusterName,
		Ephemeral:   param.Ephemeral,
	}

	return nil
}

func (c *Client) Deregister() error {
	c.mtx.Lock()
	defer c.mtx.Unlock()

	return c.deregister()
}

func (c *Client) deregister() error {
	if c.service.ServiceName == "" {
		return nil
	}

	ok, err := c.registry.DeregisterInstance(c.service)
	if err != nil {
		return fmt.Errorf("sd/nacos: deregister instance: %w", err)
	}

	if !ok {
		return errors.New("sd/nacos: deregister instance rejected")
	}

	c.service = vo.DeregisterInstanceParam{}
	return nil
}

func (c *Client) Instancer(service string) (kitsd.Instancer, error) {
	service = strings.TrimSpace(service)
	if service == "" {
		return nil, errors.New("sd/nacos: service name is required")
	}

	return newInstancer(c.registry, service, c.cfg.GroupName, c.cfg.Clusters)
}

// Close releases the SDK connections after instancers have stopped and the service is deregistered.
func (c *Client) Close() {
	c.registry.CloseClient()
}

func splitAddress(address string) (string, uint64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(address), "nacos://")
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return "", 0, err
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 || host == "" {
		return "", 0, fmt.Errorf("address must contain a host and port (1-65535): %q", address)
	}

	return host, number, nil
}
