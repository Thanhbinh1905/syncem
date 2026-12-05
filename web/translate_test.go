package web

import "testing"

func TestTranslate(t *testing.T) {
	if got := Translate("en", "Sai tên đăng nhập hoặc mật khẩu."); got != "Incorrect username or password." {
		t.Fatalf("English translation = %q", got)
	}
	if got := Translate("vi", "not found"); got != "Không tìm thấy." {
		t.Fatalf("Vietnamese translation = %q", got)
	}
}
