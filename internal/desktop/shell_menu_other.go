//go:build !windows

package desktop

func supportsExplorerContextMenu() bool { return false }

func explorerContextMenuEnabled() bool { return false }

func setExplorerContextMenu(bool) error { return nil }
