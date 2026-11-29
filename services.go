package main

// Shared by the desktop and mobile entry point (main.go) and the reMarkable one (main_remarkable.go).

// Set at build time with -X main.version.
var version = "dev"

type services struct {
	connection *ConnectionService
	operations *OperationsService
	os         *OSService
	config     *ConfigService
	system     *SystemService
	shell      *ShellService
	device     *DeviceService
	packages   *PackagesService
	support    *SupportService
	files      *FilesService
}

func newServices(c *core) *services {
	s := &services{
		operations: &OperationsService{core: c},
		os:         &OSService{core: c},
		config:     &ConfigService{core: c},
		shell:      &ShellService{core: c},
		device:     &DeviceService{core: c},
	}
	s.system = &SystemService{core: c, os: s.os}
	s.packages = &PackagesService{core: c, os: s.os}
	s.support = &SupportService{core: c, system: s.system, os: s.os, device: s.device, packages: s.packages}
	s.files = &FilesService{core: c, config: s.config, device: s.device}
	s.connection = &ConnectionService{core: c, os: s.os, shell: s.shell, device: s.device, packages: s.packages, files: s.files}
	return s
}
