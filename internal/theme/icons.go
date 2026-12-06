package theme

// IconSlots are the names a theme can give its own picture for, in the
// manifest's "icons". Each is an element with data-icon="<slot>" in syncem's
// pages; themes/template/README.md says where each one appears.
var IconSlots = []string{
	// brand
	"logo",
	// file types
	"dir", "img", "vid", "aud", "zip", "doc", "file",
	// file actions
	"more", "download", "share", "eye", "rename", "trash", "open", "close",
	"upload", "new-folder", "search", "settings", "logout", "node", "caret", "back",
	// management
	"copy", "plus", "out", "user", "users", "network", "globe", "key", "drive", "term",
	"phone", "mail", "clock", "monitor", "server", "tailscale", "funnel", "link", "pin",
	"tune", "pulse", "folder", "chev", "palette",
	// sign-in pages
	"check", "go", "plane", "trail",
}
