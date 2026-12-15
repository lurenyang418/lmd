//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const (
	explorerContextMenuLabel = "用 lmd 打开"
	explorerContextMenuKey   = "tech.lury.lmd"
	explorerPrefsRegPath     = `Software\tech.lury.lmd`
	explorerDisabledRegValue = "ContextMenuDisabled"
)

type explorerMenuTarget struct {
	keyPath string
	arg     string
}

var explorerMenuTargets = []explorerMenuTarget{
	{keyPath: `Software\Classes\Directory\shell\` + explorerContextMenuKey, arg: "%1"},
	{keyPath: `Software\Classes\Directory\Background\shell\` + explorerContextMenuKey, arg: "%V"},
	{keyPath: `Software\Classes\SystemFileAssociations\.md\shell\` + explorerContextMenuKey, arg: "%1"},
	{keyPath: `Software\Classes\SystemFileAssociations\.markdown\shell\` + explorerContextMenuKey, arg: "%1"},
}

var (
	shell32DLL         = syscall.NewLazyDLL("shell32.dll")
	procSHChangeNotify = shell32DLL.NewProc("SHChangeNotify")
)

func supportsExplorerContextMenu() bool { return true }

func explorerContextMenuEnabled() bool {
	return explorerContextMenuEnabledIn(registry.CURRENT_USER, explorerMenuTargets)
}

func explorerContextMenuEnabledIn(root registry.Key, targets []explorerMenuTarget) bool {
	if len(targets) == 0 {
		return false
	}
	k, err := registry.OpenKey(root, targets[0].keyPath+`\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue("")
	return err == nil && strings.TrimSpace(val) != ""
}

func setExplorerContextMenu(enable bool) error {
	exe := ""
	if enable {
		p, err := os.Executable()
		if err != nil {
			return fmt.Errorf("定位可执行文件失败：%w", err)
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
			p = resolved
		}
		exe = p
	}
	if err := setExplorerContextMenuIn(registry.CURRENT_USER, explorerMenuTargets, explorerPrefsRegPath, exe, enable); err != nil {
		return err
	}
	// 通知资源管理器刷新关联与右键菜单缓存。
	const (
		shcneAssocChanged = 0x08000000
		shcnfIDList       = 0x0000
	)
	_, _, _ = procSHChangeNotify.Call(shcneAssocChanged, shcnfIDList, 0, 0)
	return nil
}

func setExplorerContextMenuIn(root registry.Key, targets []explorerMenuTarget, prefsPath, exe string, enable bool) error {
	if enable {
		if strings.TrimSpace(exe) == "" {
			return errors.New("可执行文件路径为空")
		}
		icon := exe + ",0"
		for _, target := range targets {
			k, _, err := registry.CreateKey(root, target.keyPath, registry.SET_VALUE)
			if err != nil {
				return fmt.Errorf("写入右键菜单注册表失败：%w", err)
			}
			err = k.SetStringValue("", explorerContextMenuLabel)
			if err == nil {
				err = k.SetStringValue("Icon", icon)
			}
			closeErr := k.Close()
			if err != nil {
				return fmt.Errorf("写入右键菜单属性失败：%w", err)
			}
			if closeErr != nil {
				return closeErr
			}

			cmdKey, _, err := registry.CreateKey(root, target.keyPath+`\command`, registry.SET_VALUE)
			if err != nil {
				return fmt.Errorf("写入右键菜单命令失败：%w", err)
			}
			err = cmdKey.SetStringValue("", fmt.Sprintf(`"%s" "%s"`, exe, target.arg))
			closeErr = cmdKey.Close()
			if err != nil {
				return fmt.Errorf("写入右键菜单命令值失败：%w", err)
			}
			if closeErr != nil {
				return closeErr
			}
		}
		// 清除“已手动关闭”标记，以便后续自动更新同步更新可执行文件路径。
		if pk, err := registry.OpenKey(root, prefsPath, registry.SET_VALUE); err == nil {
			_ = pk.DeleteValue(explorerDisabledRegValue)
			_ = pk.Close()
		}
		return nil
	}

	for _, target := range targets {
		if err := registry.DeleteKey(root, target.keyPath+`\command`); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("移除右键菜单命令失败：%w", err)
		}
		if err := registry.DeleteKey(root, target.keyPath); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("移除右键菜单项失败：%w", err)
		}
	}
	// 记录用户主动关闭，防止后续自动更新静默安装时重新写入右键菜单。
	pk, _, err := registry.CreateKey(root, prefsPath, registry.SET_VALUE)
	if err == nil {
		_ = pk.SetDWordValue(explorerDisabledRegValue, 1)
		_ = pk.Close()
	}
	return nil
}
