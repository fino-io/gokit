# Nacos 服务发现

通过 `sd.New()` 接入，现有 `RegisterService`、`Discovery.Instancer`、`Deregister` 调用方式保持一致：

```yaml
sd:
  mode: nacos
  transport: grpc # http 或 grpc，默认 grpc
  url: 127.0.0.1:8848 # 多个地址用分号分隔
  nacos:
    clientConfig:
      namespaceId: "" # public 命名空间使用空字符串，其他命名空间填写 ID
      timeoutMs: 5000
      username: ""
      password: ""
      logDir: /tmp/nacos/log
      cacheDir: /tmp/nacos/cache
      logLevel: warn
    groupName: DEFAULT_GROUP
    clusterName: DEFAULT
    # clusters: [DEFAULT] # 发现时默认查询所有 cluster，填写后只查询指定 cluster
    metadata:
      version: v1
```

也可省略 `mode`，配置 `sd.nacos` 时自动选择 Nacos（未配置 direct 的情况下）。沿用历史版本的 `sd.url` 入口，支持 `host:port` 和 `nacos://host:port`，服务端地址可以使用域名，gRPC 端口默认是服务端端口 + 1000。

也可省略 `sd.url`，改用 `sd.nacos.serverConfigs` 或 `clientConfig.endpoint`。`serverConfigs` 和 `clientConfig` 直接复用 SDK 配置；需要独立指定 `grpcPort` 时使用 `serverConfigs`。同时配置时 `sd.url` 优先。

实例沿用历史版本的权重 10，注册为临时实例，由 SDK 维护连接、重连和注册恢复。注册地址兼容 `host:port` 和 `nacos://host:port`；如设置 `SERVICE_HOST`，建议填写服务端可访问的 IP。`clusterName` 控制注册到哪个 cluster，`clusters` 控制发现范围，省略时发现同一 group 下所有 cluster 的健康、启用且权重大于 0 的实例。发现地址为 `host:port`，支持 IPv6，可直接传给现有 gRPC 客户端。

初始没有可用实例时仍会建立订阅，后续节点上线会更新地址列表。地址仅支持上述两种格式；HTTP/HTTPS 协议、TLS 和路径等服务端选项通过 SDK 的 `serverConfigs`、`clientConfig` 配置。

需要直接管理 SDK 生命周期时，可使用本包：

```go
client, err := nacos.New([]string{"127.0.0.1:8848"}, cfg) // cfg 为 *nacos.Config，可为 nil
if err != nil {
    return err
}
defer client.Close()

if err := client.Register("192.168.1.10:9000", "users"); err != nil {
    return err
}
defer client.Deregister()

instancer, err := client.Instancer("users")
if err != nil {
    return err
}
defer instancer.Stop()
// 将 instancer 传给 transport/grpc.WithInstancer。
```

停止使用时先取消实例订阅、注销服务，再关闭 SDK。`Instancer.Stop()` 仅取消当前订阅，不关闭共享客户端。

依赖通过 `go.mod` 的 `replace` 固定到 `fino-io/nacos-sdk-go` fork 的提交，与相邻 `../nacos-sdk-go` 当前版本一致，不依赖本地目录布局。本包只适配服务注册与发现，不接入 Nacos 配置中心。

Go 不会继承依赖库中的 `replace`。业务项目需要使用同一个 fork 时，在业务项目的 `go.mod` 中也加入：

```go
replace github.com/nacos-group/nacos-sdk-go/v2 => github.com/fino-io/nacos-sdk-go/v2 v2.0.0-20261030033144-2437fbea9394
```
