package model

import "uuid"

type ChatUser struct {
	ID     uuid.UUID
	ChatID uuid.UUID
	Role
}

type Role string

const (
	Common Role = "common"
	Admin  Role = "admin"
	Owner  Role = "owner"
)

var RolePriority = map[Role]int{
	Common: 0,
	Admin:  1,
	Owner:  2,
}
