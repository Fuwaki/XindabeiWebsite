package web

import (
	"html/template"

	"github.com/jackc/pgx/v5/pgxpool"
)

const SiteName = "信息学院智能车竞赛系统"

type App struct {
	ForumEnabled  bool
	VideoDir      string
	VideoQuotaMiB int64
	S3            ObjectStore
	Version       string
	DB            *pgxpool.Pool
	Secret        []byte // 32 bytes
	Secure        bool   // Secure cookies
	Origin        string // https://domain
	templates     *template.Template
	limits        limiter
}
type User struct {
	Temporary                                             bool
	ID                                                    int64
	Name, QQ, Role, Email, Grade, StudentID, Class, Phone string
	Grants                                                map[string]bool
}

func (u *User) Can(p string) bool { return u != nil && (u.Role == "root" || u.Grants[p]) }

type Page struct {
	Scene               string // Participant view; empty for the standard layout.
	Alert               string
	Title, Active, CSRF string // Active tech,docs,races,admin,account
	User                *User  // nil for guest
	Data                any
}

// ObjectStore contains server-side settings only. Never pass it to a template.
type ObjectStore struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
	VirtualHost                                    bool
}
