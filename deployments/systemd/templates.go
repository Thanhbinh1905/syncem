package systemd

import _ "embed"

//go:embed syncem.service
var SystemUnit string

//go:embed syncem-user.service
var UserUnit string
