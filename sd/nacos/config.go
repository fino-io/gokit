package nacos

import "github.com/nacos-group/nacos-sdk-go/v2/common/constant"

type Config struct {
	ServerConfigs []constant.ServerConfig `json:"serverConfigs" yaml:"serverConfigs"`
	ClientConfig  constant.ClientConfig   `json:"clientConfig" yaml:"clientConfig"`
	GroupName     string                  `json:"groupName" yaml:"groupName"`
	ClusterName   string                  `json:"clusterName" yaml:"clusterName"`
	Metadata      map[string]string       `json:"metadata" yaml:"metadata"`
}
