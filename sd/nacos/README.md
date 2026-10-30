# Nacos 服务发现

通过 `sd.New()` 接入，现有 `RegisterService`、`Discovery.Instancer`、`Deregister` 调用方式保持一致：

```yaml
sd:
  mode: nacos
  transport: grpc # http 或 grpc，默认 grpc
  nacos:
    serverConfigs:
      - ipAddr: 127.0.0.1
        port: 8848
        # grpcPort: 9848 # 默认 port + 1000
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
    metadata:
      version: v1
```

也可省略 `mode`，仅配置 `sd.nacos` 时自动选择 Nacos。`serverConfigs` 和 `clientConfig` 直接复用 SDK 配置；使用 SDK 的 `clientConfig.endpoint` 时可以省略 `serverConfigs`。`sd.url` 只用于 etcd，Nacos 无需填写。

实例默认以权重 1 注册为临时实例，由 SDK 维护连接、重连和注册恢复。注册地址使用 IP 和端口；如设置 `SERVICE_HOST`，请填写服务端可访问的 IP。发现返回指定 group、cluster 内健康、启用且权重大于 0 的实例，地址为 `host:port`，可直接传给现有 gRPC 客户端。

需要直接管理 SDK 生命周期时，可使用本包：

```go
client, err := nacos.New(cfg) // cfg 为 *nacos.Config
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
