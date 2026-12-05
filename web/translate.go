package web

import "strings"

var vietnamese = map[string]string{
	"not found":                           "Không tìm thấy.",
	"already exists":                      "Đã tồn tại.",
	"invalid path":                        "Đường dẫn không hợp lệ.",
	"is a directory":                      "Đây là thư mục.",
	"method not allowed":                  "Phương thức này không được hỗ trợ.",
	"you do not have permission for this": "Bạn không có quyền thực hiện thao tác này.",
	"the folder's quota is full":          "Thư mục đã hết dung lượng được cấp.",
	"internal error":                      "Lỗi máy chủ.",
}

var english = map[string]string{
	"Không tìm thấy.":                           "Not found.",
	"Tên này đã có người dùng.":                 "That name is already taken.",
	"Phải còn ít nhất một admin không bị khoá.": "At least one unlocked admin must remain.",
	"Mật khẩu hiện tại chưa đúng.":              "The current password is incorrect.",
	"Mã không đúng hoặc đã hết hạn.":            "The code is incorrect or has expired.",
	"Mật khẩu cần ít nhất 8 ký tự.":             "Password must be at least 8 characters.",
	"Tên đăng nhập gồm 1-32 chữ thường không dấu, số, dấu chấm, gạch ngang hoặc gạch dưới.": "Usernames must be 1-32 characters: lowercase letters, digits, periods, hyphens, or underscores.",
	"Máy được chọn không còn trong hệ thống.":                                               "The selected device is no longer in this system.",
	"Máy điều khiển chưa có địa chỉ nào để máy khác kết nối tới.":                           "The control device has no address that other devices can connect to.",
	"Không gỡ được chính máy điều khiển.":                                                   "The control device cannot remove itself.",
	"Thông tin chưa hợp lệ.":                                                                "Invalid information.",
	"Có lỗi xảy ra, thử lại nhé.":                                                           "Something went wrong. Please try again.",
	"Dữ liệu gửi lên không đọc được.":                                                       "Could not read the submitted data.",
	"Chỉ admin mới làm được việc này.":                                                      "Only admins can do this.",
	"Token giới hạn thư mục không quản lý được tài khoản.":                                  "Folder-scoped tokens cannot manage accounts.",
	"Việc này làm trên máy điều khiển.":                                                     "This action must be done on the control device.",
	"Không tự xoá chính mình được.":                                                         "You can't delete yourself.",
	"Cài đặt vừa được đổi ở nơi khác. Tải lại để xem bản mới trước khi lưu.":                "Settings changed elsewhere. Reload to get the latest version before saving.",
	"Máy cần có tên.":                                       "The device needs a name.",
	"Tên miền và cổng TLS phải đi cùng nhau.":               "A domain and TLS port must be set together.",
	"Relay cần cả pairing code và tên miền.":                "A relay requires both a pairing code and a domain.",
	"Địa chỉ khác phải bắt đầu bằng https:// hoặc http://.": "Other addresses must start with https:// or http://.",
	"token không hợp lệ":                                    "Invalid token",
	"Sai tên đăng nhập hoặc mật khẩu.":                      "Incorrect username or password.",
	"Hai mật khẩu chưa khớp nhau.":                          "The passwords do not match.",
	"Mã thiết lập của máy này không đúng.":                  "This device's setup code is incorrect.",
	"Mã tham gia không đúng hoặc đã hết hạn.":               "The join code is incorrect or has expired.",
	"Không kết nối được tới máy chủ điều khiển: ":           "Could not connect to the control server: ",
	"Sai quá nhiều lần. Thử lại sau ":                       "Too many attempts. Try again in ",
	" giây.":           " seconds.",
	"internal error":   "Internal error",
	"Máy này đã bị gỡ": "This device was removed",
	"Quản trị viên đã gỡ máy này khỏi hệ thống. Cài lại và tham gia bằng mã mới để dùng tiếp.": "An administrator removed this device from the system. Reinstall it and join with a new code to continue.",
	"Đã đăng xuất ở máy này": "Signed out on this device",
	"Chưa báo được máy điều khiển, nên phiên này có thể vẫn dùng được ở máy khác. Đăng xuất lại khi máy điều khiển online, hoặc kết thúc phiên ở trang Tài khoản.": "Could not notify the control device, so this session may still be active elsewhere. Sign out again when the control device is online, or end the session on the Account page.",
	"Đã tham gia ✓": "Joined ✓",
	"Máy này giờ thuộc hệ thống của bạn. Đang chuyển sang trang đăng nhập...": "This device is now part of your system. Redirecting to sign in...",
	"Link đã hết hạn": "Invitation expired",
	"Link mời này đã được dùng hoặc đã quá 7 ngày. Nhờ người mời gửi link mới nhé.": "This invitation was used or has expired after 7 days. Ask the inviter to send a new link.",
	"Không kết nối được tới máy chủ điều khiển:":                                    "Could not connect to the control server:",
	"Đang đăng nhập": "Signing in",
	"Trình duyệt":    "Browser",
}

// Translate returns English for a known Vietnamese user-facing message.
func Translate(lang, message string) string {
	if lang == "vi" {
		if translated, ok := vietnamese[message]; ok {
			return translated
		}
		return message
	}
	if lang != "en" {
		return message
	}
	if translated, ok := english[message]; ok {
		return translated
	}
	if strings.HasPrefix(message, "Sai quá nhiều lần. Thử lại sau ") {
		return strings.Replace(message, "Sai quá nhiều lần. Thử lại sau ", "Too many attempts. Try again in ", 1)
	}
	for _, r := range message {
		if strings.ContainsRune("ăâđêôơưáàảãạấầẩẫậắằẳẵặéèẻẽẹếềểễệíìỉĩịóòỏõọốồổỗộớờởỡợúùủũụứừửữựýỳỷỹỵ", r) {
			return "Something went wrong. Please try again."
		}
	}
	return message
}
