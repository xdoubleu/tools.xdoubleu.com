module tools.xdoubleu.com/factory-runner

go 1.27.3

require (
	github.com/coder/websocket v1.8.16
	github.com/stretchr/testify v1.12.1
	golang.org/x/sys v0.51.0
	tools.xdoubleu.com/selfupdate v0.0.0
	tools.xdoubleu.com/wardcase v0.0.0
	tools.xdoubleu.com/wardkeep v0.0.0
)

require (
	github.com/BurntSushi/toml v1.6.0 // indirect
	github.com/xdoubleu/diff-coverage v0.1.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/net v0.61.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace tools.xdoubleu.com/selfupdate => ../selfupdate

replace tools.xdoubleu.com/wardkeep => ../wardkeep

replace tools.xdoubleu.com/wardcase => ../wardcase

tool github.com/xdoubleu/diff-coverage
