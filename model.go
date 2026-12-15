package main

import (
	"html/template"

	"github.com/jackc/pgx/v5/pgxpool"
)

const siteName = "信息学院创新中心论坛"

type App struct {
	db        *pgxpool.Pool
	secret    []byte // 32 bytes
	secure    bool   // secure cookies
	origin    string // https://domain
	templates *template.Template
}
type User struct {
	Temporary                                                       bool
	ID                                                              int64
	Name, QQ, Nickname, Role, Email, Grade, StudentID, Class, Phone string
	perms                                                           map[string]bool
}

func (u *User) Can(p string) bool { return u != nil && (u.Role == "root" || u.perms[p]) }

type Page struct {
	Title, Active, CSRF string // Active tech,docs,races,admin,account
	User                *User  // nil for guest
	Data                any
}
