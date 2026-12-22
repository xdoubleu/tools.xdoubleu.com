module tools.xdoubleu.com/wardcase

go 1.27.3

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/stretchr/testify v1.12.1
	golang.org/x/oauth2 v0.38.0
	golang.org/x/sys v0.48.0
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
	tools.xdoubleu.com/selfupdate v0.0.0
)

require (
	github.com/xdoubleu/diff-coverage v0.1.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
)

tool github.com/xdoubleu/diff-coverage

replace tools.xdoubleu.com/selfupdate => ../selfupdate
