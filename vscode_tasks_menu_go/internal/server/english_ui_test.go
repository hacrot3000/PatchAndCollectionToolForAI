package server

import (
	"strings"
	"testing"

	webassets "bletonfc/vscode_tasks_menu/web"
)

const vietnameseLetters = "ăâđêôơưĂÂĐÊÔƠƯáàảãạấầẩẫậắằẳẵặéèẻẽẹếềểễệíìỉĩịóòỏõọốồổỗộớờởỡợúùủũụứừửữựýỳỷỹỵÁÀẢÃẠẤẦẨẪẬẮẰẲẴẶÉÈẺẼẸẾỀỂỄỆÍÌỈĨỊÓÒÕỌỐỒỔỖỘỚỜỞỠỢÚÙỦŨỤỨỪỬỮỰÝỲỶỸỴ"

func TestBuiltInBrowserCoreUIUsesEnglish(t *testing.T) {
	if strings.ContainsAny(indexHTML+appJS, vietnameseLetters) {
		t.Fatal("core browser UI still contains Vietnamese text")
	}
	assets := []string{
		"features.js",
		"featuremods/all.js",
		"featuremods/appearance.js",
		"featuremods/clearfiles.js",
		"featuremods/envprofiles.js",
		"featuremods/gitstatus.js",
		"featuremods/inputs.js",
		"featuremods/menus.js",
		"featuremods/notifications.js",
		"featuremods/pagetitle.js",
		"featuremods/ptvpriority.js",
		"featuremods/rename.js",
		"featuremods/restartclear.js",
		"featuremods/sidebar.js",
		"featuremods/split.js",
		"featuremods/terminalcwd.js",
		"featuremods/terminalrestore.js",
		"featuremods/upload.js",
	}
	for _, path := range assets {
		data, err := webassets.Files.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(string(data), vietnameseLetters) {
			t.Fatalf("built-in browser asset %s still contains Vietnamese text", path)
		}
	}
}

func TestLocalizedHelpAndSelfUpdateCopy(t *testing.T) {
	for path, required := range map[string][]string{
		"featuremods/help.js":       {"Remote · Cài đặt từ A–Z", "Sao chép lệnh", "Đã sao chép", "Không thể sao chép"},
		"featuremods/selfupdate.js": {"Thiếu Go trên hệ điều hành", "Cài Go dùng chung", "Hướng dẫn cài Go chính thức"},
	} {
		data, err := webassets.Files.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, localized := range required {
			if !strings.Contains(string(data), localized) {
				t.Errorf("%s is missing localized copy %q", path, localized)
			}
		}
	}
}
