package web

import (
	"html/template"

	"github.com/jackc/pgx/v5/pgxpool"
)

const SiteName = "信息学院创新中心论坛"

type App struct {
	Version   string
	DB        *pgxpool.Pool
	Secret    []byte // 32 bytes
	Secure    bool   // Secure cookies
	Origin    string // https://domain
	templates *template.Template
	limits    limiter
}
type User struct {
	Temporary                                                       bool
	ID                                                              int64
	Name, QQ, Nickname, Role, Email, Grade, StudentID, Class, Phone string
	Grants                                                          map[string]bool
}

func (u *User) Can(p string) bool { return u != nil && (u.Role == "root" || u.Grants[p]) }

type Page struct {
	Alert               string
	Title, Active, CSRF string // Active tech,docs,races,admin,account
	User                *User  // nil for guest
	Data                any
}
