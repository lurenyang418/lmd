//go:build windows

package desktop

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestExplorerContextMenuRegistryRoundTrip(t *testing.T) {
	base := fmt.Sprintf(`Software\tech.lury.lmd.test.%d`, time.Now().UnixNano())
	targets := []explorerMenuTarget{
		{keyPath: base + `\Directory\shell\tech.lury.lmd`, arg: "%1"},
		{keyPath: base + `\Directory\Background\shell\tech.lury.lmd`, arg: "%V"},
		{keyPath: base + `\SystemFileAssociations\.md\shell\tech.lury.lmd`, arg: "%1"},
		{keyPath: base + `\SystemFileAssociations\.markdown\shell\tech.lury.lmd`, arg: "%1"},
	}
	prefs := base + `\Prefs`
	t.Cleanup(func() {
		_ = setExplorerContextMenuIn(registry.CURRENT_USER, targets, prefs, "", false)
		for _, sub := range []string{
			prefs,
			base + `\Directory\shell`,
			base + `\Directory\Background\shell`,
			base + `\Directory\Background`,
			base + `\Directory`,
			base + `\SystemFileAssociations\.md\shell`,
			base + `\SystemFileAssociations\.md`,
			base + `\SystemFileAssociations\.markdown\shell`,
			base + `\SystemFileAssociations\.markdown`,
			base + `\SystemFileAssociations`,
			base,
		} {
			_ = registry.DeleteKey(registry.CURRENT_USER, sub)
		}
	})

	if explorerContextMenuEnabledIn(registry.CURRENT_USER, targets) {
		t.Fatal("初始状态不应报告右键菜单已开启")
	}

	exe := `C:\Program Files\lmd\lmd.exe`
	if err := setExplorerContextMenuIn(registry.CURRENT_USER, targets, prefs, exe, true); err != nil {
		t.Fatalf("开启右键菜单失败：%v", err)
	}
	if !explorerContextMenuEnabledIn(registry.CURRENT_USER, targets) {
		t.Fatal("开启后应检测到右键菜单已启用")
	}

	for _, target := range targets {
		k, err := registry.OpenKey(registry.CURRENT_USER, target.keyPath, registry.QUERY_VALUE)
		if err != nil {
			t.Fatalf("打开键 %s 失败：%v", target.keyPath, err)
		}
		label, _, err := k.GetStringValue("")
		icon, _, iconErr := k.GetStringValue("Icon")
		_ = k.Close()
		if err != nil || label != explorerContextMenuLabel {
			t.Fatalf("键 %s 标签 = %q (err=%v)，期望 %q", target.keyPath, label, err, explorerContextMenuLabel)
		}
		if iconErr != nil || icon != exe+",0" {
			t.Fatalf("键 %s Icon = %q (err=%v)，期望 %q", target.keyPath, icon, iconErr, exe+",0")
		}

		ck, err := registry.OpenKey(registry.CURRENT_USER, target.keyPath+`\command`, registry.QUERY_VALUE)
		if err != nil {
			t.Fatalf("打开命令键 %s 失败：%v", target.keyPath, err)
		}
		cmd, _, err := ck.GetStringValue("")
		_ = ck.Close()
		wantCmd := fmt.Sprintf(`"%s" "%s"`, exe, target.arg)
		if err != nil || cmd != wantCmd {
			t.Fatalf("键 %s command = %q (err=%v)，期望 %q", target.keyPath, cmd, err, wantCmd)
		}
	}

	if err := setExplorerContextMenuIn(registry.CURRENT_USER, targets, prefs, "", false); err != nil {
		t.Fatalf("关闭右键菜单失败：%v", err)
	}
	if explorerContextMenuEnabledIn(registry.CURRENT_USER, targets) {
		t.Fatal("关闭后不应再报告右键菜单已开启")
	}

	pk, err := registry.OpenKey(registry.CURRENT_USER, prefs, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("关闭后应写入偏好标记键：%v", err)
	}
	disabled, _, err := pk.GetIntegerValue(explorerDisabledRegValue)
	_ = pk.Close()
	if err != nil || disabled != 1 {
		t.Fatalf("ContextMenuDisabled = %d (err=%v)，期望 1", disabled, err)
	}
}
