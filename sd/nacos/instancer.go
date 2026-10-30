package nacos

import (
	"fmt"
	"net"
	"strconv"
	"sync"

	kitsd "github.com/go-kit/kit/sd"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/model"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"

	"github.com/fino-io/gokit/sd/internal/instance"
)

type instancer struct {
	*instance.Cache
	registry naming_client.INamingClient
	param    *vo.SubscribeParam
	mtx      sync.Mutex
	updated  bool
	stopped  bool
}

func newInstancer(registry naming_client.INamingClient, service, group string, clusters []string) (*instancer, error) {
	i := &instancer{Cache: instance.NewCache(), registry: registry}

	// A callback may arrive during the initial query. Keep its newer state.
	i.param = &vo.SubscribeParam{
		ServiceName: service,
		GroupName:   group,
		Clusters:    append([]string(nil), clusters...),
		SubscribeCallback: func(instances []model.Instance, err error) {
			i.mtx.Lock()
			defer i.mtx.Unlock()

			if i.stopped {
				return
			}

			i.updated = true
			i.Update(instanceEvent(instances, err))
		},
	}

	if err := registry.Subscribe(i.param); err != nil {
		i.Stop()
		return nil, fmt.Errorf("sd/nacos: subscribe service: %w", err)
	}

	initial, err := registry.GetService(vo.GetServiceParam{
		ServiceName: i.param.ServiceName,
		GroupName:   i.param.GroupName,
		Clusters:    i.param.Clusters,
	})
	if err != nil {
		i.Stop()
		return nil, fmt.Errorf("sd/nacos: query instances: %w", err)
	}

	i.mtx.Lock()
	if !i.updated {
		i.Update(instanceEvent(initial.Hosts, nil))
	}
	i.mtx.Unlock()

	return i, nil
}

func (i *instancer) Stop() {
	i.mtx.Lock()
	if i.stopped {
		i.mtx.Unlock()
		return
	}

	i.stopped = true
	i.mtx.Unlock()

	_ = i.registry.Unsubscribe(i.param)
}

func instanceEvent(instances []model.Instance, err error) kitsd.Event {
	event := kitsd.Event{Err: err}
	if err != nil {
		return event
	}

	for _, item := range instances {
		if item.Healthy && item.Enable && item.Weight > 0 {
			event.Instances = append(event.Instances, net.JoinHostPort(item.Ip, strconv.FormatUint(item.Port, 10)))
		}
	}

	return event
}
