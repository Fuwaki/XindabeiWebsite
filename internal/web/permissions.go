package web

type Permission struct {
	Key, Group, Name string
	Default          bool
}

var Permissions = []Permission{
	{"account.edit", "账号", "修改个人资料", true},
	{"tech.read", "技术交流", "浏览", true}, {"tech.post", "技术交流", "发帖", true}, {"tech.comment", "技术交流", "评论", true}, {"tech.like", "技术交流", "点赞", true}, {"tech.upload", "技术交流", "上传图片", true},
	{"tech.moderate", "技术交流", "审核（版主）", false}, {"tech.pin", "技术交流", "置顶", false}, {"tech.manage", "技术交流", "删除版块帖子与评论", false},
	{"docs.read", "教程资料", "浏览", true}, {"docs.post", "教程资料", "发帖", true}, {"docs.comment", "教程资料", "评论", true}, {"docs.like", "教程资料", "点赞", true}, {"docs.upload", "教程资料", "上传图片", true},
	{"docs.moderate", "教程资料", "审核（版主）", false}, {"docs.pin", "教程资料", "置顶", false}, {"docs.manage", "教程资料", "删除版块帖子与评论", false},
	{"forum.words", "论坛", "管理敏感词", false},
	{"race.read", "校赛", "查看比赛", true}, {"race.signup", "校赛", "报名", true}, {"race.board", "校赛", "查看排行榜", true},
	{"race.manage", "校赛", "管理比赛", false}, {"race.score", "校赛", "录入成绩", false}, {"race.entries", "校赛", "管理报名", false},
	{"system.mail", "系统", "配置邮箱", false}, {"system.users", "系统", "管理用户资料及停用账号", false}, {"system.grant", "系统", "授权普通用户", false}, {"system.log", "系统", "查看操作日志", false},
}

func ManagementKeys() []string {
	var keys []string
	for _, p := range Permissions {
		if !p.Default {
			keys = append(keys, p.Key)
		}
	}
	return keys
}

func Staff(u *User) bool {
	if u == nil {
		return false
	}
	if u.Role != "user" {
		return true
	}
	for _, p := range Permissions {
		if !p.Default && u.Can(p.Key) {
			return true
		}
	}
	return false
}

func Defaults() map[string]bool {
	result := make(map[string]bool, len(Permissions))
	for _, p := range Permissions {
		result[p.Key] = p.Default
	}
	return result
}
